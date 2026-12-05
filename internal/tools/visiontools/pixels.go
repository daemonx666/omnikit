package visiontools

import (
	"image"
	"image/draw"
)

// toRGBA returns img as *image.RGBA with its origin at (0,0), copying only when needed.
func toRGBA(img image.Image) *image.RGBA {
	if p, ok := img.(*image.RGBA); ok && p.Rect.Min == (image.Point{}) {
		return p
	}
	b := img.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), img, b.Min, draw.Src)
	return dst
}
