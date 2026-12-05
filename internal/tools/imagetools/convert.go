package imagetools

import (
	"context"
	"fmt"

	"github.com/daemonx666/omnikit/internal/jobs"
)

type convertOptions struct {
	Format     string `json:"format"`     // jpeg | png | webp | avif | bmp | tiff | gif | ico
	Quality    int    `json:"quality"`    // lossy formats, default 90
	Background string `json:"background"` // formats without alpha, default white
}

func convertTool() jobs.Tool {
	return jobs.Tool{ID: "image.convert", Mode: jobs.Each, Run: func(ctx context.Context, t *jobs.Task) (jobs.Result, error) {
		var o convertOptions
		if err := t.Decode(&o); err != nil {
			return jobs.Result{}, err
		}
		f, ok := parseFmt(o.Format)
		if !ok {
			return jobs.Result{}, fmt.Errorf("unknown format %q", o.Format)
		}
		bg, err := parseColor(o.Background, white)
		if err != nil {
			return jobs.Result{}, err
		}
		s, err := load(ctx, t.Input)
		if err != nil {
			return jobs.Result{}, err
		}
		t.Progress(0.4)
		data, err := encode(s.img, f, encOpts{Quality: clampQ(o.Quality, 90), BG: bg})
		if err != nil {
			return jobs.Result{}, err
		}
		data = finalize(data, f, s, false)
		if err := ctx.Err(); err != nil {
			return jobs.Result{}, err
		}
		out := t.Out.For(t.Input, "", f.ext())
		if err := writeOut(out, data); err != nil {
			return jobs.Result{}, err
		}
		return jobs.Result{Outputs: []string{out}, Note: fmt.Sprintf("%s → %s %s", s.format, f.label(), dims(s.img))}, nil
	}}
}
