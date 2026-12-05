package desktop

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"

	"golang.org/x/image/draw"
)

// TemplateIcon draws the macOS menu bar icon: a black rounded square ring with
// a dot, on transparency, size×size pixels (use 36 for @2x menu bars).
func TemplateIcon(size int) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	s := float64(size)
	pad, r, stroke := s*0.12, s*0.24, s*0.11
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			px, py := float64(x)+0.5, float64(y)+0.5
			// Signed distance to a rounded rect, then keep a band (the ring).
			d := roundedRectDist(px, py, pad, pad, s-pad, s-pad, r)
			a := clamp01(0.5 - (math.Abs(d+stroke/2) - stroke/2))
			// Centre dot.
			cd := math.Hypot(px-s/2, py-s/2) - s*0.13
			a = math.Max(a, clamp01(0.5-cd))
			if a > 0 {
				img.SetNRGBA(x, y, color.NRGBA{A: uint8(a * 255)})
			}
		}
	}
	return encode(img)
}

// ScaledIcon resizes a PNG (the app icon) to size×size for the Windows tray.
// It returns nil if src is not a valid image.
func ScaledIcon(src []byte, size int) []byte {
	in, _, err := image.Decode(bytes.NewReader(src))
	if err != nil {
		return nil
	}
	out := image.NewNRGBA(image.Rect(0, 0, size, size))
	draw.CatmullRom.Scale(out, out.Bounds(), in, in.Bounds(), draw.Over, nil)
	return encode(out)
}

func roundedRectDist(px, py, x0, y0, x1, y1, r float64) float64 {
	cx, cy := (x0+x1)/2, (y0+y1)/2
	hx, hy := (x1-x0)/2-r, (y1-y0)/2-r
	qx, qy := math.Abs(px-cx)-hx, math.Abs(py-cy)-hy
	return math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0) - r
}

func clamp01(v float64) float64 { return math.Min(1, math.Max(0, v)) }

func encode(img image.Image) []byte {
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}
