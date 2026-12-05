package imagetools

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	"github.com/daemonx666/omnikit/internal/jobs"
	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

type watermarkOptions struct {
	Text     string  `json:"text"`
	SizePct  float64 `json:"sizePct"`  // font size as % of image width, default 4
	Color    string  `json:"color"`    // default white
	Opacity  float64 `json:"opacity"`  // 0..100, default 50
	Position string  `json:"position"` // tl tc tr ml mc mr bl bc br | tile
	Margin   float64 `json:"margin"`   // % of image width, default 2
	Angle    float64 `json:"angle"`    // tile rotation in degrees, default -30
	Quality  int     `json:"quality"`
	// Shadow draws a faint dark outline so light text stays readable on light photos.
	Shadow bool `json:"shadow"`
}

// textMask renders text into an alpha mask whose size fits the text.
func textMask(text string, fnt font.Face) *image.Alpha {
	lines := strings.Split(strings.ReplaceAll(text, "\r", ""), "\n")
	m := fnt.Metrics()
	lh := m.Height.Ceil()
	maxW := 0
	for _, l := range lines {
		w := font.MeasureString(fnt, l).Ceil()
		maxW = max(maxW, w)
	}
	pad := max(2, lh/8)
	mask := image.NewAlpha(image.Rect(0, 0, maxW+2*pad, lh*len(lines)+2*pad))
	d := &font.Drawer{Dst: mask, Src: image.Opaque, Face: fnt}
	for i, l := range lines {
		d.Dot = fixed.Point26_6{X: fixed.I(pad), Y: fixed.I(pad+i*lh) + m.Ascent}
		d.DrawString(l)
	}
	return mask
}

// rotateMask rotates an alpha mask by deg degrees (bilinear), returning a larger mask.
func rotateMask(src *image.Alpha, deg float64) *image.Alpha {
	if deg == 0 {
		return src
	}
	rad := deg * math.Pi / 180
	cos, sin := math.Cos(rad), math.Sin(rad)
	sw, sh := float64(src.Rect.Dx()), float64(src.Rect.Dy())
	nw := int(math.Ceil(math.Abs(sw*cos) + math.Abs(sh*sin)))
	nh := int(math.Ceil(math.Abs(sw*sin) + math.Abs(sh*cos)))
	dst := image.NewAlpha(image.Rect(0, 0, nw, nh))
	cx, cy := sw/2, sh/2
	ncx, ncy := float64(nw)/2, float64(nh)/2
	at := func(x, y int) float64 {
		if x < 0 || y < 0 || x >= src.Rect.Dx() || y >= src.Rect.Dy() {
			return 0
		}
		return float64(src.Pix[y*src.Stride+x])
	}
	for y := 0; y < nh; y++ {
		for x := 0; x < nw; x++ {
			dx, dy := float64(x)+0.5-ncx, float64(y)+0.5-ncy
			// inverse rotation
			sx := dx*cos + dy*sin + cx - 0.5
			sy := -dx*sin + dy*cos + cy - 0.5
			x0, y0 := int(math.Floor(sx)), int(math.Floor(sy))
			fx, fy := sx-float64(x0), sy-float64(y0)
			v := at(x0, y0)*(1-fx)*(1-fy) + at(x0+1, y0)*fx*(1-fy) + at(x0, y0+1)*(1-fx)*fy + at(x0+1, y0+1)*fx*fy
			dst.Pix[y*dst.Stride+x] = uint8(v + 0.5)
		}
	}
	return dst
}

// stamp composites the mask in colour c at top-left (x, y) onto dst.
func stamp(dst draw.Image, mask *image.Alpha, x, y int, c color.NRGBA) {
	r := image.Rect(x, y, x+mask.Rect.Dx(), y+mask.Rect.Dy())
	draw.DrawMask(dst, r, image.NewUniform(c), image.Point{}, mask, image.Point{}, draw.Over)
}

// anchor returns the top-left of a w×h box placed in the 3×3 grid cell pos inside W×H with margin m.
func anchor(pos string, W, H, w, h, m int) (int, int) {
	if len(pos) != 2 {
		pos = "br"
	}
	var x, y int
	switch pos[1] {
	case 'l':
		x = m
	case 'c':
		x = (W - w) / 2
	default:
		x = W - w - m
	}
	switch pos[0] {
	case 't':
		y = m
	case 'm':
		y = (H - h) / 2
	default:
		y = H - h - m
	}
	return x, y
}

// Watermark draws text on a copy of img. latinOnly reports that only the built-in Latin font was available.
func Watermark(ctx context.Context, img image.Image, o watermarkOptions) (out *image.RGBA, latinOnly bool, err error) {
	if strings.TrimSpace(o.Text) == "" {
		return nil, false, errors.New("watermark text is empty")
	}
	col, err := parseColor(o.Color, white)
	if err != nil {
		return nil, false, err
	}
	opacity := o.Opacity
	if opacity <= 0 {
		opacity = 50
	}
	opacity = math.Min(opacity, 100)
	col.A = uint8(opacity/100*255 + 0.5)
	b := img.Bounds()
	W, H := b.Dx(), b.Dy()
	pct := o.SizePct
	if pct <= 0 {
		pct = 4
	}
	px := math.Max(8, float64(W)*pct/100)
	fnt, latin := pickFont(o.Text)
	if latin {
		for _, r := range o.Text {
			if r > 0x24F && r != '\n' {
				return nil, true, errors.New("no system font with these characters was found; only Latin text is available")
			}
		}
	}
	face, err := opentype.NewFace(fnt, &opentype.FaceOptions{Size: px, DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		return nil, latin, err
	}
	defer face.Close()
	mask := textMask(o.Text, face)
	if err := ctx.Err(); err != nil {
		return nil, latin, err
	}

	dst := image.NewRGBA(image.Rect(0, 0, W, H))
	draw.Draw(dst, dst.Bounds(), img, b.Min, draw.Src)

	shadowCol := color.NRGBA{0, 0, 0, uint8(float64(col.A) * 0.6)}
	if o.Position == "tile" {
		angle := o.Angle
		if angle == 0 {
			angle = -30
		}
		rm := rotateMask(mask, angle)
		gx := int(float64(rm.Rect.Dx()) * 1.6)
		gy := int(float64(rm.Rect.Dy()) * 2.2)
		row := 0
		for y := -rm.Rect.Dy() / 2; y < H; y += gy {
			if err := ctx.Err(); err != nil {
				return nil, latin, err
			}
			off := 0
			if row%2 == 1 {
				off = gx / 2
			}
			for x := -rm.Rect.Dx()/2 + off - gx; x < W; x += gx {
				if o.Shadow {
					stamp(dst, rm, x+1, y+1, shadowCol)
				}
				stamp(dst, rm, x, y, col)
			}
			row++
		}
	} else {
		margin := o.Margin
		if margin <= 0 {
			margin = 2
		}
		m := int(float64(W) * margin / 100)
		x, y := anchor(o.Position, W, H, mask.Rect.Dx(), mask.Rect.Dy(), m)
		if o.Shadow {
			stamp(dst, mask, x+1, y+1, shadowCol)
		}
		stamp(dst, mask, x, y, col)
	}
	return dst, latin, nil
}

func watermarkTool() jobs.Tool {
	return jobs.Tool{ID: "image.watermark-text", Mode: jobs.Each, Run: func(ctx context.Context, t *jobs.Task) (jobs.Result, error) {
		var o watermarkOptions
		if err := t.Decode(&o); err != nil {
			return jobs.Result{}, err
		}
		s, err := load(ctx, t.Input)
		if err != nil {
			return jobs.Result{}, err
		}
		t.Progress(0.3)
		img, latin, err := Watermark(ctx, s.img, o)
		if err != nil {
			return jobs.Result{}, err
		}
		f := fromDecoded(s.format)
		data, err := encode(img, f, encOpts{Quality: clampQ(o.Quality, 92)})
		if err != nil {
			return jobs.Result{}, err
		}
		data = finalize(data, f, s, false)
		if err := ctx.Err(); err != nil {
			return jobs.Result{}, err
		}
		out := t.Out.For(t.Input, "-watermark", f.ext())
		if err := writeOut(out, data); err != nil {
			return jobs.Result{}, err
		}
		return jobs.Result{Outputs: []string{out}, Note: fmt.Sprintf("%s %s", f.label(), dims(img)), Data: map[string]any{"latinOnly": latin}}, nil
	}}
}
