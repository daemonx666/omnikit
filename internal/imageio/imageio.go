// Package imageio decodes images from disk for every tool that needs pixels
// (image tools, thumbnails, images to PDF).
//
// Base formats come from the standard library and golang.org/x/image.
// The image tools extend this package (AVIF, HEIC, EXIF orientation); other
// packages should always decode through Decode so they get every format.
package imageio

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/jpeg"
	"os"

	_ "image/gif"
	_ "image/png"

	"golang.org/x/image/draw"

	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
)

// Decoder decodes a file the registered image.Decode formats cannot (e.g. HEIC via the OS).
// It returns ok=false when it does not handle the file.
type Decoder func(path string, head []byte) (img image.Image, format string, ok bool, err error)

var extra []Decoder

// RegisterDecoder adds a decoder tried before the standard ones.
func RegisterDecoder(d Decoder) { extra = append(extra, d) }

// Decode reads an image file. format is a short lowercase name ("jpeg", "png", "heic"…).
func Decode(path string) (image.Image, string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, "", err
	}
	head := data
	if len(head) > 64 {
		head = head[:64]
	}
	for _, d := range extra {
		img, format, ok, err := d(path, head)
		if ok {
			if err != nil {
				return nil, "", err
			}
			return limitCheck(img, format)
		}
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err == nil && cfg.Width*cfg.Height > MaxPixels {
		return nil, "", fmt.Errorf("image too large (%d×%d)", cfg.Width, cfg.Height)
	}
	img, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, "", fmt.Errorf("unsupported or damaged image: %w", err)
	}
	if format == "jpeg" {
		img = applyOrientation(img, jpegOrientation(data))
	}
	return img, format, nil
}

// MaxPixels is the largest image (width×height) the tools decode; bigger files are refused
// so a malicious or accidental huge image cannot exhaust memory.
const MaxPixels = 150_000_000

func limitCheck(img image.Image, format string) (image.Image, string, error) {
	b := img.Bounds()
	if b.Dx()*b.Dy() > MaxPixels {
		return nil, "", fmt.Errorf("image too large (%d×%d)", b.Dx(), b.Dy())
	}
	return img, format, nil
}

// Fit scales img down (never up) to fit in maxW×maxH, keeping the aspect ratio.
func Fit(img image.Image, maxW, maxH int) image.Image {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= maxW && h <= maxH || w == 0 || h == 0 {
		return img
	}
	scale := min(float64(maxW)/float64(w), float64(maxH)/float64(h))
	nw, nh := max(1, int(float64(w)*scale+0.5)), max(1, int(float64(h)*scale+0.5))
	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Src, nil)
	return dst
}

// Thumbnail returns a small JPEG data URL for the file, for file lists.
func Thumbnail(path string, size int) (string, error) {
	img, _, err := Decode(path)
	if err != nil {
		return "", err
	}
	img = Fit(img, size, size)
	// Flatten transparency onto white so JPEG looks right.
	b := img.Bounds()
	flat := image.NewRGBA(b)
	draw.Draw(flat, b, image.White, image.Point{}, draw.Src)
	draw.Draw(flat, b, img, b.Min, draw.Over)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, flat, &jpeg.Options{Quality: 80}); err != nil {
		return "", err
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}
