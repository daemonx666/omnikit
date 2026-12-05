package imagetools

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/daemonx666/omnikit/internal/imageio"
	"github.com/daemonx666/omnikit/internal/outpath"
	"github.com/gen2brain/avif"
	"github.com/gen2brain/webp"
	"golang.org/x/image/bmp"
	"golang.org/x/image/draw"
	"golang.org/x/image/tiff"
)

// Exts are the input extensions the batch tools accept (what imageio can decode).
var Exts = []string{"jpg", "jpeg", "png", "webp", "gif", "bmp", "tif", "tiff", "avif", "heic", "heif"}

type outFmt string

const (
	fJPEG outFmt = "jpeg"
	fPNG  outFmt = "png"
	fWEBP outFmt = "webp"
	fAVIF outFmt = "avif"
	fBMP  outFmt = "bmp"
	fTIFF outFmt = "tiff"
	fGIF  outFmt = "gif"
	fICO  outFmt = "ico"
)

func parseFmt(s string) (outFmt, bool) {
	switch strings.ToLower(s) {
	case "jpeg", "jpg":
		return fJPEG, true
	case "png":
		return fPNG, true
	case "webp":
		return fWEBP, true
	case "avif":
		return fAVIF, true
	case "bmp":
		return fBMP, true
	case "tiff", "tif":
		return fTIFF, true
	case "gif":
		return fGIF, true
	case "ico":
		return fICO, true
	}
	return "", false
}

func (f outFmt) ext() string {
	switch f {
	case fJPEG:
		return ".jpg"
	case fTIFF:
		return ".tif"
	}
	return "." + string(f)
}

func (f outFmt) label() string {
	if f == fJPEG {
		return "JPEG"
	}
	return strings.ToUpper(string(f))
}

// keepsAlpha reports whether the format stores transparency in our encoders.
func (f outFmt) keepsAlpha() bool {
	switch f {
	case fPNG, fWEBP, fAVIF, fTIFF, fICO:
		return true
	}
	return false
}

// fromDecoded maps imageio's format name to the format used when "keep format" is chosen.
func fromDecoded(name string) outFmt {
	if f, ok := parseFmt(name); ok {
		return f
	}
	return fJPEG // heic and anything else
}

// source is a decoded input image.
type source struct {
	path   string
	img    image.Image
	format string // imageio name: jpeg, png, heic…
}

func (s *source) w() int { return s.img.Bounds().Dx() }
func (s *source) h() int { return s.img.Bounds().Dy() }

// load decodes an input and refuses animated GIFs (they would silently lose frames).
func load(ctx context.Context, path string) (*source, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	img, format, err := imageio.Decode(path)
	if err != nil {
		return nil, err
	}
	if format == "gif" {
		if f, err := os.Open(path); err == nil {
			g, derr := gif.DecodeAll(f)
			f.Close()
			if derr == nil && len(g.Image) > 1 {
				return nil, errors.New("animated GIF is not supported")
			}
		}
	}
	return &source{path: path, img: img, format: format}, nil
}

// jpegMeta returns the segments to re-insert when writing a JPEG derived from this source.
func (s *source) jpegMeta(all bool) [][]byte {
	if s.format != "jpeg" {
		return nil
	}
	data, err := os.ReadFile(s.path)
	if err != nil {
		return nil
	}
	return jpegCarryOver(data, all)
}

// encOpts are the encoder settings.
type encOpts struct {
	Quality int         // 1..100 for lossy formats
	Colors  int         // PNG: quantize to this many colours (0 = lossless)
	BG      color.NRGBA // background for formats without alpha
	Speed   int         // AVIF speed (0 = default 8)
}

var white = color.NRGBA{255, 255, 255, 255}

func hasAlpha(img image.Image) bool {
	if o, ok := img.(interface{ Opaque() bool }); ok {
		return !o.Opaque()
	}
	return true
}

// flatten composites img onto bg when it has transparency.
func flatten(img image.Image, bg color.NRGBA) image.Image {
	if !hasAlpha(img) {
		return img
	}
	b := img.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(bg), image.Point{}, draw.Src)
	draw.Draw(dst, dst.Bounds(), img, b.Min, draw.Over)
	return dst
}

// parseColor reads "#rgb", "#rrggbb" or "#rrggbbaa". Empty gives def.
func parseColor(s string, def color.NRGBA) (color.NRGBA, error) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if s == "" {
		return def, nil
	}
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 && len(s) != 8 {
		return def, fmt.Errorf("invalid colour %q", s)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return def, fmt.Errorf("invalid colour %q", s)
	}
	if len(s) == 6 {
		return color.NRGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 255}, nil
	}
	return color.NRGBA{uint8(v >> 24), uint8(v >> 16), uint8(v >> 8), uint8(v)}, nil
}

func clampQ(q, def int) int {
	if q <= 0 {
		return def
	}
	return min(q, 100)
}

// encode writes img in format f.
func encode(img image.Image, f outFmt, o encOpts) ([]byte, error) {
	var buf bytes.Buffer
	if !f.keepsAlpha() {
		bg := o.BG
		if bg.A == 0 {
			bg = white
		}
		img = flatten(img, bg)
	}
	var err error
	switch f {
	case fJPEG:
		err = jpeg.Encode(&buf, img, &jpeg.Options{Quality: clampQ(o.Quality, 85)})
	case fPNG:
		err = encodePNG(&buf, img, o.Colors)
	case fWEBP:
		err = webp.Encode(&buf, img, webp.Options{Quality: clampQ(o.Quality, 80), Method: 4})
	case fAVIF:
		speed := o.Speed
		if speed <= 0 {
			speed = 8
		}
		q := clampQ(o.Quality, 60)
		err = avif.Encode(&buf, img, avif.Options{Quality: q, QualityAlpha: q, Speed: speed})
	case fBMP:
		err = bmp.Encode(&buf, img)
	case fTIFF:
		err = tiff.Encode(&buf, img, &tiff.Options{Compression: tiff.Deflate, Predictor: true})
	case fGIF:
		err = gif.Encode(&buf, img, &gif.Options{NumColors: 256, Quantizer: medianQuantizer{}, Drawer: draw.FloydSteinberg})
	case fICO:
		return encodeICO(img)
	default:
		err = fmt.Errorf("unsupported output format %q", f)
	}
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// encodePNG writes a PNG with maximum deflate; colors > 0 quantizes first.
func encodePNG(w io.Writer, img image.Image, colors int) error {
	if colors > 1 {
		img = Quantize(img, min(colors, 256))
	}
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	return enc.Encode(w, img)
}

// encodeICO writes a single-image ICO (PNG inside), fitting the image into 256×256.
func encodeICO(img image.Image) ([]byte, error) {
	img = imageio.Fit(img, 256, 256)
	p, err := pngBytes(img)
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	return buildICO([]icoEntry{{w: b.Dx(), h: b.Dy(), png: p}}), nil
}

func pngBytes(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// finalize adds carried-over JPEG metadata when both source and output are JPEG.
func finalize(data []byte, f outFmt, s *source, keepAll bool) []byte {
	if f != fJPEG || s == nil {
		return data
	}
	return jpegInsert(data, s.jpegMeta(keepAll))
}

// scale resamples img to w×h (CatmullRom; bilinear for very large reductions to stay fast).
func scale(img image.Image, w, h int) *image.RGBA {
	b := img.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	var s draw.Scaler = draw.CatmullRom
	if b.Dx() > 4*w && b.Dy() > 4*h {
		s = draw.ApproxBiLinear
	}
	s.Scale(dst, dst.Bounds(), img, b, draw.Src, nil)
	return dst
}

// scaleToFit scales so the longest side is at most maxDim; it never upscales. Returns img unchanged if no change.
func scaleToFit(img image.Image, maxDim int) (image.Image, bool) {
	if maxDim <= 0 {
		return img, false
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if max(w, h) <= maxDim {
		return img, false
	}
	r := float64(maxDim) / float64(max(w, h))
	return scale(img, max(1, int(float64(w)*r+0.5)), max(1, int(float64(h)*r+0.5))), true
}

func dims(img image.Image) string {
	b := img.Bounds()
	return fmt.Sprintf("%d×%d", b.Dx(), b.Dy())
}

// writeOut writes data to the next free output path built from input.
func writeOut(path string, data []byte) error { return outpath.Write(path, data) }

// copyFile copies src to the free path dst atomically.
func copyFile(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		outpath.Release(dst)
		return err
	}
	return outpath.Write(dst, data)
}
