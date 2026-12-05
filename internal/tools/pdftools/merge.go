package pdftools

import (
	"bytes"
	"context"
	"errors"
	"fmt"

	"github.com/daemonx666/omnikit/internal/jobs"
	"github.com/daemonx666/omnikit/internal/outpath"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

type mergeOptions struct {
	Bookmarks bool   `json:"bookmarks"` // one bookmark per source file
	Name      string `json:"name"`      // output file name
	Password  string `json:"password"`  // for encrypted inputs (same for all)
}

func mergeTool() jobs.Tool {
	return jobs.Tool{
		ID:   "pdf.merge",
		Mode: jobs.Combine,
		Run: func(ctx context.Context, t *jobs.Task) (jobs.Result, error) {
			var o mergeOptions
			if err := t.Decode(&o); err != nil {
				return jobs.Result{}, err
			}
			if len(t.Inputs) < 2 {
				return jobs.Result{}, errors.New("needs at least 2 files")
			}
			conf := newConf(o.Password, model.MERGECREATE)
			conf.CreateBookmarks = o.Bookmarks
			var buf bytes.Buffer
			if err := api.Merge(ctx, "", t.Inputs, &buf, conf, false); err != nil {
				return jobs.Result{}, mapPDFErr(err, o.Password)
			}
			t.Progress(0.9)
			pages, _ := api.PageCount(ctx, bytes.NewReader(buf.Bytes()), newConf("", model.VALIDATE))
			out := t.Out.Named(t.Inputs[0], cleanName(o.Name, "merged.pdf", ".pdf"))
			if err := outpath.Write(out, buf.Bytes()); err != nil {
				return jobs.Result{}, err
			}
			return jobs.Result{Outputs: []string{out}, Note: fmt.Sprintf("%d p", pages), Data: map[string]int{"pages": pages, "files": len(t.Inputs)}}, nil
		},
	}
}
