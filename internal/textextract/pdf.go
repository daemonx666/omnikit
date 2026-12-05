package textextract

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/daemonx666/omnikit/internal/pdfium"
	pdferr "github.com/klippa-app/go-pdfium/errors"
	"github.com/klippa-app/go-pdfium/requests"
)

// ErrPassword is returned for password-protected PDFs.
var ErrPassword = errors.New("PDF_PASSWORD_REQUIRED")

func init() { extractors[".pdf"] = readPDF }

func readPDF(ctx context.Context, path string) (Doc, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Doc{}, err
	}
	var d Doc
	err = pdfium.With(ctx, func(p pdfium.Pdfium) error {
		doc, err := p.OpenDocument(&requests.OpenDocument{File: &data})
		if err != nil {
			if errors.Is(err, pdferr.ErrPassword) {
				return ErrPassword
			}
			return fmt.Errorf("cannot open PDF: %w", err)
		}
		defer p.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: doc.Document})
		if m, err := p.FPDF_GetMetaText(&requests.FPDF_GetMetaText{Document: doc.Document, Tag: "Title"}); err == nil {
			d.Title = strings.TrimSpace(m.Value)
		}
		n, err := p.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: doc.Document})
		if err != nil {
			return err
		}
		total := 0
		for i := 0; i < n.PageCount; i++ {
			if err := ctx.Err(); err != nil {
				return err
			}
			r, err := p.GetPageText(&requests.GetPageText{Page: requests.Page{ByIndex: &requests.PageByIndex{Document: doc.Document, Index: i}}})
			if err != nil {
				return err
			}
			txt := tidy(r.Text)
			d.Pages = append(d.Pages, txt)
			total += len(txt)
			if total > MaxChars*4 {
				break
			}
		}
		return nil
	})
	if err != nil {
		return Doc{}, err
	}
	d.Text = strings.Join(d.Pages, "\n\n")
	if strings.TrimSpace(d.Text) == "" {
		d.Pages = nil
	}
	return d, nil
}
