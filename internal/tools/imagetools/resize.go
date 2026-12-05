package imagetools

import (
	"context"
	"errors"
	"fmt"
	"image"

	"github.com/daemonx666/omnikit/internal/jobs"
	"golang.org/x/image/draw"
)

type resizeOptions struct {
	Mode       string  `json:"mode"` // width | height | fit | fill | stretch | percent
	Width      int     `json:"width"`
	Height     int     `json:"height"`
	Percent    float64 `json:"percent"`
	NoUpscale  bool    `json:"noUpscale"`
	Quality    int     `json:"quality"`
	Background string  `json:"background"`
}

// resizePlan is the computed result size; crop means: scale to cover, then centre-crop to W×H.
type resizePlan struct {
	W, H int
	Crop bool
}

// planResize computes the output size for a sw×sh source. It is a pure function so it can be tested.
func planResize(o resizeOptions, sw, sh int) (resizePlan, error) {
	if sw <= 0 || sh <= 0 {
		return resizePlan{}, errors.New("empty image")
	}
	round := func(v float64) int { return max(1, int(v+0.5)) }
	switch o.Mode {
	case "width":
		if o.Width <= 0 {
			return resizePlan{}, errors.New("width is required")
		}
		w := o.Width
		if o.NoUpscale {
			w = min(w, sw)
		}
		return resizePlan{W: w, H: round(float64(sh) * float64(w) / float64(sw))}, nil
	case "height":
		if o.Height <= 0 {
			return resizePlan{}, errors.New("height is required")
		}
		h := o.Height
		if o.NoUpscale {
			h = min(h, sh)
		}
		return resizePlan{W: round(float64(sw) * float64(h) / float64(sh)), H: h}, nil
	case "percent":
		if o.Percent <= 0 {
			return resizePlan{}, errors.New("percent is required")
		}
		p := o.Percent / 100
		if o.NoUpscale {
			p = min(p, 1)
		}
		return resizePlan{W: round(float64(sw) * p), H: round(float64(sh) * p)}, nil
	case "fit", "fill", "stretch":
		if o.Width <= 0 || o.Height <= 0 {
			return resizePlan{}, errors.New("width and height are required")
		}
		bw, bh := o.Width, o.Height
		if o.NoUpscale {
			if o.Mode != "fit" && (bw > sw || bh > sh) {
				// Shrink the box (keeping its shape for fill; clamping per side for stretch).
				if o.Mode == "stretch" {
					bw, bh = min(bw, sw), min(bh, sh)
				} else {
					k := min(float64(sw)/float64(bw), float64(sh)/float64(bh))
					if k < 1 {
						bw, bh = round(float64(bw)*k), round(float64(bh)*k)
					}
				}
			}
		}
		switch o.Mode {
		case "stretch":
			return resizePlan{W: bw, H: bh}, nil
		case "fill":
			return resizePlan{W: bw, H: bh, Crop: true}, nil
		}
		k := min(float64(bw)/float64(sw), float64(bh)/float64(sh))
		if o.NoUpscale {
			k = min(k, 1)
		}
		return resizePlan{W: round(float64(sw) * k), H: round(float64(sh) * k)}, nil
	}
	return resizePlan{}, fmt.Errorf("unknown resize mode %q", o.Mode)
}

// applyResize resamples img as planned.
func applyResize(img image.Image, p resizePlan) image.Image {
	b := img.Bounds()
	if !p.Crop {
		if p.W == b.Dx() && p.H == b.Dy() {
			return img
		}
		return scale(img, p.W, p.H)
	}
	// Cover: crop the source to the target aspect, centred, then scale.
	sw, sh := b.Dx(), b.Dy()
	var cw, ch int
	if sw*p.H > sh*p.W { // source is wider than target
		ch = sh
		cw = max(1, int(float64(sh)*float64(p.W)/float64(p.H)+0.5))
	} else {
		cw = sw
		ch = max(1, int(float64(sw)*float64(p.H)/float64(p.W)+0.5))
	}
	x0, y0 := b.Min.X+(sw-cw)/2, b.Min.Y+(sh-ch)/2
	src := image.Rect(x0, y0, x0+cw, y0+ch)
	dst := image.NewRGBA(image.Rect(0, 0, p.W, p.H))
	var s draw.Scaler = draw.CatmullRom
	if cw > 4*p.W && ch > 4*p.H {
		s = draw.ApproxBiLinear
	}
	s.Scale(dst, dst.Bounds(), img, src, draw.Src, nil)
	return dst
}

func resizeTool() jobs.Tool {
	return jobs.Tool{ID: "image.resize", Mode: jobs.Each, Run: func(ctx context.Context, t *jobs.Task) (jobs.Result, error) {
		var o resizeOptions
		if err := t.Decode(&o); err != nil {
			return jobs.Result{}, err
		}
		bg, err := parseColor(o.Background, white)
		if err != nil {
			return jobs.Result{}, err
		}
		s, err := load(ctx, t.Input)
		if err != nil {
			return jobs.Result{}, err
		}
		plan, err := planResize(o, s.w(), s.h())
		if err != nil {
			return jobs.Result{}, err
		}
		if plan.W > 30000 || plan.H > 30000 || plan.W*plan.H > 200_000_000 {
			return jobs.Result{}, errors.New("target size is too large")
		}
		t.Progress(0.3)
		img := applyResize(s.img, plan)
		if err := ctx.Err(); err != nil {
			return jobs.Result{}, err
		}
		f := fromDecoded(s.format)
		data, err := encode(img, f, encOpts{Quality: clampQ(o.Quality, 92), BG: bg})
		if err != nil {
			return jobs.Result{}, err
		}
		data = finalize(data, f, s, false)
		out := t.Out.For(t.Input, fmt.Sprintf("-%dx%d", plan.W, plan.H), f.ext())
		if err := writeOut(out, data); err != nil {
			return jobs.Result{}, err
		}
		return jobs.Result{Outputs: []string{out}, Note: fmt.Sprintf("%d×%d → %d×%d", s.w(), s.h(), plan.W, plan.H)}, nil
	}}
}
