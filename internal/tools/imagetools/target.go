package imagetools

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"os"

	"github.com/daemonx666/omnikit/internal/jobs"
)

type targetOptions struct {
	TargetBytes int64  `json:"targetBytes"`
	Format      string `json:"format"`     // keep | jpeg | webp | avif | png
	MinQuality  int    `json:"minQuality"` // quality floor before downscaling, default 30
	Background  string `json:"background"`
}

// pngLevels are the palette sizes tried (best first) when a PNG must get smaller; 0 = lossless.
var pngLevels = []int{0, 256, 128, 64, 32, 16}

// ErrTargetUnreachable is returned when even the smallest allowed image is above the target.
var ErrTargetUnreachable = errors.New("cannot reach the target size")

type searchResult struct {
	data    []byte
	quality int // quality, or palette size for PNG (0 = lossless)
	w, h    int
}

// searchTarget finds the best encoding of img that is at most target bytes.
// It binary searches the quality; when even the floor is too big it downscales by ~15% and retries.
func searchTarget(ctx context.Context, img image.Image, f outFmt, target int64, minQ int, bg encOpts, progress func(float64)) (searchResult, error) {
	enc := func(im image.Image, level int) ([]byte, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		o := bg
		if f == fPNG {
			o.Colors = level
		} else {
			o.Quality = level
		}
		return encode(im, f, o)
	}
	// levels: index 0 = best quality.
	var levels []int
	if f == fPNG {
		levels = pngLevels
	} else {
		for q := 95; q >= minQ; q-- {
			levels = append(levels, q)
		}
	}
	cur := img
	for step := 0; step < 30; step++ {
		if progress != nil {
			progress(min(0.9, 0.1+float64(step)*0.1))
		}
		best, err := enc(cur, levels[0])
		if err != nil {
			return searchResult{}, err
		}
		if int64(len(best)) <= target {
			return searchResult{best, levels[0], cur.Bounds().Dx(), cur.Bounds().Dy()}, nil
		}
		worst, err := enc(cur, levels[len(levels)-1])
		if err != nil {
			return searchResult{}, err
		}
		if int64(len(worst)) <= target {
			// Find the first (best) level that fits; sizes fall as the index grows.
			lo, hi := 0, len(levels)-1 // levels[lo] too big, levels[hi] fits
			res := searchResult{worst, levels[hi], cur.Bounds().Dx(), cur.Bounds().Dy()}
			for hi-lo > 1 {
				mid := (lo + hi) / 2
				d, err := enc(cur, levels[mid])
				if err != nil {
					return searchResult{}, err
				}
				if int64(len(d)) <= target {
					hi = mid
					res = searchResult{d, levels[mid], cur.Bounds().Dx(), cur.Bounds().Dy()}
				} else {
					lo = mid
				}
			}
			return res, nil
		}
		// Downscale: aim at the size ratio, but at least 5% and at most 25% per step.
		ratio := float64(target) / float64(len(worst))
		k := min(0.95, max(0.75, math.Sqrt(ratio)*0.97))
		b := cur.Bounds()
		nw, nh := int(float64(b.Dx())*k), int(float64(b.Dy())*k)
		if nw < 16 || nh < 16 {
			return searchResult{}, ErrTargetUnreachable
		}
		cur = scale(cur, nw, nh)
	}
	return searchResult{}, ErrTargetUnreachable
}

func compressTargetTool() jobs.Tool {
	return jobs.Tool{ID: "image.compress-target", Mode: jobs.Each, Heavy: true, Run: runCompressTarget}
}

func runCompressTarget(ctx context.Context, t *jobs.Task) (jobs.Result, error) {
	var o targetOptions
	if err := t.Decode(&o); err != nil {
		return jobs.Result{}, err
	}
	if o.TargetBytes < 1024 {
		return jobs.Result{}, errors.New("target size must be at least 1 KB")
	}
	bg, err := parseColor(o.Background, white)
	if err != nil {
		return jobs.Result{}, err
	}
	s, err := load(ctx, t.Input)
	if err != nil {
		return jobs.Result{}, err
	}
	f, err := resolveFormat(o.Format, s)
	if err != nil {
		return jobs.Result{}, err
	}
	if f != fJPEG && f != fWEBP && f != fAVIF && f != fPNG {
		return jobs.Result{}, fmt.Errorf("%s output has no size control; choose JPEG, WebP, AVIF or PNG", f.label())
	}
	kept := fromDecoded(s.format) == f
	if fi, err := os.Stat(t.Input); err == nil && kept && fi.Size() <= o.TargetBytes {
		out := t.Out.For(t.Input, "-compressed", "")
		if err := copyFile(t.Input, out); err != nil {
			return jobs.Result{}, err
		}
		return jobs.Result{Outputs: []string{out}, Note: fmt.Sprintf("%s %s", f.label(), dims(s.img)),
			Data: map[string]any{"keptOriginal": true, "size": fi.Size(), "target": o.TargetBytes}}, nil
	}
	minQ := o.MinQuality
	if minQ < 5 || minQ > 90 {
		minQ = 30
	}
	t.Progress(0.05)
	res, err := searchTarget(ctx, s.img, f, o.TargetBytes, minQ, encOpts{BG: bg}, t.Progress)
	if err != nil {
		return jobs.Result{}, err
	}
	data := finalize(res.data, f, s, false)
	// Adding the ICC profile can push a result just over the target; if so drop it again.
	if int64(len(data)) > o.TargetBytes {
		data = res.data
	}
	out := t.Out.For(t.Input, "-compressed", f.ext())
	if err := writeOut(out, data); err != nil {
		return jobs.Result{}, err
	}
	note := fmt.Sprintf("%s %d×%d", f.label(), res.w, res.h)
	if f != fPNG {
		note += fmt.Sprintf(" q%d", res.quality)
	}
	return jobs.Result{Outputs: []string{out}, Note: note, Data: map[string]any{
		"size": len(data), "target": o.TargetBytes, "quality": res.quality, "width": res.w, "height": res.h,
	}}, nil
}
