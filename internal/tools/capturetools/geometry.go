package capturetools

import (
	"image"
	"math"
)

// The overlay window covers the whole virtual screen and shows the frozen
// capture stretched to its size. The page reports positions as fractions
// (0..1) of the overlay, which makes the result independent of the monitors'
// DPI scaling: the page's CSS pixels, the window's DIPs and the capture's
// physical pixels are all the same fraction.

func clamp01(v float64) float64 {
	if math.IsNaN(v) {
		return 0
	}
	return math.Min(1, math.Max(0, v))
}

// selectionToPixels turns two corner fractions into a pixel rectangle inside a
// w×h image. The corners may come in any order. The result is at least 1×1 and
// ok is false when the image is empty.
func selectionToPixels(x0, y0, x1, y1 float64, w, h int) (r image.Rectangle, ok bool) {
	if w <= 0 || h <= 0 {
		return image.Rectangle{}, false
	}
	ax, bx := clamp01(x0), clamp01(x1)
	ay, by := clamp01(y0), clamp01(y1)
	if ax > bx {
		ax, bx = bx, ax
	}
	if ay > by {
		ay, by = by, ay
	}
	r = image.Rect(
		int(math.Floor(ax*float64(w)+0.5)), int(math.Floor(ay*float64(h)+0.5)),
		int(math.Floor(bx*float64(w)+0.5)), int(math.Floor(by*float64(h)+0.5)),
	)
	if r.Dx() < 1 {
		if r.Min.X >= w {
			r.Min.X = w - 1
		}
		r.Max.X = r.Min.X + 1
	}
	if r.Dy() < 1 {
		if r.Min.Y >= h {
			r.Min.Y = h - 1
		}
		r.Max.Y = r.Min.Y + 1
	}
	return r.Intersect(image.Rect(0, 0, w, h)), true
}

// pixelAtFraction is the pixel under the fractional position (fx, fy).
func pixelAtFraction(fx, fy float64, w, h int) image.Point {
	x := int(math.Floor(clamp01(fx) * float64(w)))
	y := int(math.Floor(clamp01(fy) * float64(h)))
	if x >= w {
		x = w - 1
	}
	if y >= h {
		y = h - 1
	}
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	return image.Pt(x, y)
}

// pinSize is the window size (DIPs) for showing a w×h pixel image at its real
// size on a display with the given scale factor, shrunk to fit maxW×maxH.
func pinSize(w, h int, scale float64, maxW, maxH int) (int, int) {
	if scale <= 0 || math.IsNaN(scale) {
		scale = 1
	}
	fw, fh := float64(w)/scale, float64(h)/scale
	if fw < 1 {
		fw = 1
	}
	if fh < 1 {
		fh = 1
	}
	k := math.Min(1, math.Min(float64(maxW)/fw, float64(maxH)/fh))
	return int(math.Max(1, math.Round(fw*k))), int(math.Max(1, math.Round(fh*k)))
}
