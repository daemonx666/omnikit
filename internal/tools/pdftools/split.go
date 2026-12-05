package pdftools

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/daemonx666/omnikit/internal/jobs"
	"github.com/daemonx666/omnikit/internal/outpath"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

type splitOptions struct {
	Mode     string `json:"mode"`     // each | every | ranges | extract
	Every    int    `json:"every"`    // pages per file for mode "every"
	Ranges   string `json:"ranges"`   // "1-3,5,8-" for modes "ranges" and "extract"
	Password string `json:"password"` // encrypted input
}

// splitSpans decides which pages go to which output file.
func splitSpans(o splitOptions, total int) ([][]int, error) {
	switch o.Mode {
	case "", "each":
		var s [][]int
		for p := 1; p <= total; p++ {
			s = append(s, []int{p})
		}
		return s, nil
	case "every":
		if o.Every < 1 {
			return nil, errors.New("pages per file must be at least 1")
		}
		var s [][]int
		for p := 1; p <= total; p += o.Every {
			var span []int
			for q := p; q < p+o.Every && q <= total; q++ {
				span = append(span, q)
			}
			s = append(s, span)
		}
		return s, nil
	case "ranges":
		rs, err := ParseRanges(o.Ranges, total)
		if err != nil {
			return nil, err
		}
		var s [][]int
		for _, r := range rs {
			var span []int
			for p := r.From; p <= r.To; p++ {
				span = append(span, p)
			}
			s = append(s, span)
		}
		return s, nil
	case "extract":
		rs, err := ParseRanges(o.Ranges, total)
		if err != nil {
			return nil, err
		}
		return [][]int{ExpandPages(rs)}, nil
	}
	return nil, fmt.Errorf("unknown split mode %q", o.Mode)
}

// spanName names an output after its pages: name-p1-3.pdf. Pages that are not
// one consecutive run (extract mode) are named from the first and last page.
func spanName(stem string, span []int, width int, mode string) string {
	first, last := span[0], span[len(span)-1]
	if mode == "extract" && len(span) > 1 && last-first+1 != len(span) {
		return fmt.Sprintf("%s-p%d-pages.pdf", stem, len(span))
	}
	return stem + "-" + pageSpec(first, last, width) + ".pdf"
}

func splitTool() jobs.Tool {
	return jobs.Tool{
		ID:   "pdf.split",
		Mode: jobs.Each,
		Run: func(ctx context.Context, t *jobs.Task) (jobs.Result, error) {
			var o splitOptions
			if err := t.Decode(&o); err != nil {
				return jobs.Result{}, err
			}
			data, err := readPDFFile(t.Input)
			if err != nil {
				return jobs.Result{}, err
			}
			src, err := readContext(ctx, data, o.Password, model.SPLIT)
			if err != nil {
				return jobs.Result{}, err
			}
			spans, err := splitSpans(o, src.PageCount)
			if err != nil {
				return jobs.Result{}, err
			}
			stem := stemOf(t.Input)
			width := digits(src.PageCount)

			dir := filepath.Dir(t.Input)
			var folder string
			if len(spans) > 1 {
				folder = t.Out.Named(t.Input, stem+"-split")
				outpath.Release(folder)
				dir = folder
			} else {
				dir = t.Out.Dir(t.Input)
			}
			var written []string
			var created bool
			cleanup := func() {
				for _, f := range written {
					os.Remove(f)
				}
				if folder != "" && created {
					os.Remove(folder)
				}
			}
			var total int64
			for i, span := range spans {
				if err := ctx.Err(); err != nil {
					cleanup()
					return jobs.Result{}, err
				}
				dst, err := pdfcpu.ExtractPages(ctx, src, span, false)
				if err != nil {
					cleanup()
					return jobs.Result{}, err
				}
				var buf bytes.Buffer
				if err := api.WriteContext(ctx, dst, &buf); err != nil {
					cleanup()
					return jobs.Result{}, err
				}
				path := outpath.Free(filepath.Join(dir, spanName(stem, span, width, o.Mode)))
				if folder != "" {
					if err := os.MkdirAll(folder, 0o755); err != nil {
						outpath.Release(path)
						cleanup()
						return jobs.Result{}, err
					}
					created = true
				}
				if err := outpath.Write(path, buf.Bytes()); err != nil {
					cleanup()
					return jobs.Result{}, err
				}
				written = append(written, path)
				total += int64(buf.Len())
				t.Progress(float64(i+1) / float64(len(spans)))
			}
			res := jobs.Result{OutSize: total, Note: fmt.Sprintf("%d", len(written)), Data: map[string]int{"files": len(written), "pages": src.PageCount}}
			if folder != "" {
				res.Outputs = []string{folder}
			} else {
				res.Outputs = written
			}
			return res, nil
		},
	}
}
