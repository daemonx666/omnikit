package imagetools

import (
	"context"
	"fmt"
	"os"

	"github.com/daemonx666/omnikit/internal/jobs"
)

type compressOptions struct {
	Quality       int    `json:"quality"`       // 1..100
	Format        string `json:"format"`        // keep | jpeg | webp | avif | png
	MaxDim        int    `json:"maxDim"`        // 0 = no resize
	ReduceColors  bool   `json:"reduceColors"`  // PNG output: lossy palette
	Colors        int    `json:"colors"`        // palette size, default 256
	StripMetadata *bool  `json:"stripMetadata"` // default true
	Background    string `json:"background"`    // for formats without alpha
}

// resolveFormat picks the output format for "keep" or an explicit name.
func resolveFormat(name string, s *source) (outFmt, error) {
	if name == "" || name == "keep" {
		return fromDecoded(s.format), nil
	}
	f, ok := parseFmt(name)
	if !ok {
		return "", fmt.Errorf("unknown format %q", name)
	}
	return f, nil
}

func compressTool() jobs.Tool {
	return jobs.Tool{ID: "image.compress", Mode: jobs.Each, Run: runCompress}
}

func runCompress(ctx context.Context, t *jobs.Task) (jobs.Result, error) {
	var o compressOptions
	if err := t.Decode(&o); err != nil {
		return jobs.Result{}, err
	}
	bg, err := parseColor(o.Background, white)
	if err != nil {
		return jobs.Result{}, err
	}
	strip := o.StripMetadata == nil || *o.StripMetadata
	s, err := load(ctx, t.Input)
	if err != nil {
		return jobs.Result{}, err
	}
	f, err := resolveFormat(o.Format, s)
	if err != nil {
		return jobs.Result{}, err
	}
	kept := fromDecoded(s.format) == f
	img, resized := scaleToFit(s.img, o.MaxDim)
	if err := ctx.Err(); err != nil {
		return jobs.Result{}, err
	}
	t.Progress(0.4)
	colors := 0
	if f == fPNG && o.ReduceColors {
		colors = o.Colors
		if colors < 2 || colors > 256 {
			colors = 256
		}
	}
	data, err := encode(img, f, encOpts{Quality: o.Quality, Colors: colors, BG: bg})
	if err != nil {
		return jobs.Result{}, err
	}
	data = finalize(data, f, s, !strip)
	if err := ctx.Err(); err != nil {
		return jobs.Result{}, err
	}

	note := fmt.Sprintf("%s %s", f.label(), dims(img))
	if f == fJPEG || f == fWEBP || f == fAVIF {
		note += fmt.Sprintf(" q%d", clampQ(o.Quality, 80))
	}
	// Never make a file bigger when the format stays the same.
	if fi, err := os.Stat(t.Input); err == nil && kept && !resized && int64(len(data)) >= fi.Size() {
		out := t.Out.For(t.Input, "-compressed", "")
		if err := copyFile(t.Input, out); err != nil {
			return jobs.Result{}, err
		}
		return jobs.Result{Outputs: []string{out}, Note: note, Data: map[string]any{"keptOriginal": true}}, nil
	}
	out := t.Out.For(t.Input, "-compressed", f.ext())
	if err := writeOut(out, data); err != nil {
		return jobs.Result{}, err
	}
	return jobs.Result{Outputs: []string{out}, Note: note}, nil
}
