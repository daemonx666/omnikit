package pdftools

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/daemonx666/omnikit/internal/jobs"
	"github.com/daemonx666/omnikit/internal/outpath"
)

type fromImagesOptions struct {
	PageSize    string  `json:"pageSize"`    // fit | a4 | letter
	Orientation string  `json:"orientation"` // auto | portrait | landscape (fixed page sizes)
	Margin      float64 `json:"margin"`      // millimetres
	DPI         int     `json:"dpi"`         // "fit" mode: pixels per inch of the page size
	Name        string  `json:"name"`
}

const mm = 72.0 / 25.4

// pageSizePt returns the page for an image of w×h pixels.
func pagePlan(o fromImagesOptions, w, h int) (pw, ph float64) {
	margin := o.Margin * mm
	switch o.PageSize {
	case "a4", "letter":
		pw, ph = 595.276, 841.89
		if o.PageSize == "letter" {
			pw, ph = 612, 792
		}
		land := w > h
		switch o.Orientation {
		case "portrait":
			land = false
		case "landscape":
			land = true
		}
		if land {
			pw, ph = ph, pw
		}
		return pw, ph
	}
	dpi := float64(o.DPI)
	if dpi <= 0 {
		dpi = 150
	}
	return float64(w)*72/dpi + 2*margin, float64(h)*72/dpi + 2*margin
}

// BuildImagePDF makes one PDF from image files (one page per image).
func BuildImagePDF(ctx context.Context, files []string, o fromImagesOptions, progress func(float64)) ([]byte, error) {
	var pages []pdfPage
	for i, f := range files {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		im, err := loadImage(f)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", filepath.Base(f), err)
		}
		pw, ph := pagePlan(o, im.W, im.H)
		x, y, w, h := fitRect(float64(im.W), float64(im.H), pw, ph, o.Margin*mm)
		pages = append(pages, pdfPage{W: pw, H: ph, Images: []pdfImage{im}, Place: []pdfPlace{{0, x, y, w, h}}})
		if progress != nil {
			progress(float64(i+1) / float64(len(files)) * 0.95)
		}
	}
	var buf bytes.Buffer
	if err := writePDF(&buf, pages); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func fromImagesTool() jobs.Tool {
	return jobs.Tool{
		ID:   "pdf.from-images",
		Mode: jobs.Combine,
		Run: func(ctx context.Context, t *jobs.Task) (jobs.Result, error) {
			var o fromImagesOptions
			if err := t.Decode(&o); err != nil {
				return jobs.Result{}, err
			}
			if len(t.Inputs) == 0 {
				return jobs.Result{}, errors.New("no images")
			}
			if o.Margin < 0 || o.Margin > 100 {
				return jobs.Result{}, errors.New("margin must be between 0 and 100 mm")
			}
			data, err := BuildImagePDF(ctx, t.Inputs, o, t.Progress)
			if err != nil {
				return jobs.Result{}, err
			}
			out := t.Out.Named(t.Inputs[0], cleanName(o.Name, "images.pdf", ".pdf"))
			if err := outpath.Write(out, data); err != nil {
				return jobs.Result{}, err
			}
			return jobs.Result{Outputs: []string{out}, Note: fmt.Sprintf("%d p", len(t.Inputs)), Data: map[string]int{"pages": len(t.Inputs)}}, nil
		},
	}
}
