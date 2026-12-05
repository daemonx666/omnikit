package visiontools

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"regexp"
	"strconv"
	"sync"

	"github.com/daemonx666/omnikit/internal/imageio"
	"github.com/daemonx666/omnikit/internal/jobs"
	"github.com/daemonx666/omnikit/internal/models"
)

const modelGroup = "remove-bg"

// RemoveBgEngineInfo says whether this computer can remove backgrounds without a model.
type RemoveBgEngineInfo struct {
	Native bool   `json:"native"`
	Engine string `json:"engine"`
}

// RemoveBgOptions are the options of image.remove-bg.
type RemoveBgOptions struct {
	// Background is "transparent" (default) or a color "#rrggbb".
	Background string `json:"background"`
	// Format is "png" (default) or "jpg" (transparent becomes white).
	Format string `json:"format"`
	// Crop trims the result to the subject.
	Crop bool `json:"crop"`
}

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// bgColor returns the fill color and whether the output keeps transparency.
func (o RemoveBgOptions) bgColor() (color.NRGBA, bool) {
	if hexColor.MatchString(o.Background) {
		v, _ := strconv.ParseUint(o.Background[1:], 16, 32)
		return color.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 255}, false
	}
	if o.Format == "jpg" {
		return color.NRGBA{255, 255, 255, 255}, false
	}
	return color.NRGBA{}, true
}

// applyMask returns img with its alpha multiplied by mask (len = width*height, 0..255).
func applyMask(img image.Image, mask []byte) (*image.NRGBA, error) {
	b := img.Bounds()
	if len(mask) != b.Dx()*b.Dy() {
		return nil, errors.New("mask size does not match the image")
	}
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), img, b.Min, draw.Src)
	for i, m := range mask {
		p := dst.Pix[i*4+3]
		dst.Pix[i*4+3] = uint8((uint16(p)*uint16(m) + 127) / 255)
	}
	return dst, nil
}

// alphaBounds is the smallest rectangle containing every pixel with alpha > thresh (empty if none).
func alphaBounds(img *image.NRGBA, thresh uint8) image.Rectangle {
	b := img.Bounds()
	r := image.Rectangle{Min: image.Point{X: b.Max.X, Y: b.Max.Y}}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		row := img.Pix[(y-b.Min.Y)*img.Stride:]
		for x := b.Min.X; x < b.Max.X; x++ {
			if row[(x-b.Min.X)*4+3] > thresh {
				r.Min.X, r.Min.Y = min(r.Min.X, x), min(r.Min.Y, y)
				r.Max.X, r.Max.Y = max(r.Max.X, x+1), max(r.Max.Y, y+1)
			}
		}
	}
	if r.Max.X <= r.Min.X || r.Max.Y <= r.Min.Y {
		return image.Rectangle{}
	}
	return r
}

// flatten composites img over a solid color.
func flatten(img *image.NRGBA, bg color.NRGBA) *image.RGBA {
	dst := image.NewRGBA(img.Bounds())
	draw.Draw(dst, dst.Bounds(), &image.Uniform{bg}, image.Point{}, draw.Src)
	draw.Draw(dst, dst.Bounds(), img, img.Bounds().Min, draw.Over)
	return dst
}

// composeOutput applies options to a masked image and encodes it.
func composeOutput(masked *image.NRGBA, o RemoveBgOptions) (data []byte, w, h int, err error) {
	var out image.Image = masked
	if o.Crop {
		if r := alphaBounds(masked, 8); !r.Empty() {
			out = masked.SubImage(r)
		}
	}
	bg, transparent := o.bgColor()
	if !transparent {
		nr, ok := out.(*image.NRGBA)
		if !ok {
			nr = toNRGBA(out)
		}
		out = flatten(nr, bg)
	}
	var buf bytes.Buffer
	if o.Format == "jpg" {
		err = jpeg.Encode(&buf, out, &jpeg.Options{Quality: 92})
	} else {
		err = png.Encode(&buf, out)
	}
	b := out.Bounds()
	return buf.Bytes(), b.Dx(), b.Dy(), err
}

func toNRGBA(img image.Image) *image.NRGBA {
	b := img.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), img, b.Min, draw.Src)
	return dst
}

// removeBgTool is the native (macOS Vision) processor. Where there is no native engine the page
// runs an ONNX model in the WebView and never starts this job.
func removeBgTool() jobs.Tool {
	return jobs.Tool{ID: "image.remove-bg", Mode: jobs.Each, Heavy: true, Run: func(ctx context.Context, t *jobs.Task) (jobs.Result, error) {
		var o RemoveBgOptions
		if err := t.Decode(&o); err != nil {
			return jobs.Result{}, err
		}
		if !removeBgInfo().Native {
			return jobs.Result{}, errors.New("no native background remover on this system")
		}
		img, _, err := imageio.Decode(t.Input)
		if err != nil {
			return jobs.Result{}, err
		}
		t.Progress(0.2)
		mask, err := foregroundMask(img)
		if err != nil {
			return jobs.Result{}, err
		}
		if mask == nil {
			return jobs.Result{}, errors.New("no subject found")
		}
		if err := ctx.Err(); err != nil {
			return jobs.Result{}, err
		}
		t.Progress(0.7)
		masked, err := applyMask(img, mask)
		if err != nil {
			return jobs.Result{}, err
		}
		data, w, h, err := composeOutput(masked, o)
		if err != nil {
			return jobs.Result{}, err
		}
		ext := ".png"
		if o.Format == "jpg" {
			ext = ".jpg"
		}
		path, err := writeOutput(t.Out, t.Input, "-nobg", ext, data)
		if err != nil {
			return jobs.Result{}, err
		}
		return jobs.Result{Outputs: []string{path}, OutSize: int64(len(data)), Note: fmt.Sprintf("%d×%d", w, h)}, nil
	}}
}

var modelsOnce sync.Once

// registerModels declares the ONNX models used where Vision cannot cut out subjects.
// Weights come from the rembg release assets, converted from the original projects. They are downloaded on
// demand and never bundled; see docs/licensing.md for the training-data note.
func registerModels() {
	modelsOnce.Do(func() {
		const rel = "https://github.com/danielgatis/rembg/releases/download/v0.0.0/"
		models.Register(models.Model{
			ID: "isnet-general-use", Group: modelGroup, Tools: []string{"image.remove-bg"},
			Name:        map[string]string{"zh-CN": "IS-Net 通用（高质量）", "en": "IS-Net general (high quality)"},
			Description: map[string]string{"zh-CN": "DIS 项目的通用模型，边缘更细；1024 像素输入，每张图在 CPU 上约需数秒到十几秒。模型按 Apache-2.0 发布，训练数据（DIS5K）另有使用条款，商用前请自行确认。", "en": "General model from the DIS project with finer edges; 1024 px input, several seconds per image on CPU. Released under Apache-2.0; its training data (DIS5K) has its own terms, so check them before commercial use."},
			URL:         rel + "isnet-general-use.onnx", SHA256: "60920e99c45464f2ba57bee2ad08c919a52bbf852739e96947fbb4358c0d964a", Size: 178648008,
			File: "isnet-general-use.onnx", License: "Apache-2.0", LicenseURL: "https://github.com/xuebinqin/DIS/blob/main/LICENSE.md",
			Source: "https://github.com/xuebinqin/DIS", Recommended: true,
		})
		models.Register(models.Model{
			ID: "u2netp", Group: modelGroup, Tools: []string{"image.remove-bg"},
			Name:        map[string]string{"zh-CN": "U²-Net 轻量（快速）", "en": "U²-Net small (fast)"},
			Description: map[string]string{"zh-CN": "仅 4.6 MB，速度快，适合主体清晰的图片；毛发等细节较粗糙。模型按 Apache-2.0 发布，训练数据（DUTS）另有使用条款，商用前请自行确认。", "en": "Only 4.6 MB and fast; good for clear subjects, rougher on hair and fine detail. Released under Apache-2.0; its training data (DUTS) has its own terms, so check them before commercial use."},
			URL:         rel + "u2netp.onnx", SHA256: "309c8469258dda742793dce0ebea8e6dd393174f89934733ecc8b14c76f4ddd8", Size: 4574861,
			File: "u2netp.onnx", License: "Apache-2.0", LicenseURL: "https://github.com/xuebinqin/U-2-Net/blob/master/LICENSE",
			Source: "https://github.com/xuebinqin/U-2-Net",
		})
	})
}
