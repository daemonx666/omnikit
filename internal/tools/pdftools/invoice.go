package pdftools

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/daemonx666/omnikit/internal/jobs"
	"github.com/daemonx666/omnikit/internal/outpath"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

type invoiceOptions struct {
	PerPage     int     `json:"perPage"`     // invoices per sheet: 2 or 4
	Orientation string  `json:"orientation"` // sheet: portrait | landscape
	CutLines    bool    `json:"cutLines"`    // dashed lines between invoices
	AllPages    bool    `json:"allPages"`    // every page of a PDF, not just the first
	Rotate      bool    `json:"rotate"`      // turn an invoice 90° when it fits the cell better
	Margin      float64 `json:"margin"`      // millimetres around each invoice
	Name        string  `json:"name"`
	Password    string  `json:"password"`
}

const (
	a4W = 595.276
	a4H = 841.89
)

// invoiceGrid returns columns and rows for n invoices on a sheet.
func invoiceGrid(n int, landscape bool) (cols, rows int, err error) {
	switch n {
	case 2:
		if landscape {
			return 2, 1, nil
		}
		return 1, 2, nil
	case 4:
		return 2, 2, nil
	case 6:
		if landscape {
			return 3, 2, nil
		}
		return 2, 3, nil
	}
	return 0, 0, fmt.Errorf("invoices per page must be 2, 4 or 6")
}

func isPDFPath(p string) bool { return strings.EqualFold(filepath.Ext(p), ".pdf") }

// cutLinesPDF makes a transparent sheet with dashed lines between the cells.
func cutLinesPDF(w, h float64, cols, rows int) ([]byte, error) {
	var ops strings.Builder
	ops.WriteString("q 0.4 G 0.8 w [5 4] 0 d\n")
	for c := 1; c < cols; c++ {
		x := w * float64(c) / float64(cols)
		fmt.Fprintf(&ops, "%s 0 m %s %s l S\n", fnum(x), fnum(x), fnum(h))
	}
	for r := 1; r < rows; r++ {
		y := h * float64(r) / float64(rows)
		fmt.Fprintf(&ops, "0 %s m %s %s l S\n", fnum(y), fnum(w), fnum(y))
	}
	ops.WriteString("Q\n")
	var buf bytes.Buffer
	if err := writePDF(&buf, []pdfPage{{W: w, H: h, Ops: ops.String()}}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// LayoutInvoices places the invoices (PDF pages and images) n per A4 sheet.
// PDF pages stay vector: they are placed as form XObjects by pdfcpu.
func LayoutInvoices(ctx context.Context, files []string, o invoiceOptions, progress func(float64)) (data []byte, invoices int, err error) {
	if progress == nil {
		progress = func(float64) {}
	}
	landscape := o.Orientation == "landscape"
	cols, rows, err := invoiceGrid(o.PerPage, landscape)
	if err != nil {
		return nil, 0, err
	}
	if o.Margin < 0 || o.Margin > 40 {
		return nil, 0, errors.New("margin must be between 0 and 40 mm")
	}
	// 1. Every input becomes a small PDF with the pages to place.
	var parts [][]byte
	for i, f := range files {
		if err := ctx.Err(); err != nil {
			return nil, 0, err
		}
		name := filepath.Base(f)
		if isPDFPath(f) {
			raw, err := readPDFFile(f)
			if err != nil {
				return nil, 0, fmt.Errorf("%s: %w", name, err)
			}
			src, err := readContext(ctx, raw, o.Password, model.COLLECT)
			if err != nil {
				return nil, 0, fmt.Errorf("%s: %w", name, err)
			}
			pages := []int{1}
			if o.AllPages {
				pages = pages[:0]
				for p := 1; p <= src.PageCount; p++ {
					pages = append(pages, p)
				}
			}
			dst, err := pdfcpu.ExtractPages(ctx, src, pages, false)
			if err != nil {
				return nil, 0, fmt.Errorf("%s: %w", name, err)
			}
			var buf bytes.Buffer
			if err := api.WriteContext(ctx, dst, &buf); err != nil {
				return nil, 0, fmt.Errorf("%s: %w", name, err)
			}
			parts = append(parts, buf.Bytes())
			invoices += len(pages)
		} else {
			b, err := BuildImagePDF(ctx, []string{f}, fromImagesOptions{PageSize: "fit", DPI: 150}, nil)
			if err != nil {
				return nil, 0, err
			}
			parts = append(parts, b)
			invoices++
		}
		progress(float64(i+1) / float64(len(files)) * 0.5)
	}
	// 2. One PDF with all invoice pages in order.
	merged := parts[0]
	if len(parts) > 1 {
		readers := make([]io.ReadSeeker, len(parts))
		for i, p := range parts {
			readers[i] = rs(p)
		}
		var buf bytes.Buffer
		if err := api.MergeRaw(ctx, readers, &buf, false, newConf("", model.MERGECREATE)); err != nil {
			return nil, 0, err
		}
		merged = buf.Bytes()
	}
	progress(0.65)
	// 3. N-up onto A4 sheets.
	pw, ph := a4W, a4H
	if landscape {
		pw, ph = ph, pw
	}
	nup := &model.NUp{
		PageSize: "A4",
		PageDim:  &types.Dim{Width: pw, Height: ph},
		UserDim:  true,
		Orient:   model.RightDown,
		Grid:     &types.Dim{Width: float64(cols), Height: float64(rows)},
		Margin:   o.Margin * mm,
		Enforce:  o.Rotate,
		InpUnit:  types.POINTS,
	}
	var out bytes.Buffer
	if err := api.NUp(ctx, rs(merged), &out, nil, nil, nup, newConf("", model.NUP)); err != nil {
		return nil, 0, err
	}
	progress(0.85)
	result := out.Bytes()
	// 4. Cut lines as a one-page PDF stamped on every sheet.
	if o.CutLines {
		lines, err := cutLinesPDF(pw, ph, cols, rows)
		if err != nil {
			return nil, 0, err
		}
		conf := newConf("", model.ADDWATERMARKS)
		wm, err := api.PDFWatermarkForReadSeeker(ctx, rs(lines), 1, "scale:1 abs, pos:c, rot:0, opacity:1", true, false, types.POINTS)
		if err != nil {
			return nil, 0, err
		}
		var stamped bytes.Buffer
		if err := api.AddWatermarks(ctx, rs(result), &stamped, nil, wm, conf); err != nil {
			return nil, 0, err
		}
		result = stamped.Bytes()
	}
	progress(1)
	return result, invoices, nil
}

func invoiceTool() jobs.Tool {
	return jobs.Tool{
		ID:    "office.invoice-layout",
		Mode:  jobs.Combine,
		Heavy: true,
		Run: func(ctx context.Context, t *jobs.Task) (jobs.Result, error) {
			var o invoiceOptions
			if err := t.Decode(&o); err != nil {
				return jobs.Result{}, err
			}
			if o.PerPage == 0 {
				o.PerPage = 2
			}
			data, n, err := LayoutInvoices(ctx, t.Inputs, o, t.Progress)
			if err != nil {
				return jobs.Result{}, err
			}
			out := t.Out.Named(t.Inputs[0], cleanName(o.Name, "invoices-print.pdf", ".pdf"))
			if err := outpath.Write(out, data); err != nil {
				return jobs.Result{}, err
			}
			sheets := (n + o.PerPage - 1) / o.PerPage
			return jobs.Result{Outputs: []string{out}, Note: fmt.Sprintf("%d → %d p", n, sheets), Data: map[string]int{"invoices": n, "sheets": sheets}}, nil
		},
	}
}
