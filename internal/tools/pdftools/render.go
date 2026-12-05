package pdftools

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"

	"github.com/daemonx666/omnikit/internal/pdfium"
	pdferr "github.com/klippa-app/go-pdfium/errors"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
)

// maxRenderPixels bounds one rendered page (about 150 megapixels, ~600 MB RGBA).
const maxRenderPixels = 150_000_000

// PageInfo is the displayed size of a page in points (page rotation applied).
type PageInfo struct {
	W float64 `json:"w"`
	H float64 `json:"h"`
}

func openDoc(p pdfium.Pdfium, data []byte, password string) (references.FPDF_DOCUMENT, error) {
	req := &requests.OpenDocument{File: &data}
	if password != "" {
		req.Password = &password
	}
	doc, err := p.OpenDocument(req)
	if err != nil {
		if errors.Is(err, pdferr.ErrPassword) {
			if password == "" {
				return "", ErrPasswordRequired
			}
			return "", ErrPasswordWrong
		}
		return "", fmt.Errorf("cannot open PDF: %w", err)
	}
	return doc.Document, nil
}

func closeDoc(p pdfium.Pdfium, d references.FPDF_DOCUMENT) {
	p.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: d})
}

func pageRef(d references.FPDF_DOCUMENT, i int) requests.Page {
	return requests.Page{ByIndex: &requests.PageByIndex{Document: d, Index: i}}
}

// readPageInfos opens data and returns every page's size. It also verifies the password.
func readPageInfos(ctx context.Context, data []byte, password string) ([]PageInfo, error) {
	var out []PageInfo
	err := pdfium.With(ctx, func(p pdfium.Pdfium) error {
		doc, err := openDoc(p, data, password)
		if err != nil {
			return err
		}
		defer closeDoc(p, doc)
		n, err := p.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: doc})
		if err != nil {
			return err
		}
		for i := 0; i < n.PageCount; i++ {
			if err := ctx.Err(); err != nil {
				return err
			}
			sz, err := p.GetPageSize(&requests.GetPageSize{Page: pageRef(doc, i)})
			if err != nil {
				return err
			}
			out = append(out, PageInfo{W: sz.Width, H: sz.Height})
		}
		return nil
	})
	return out, err
}

// copyRGBA copies a rendered image into memory that outlives the PDFium call.
func copyRGBA(src image.Image) *image.RGBA {
	b := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Src)
	return dst
}

// renderPages renders the 1-based pages at dpi and hands each to fn after PDFium
// has been released (a few pages per PDFium call, so the shared engine is never
// held for long). Pages are in the order given.
func renderPages(ctx context.Context, data []byte, password string, pages []int, dpi int, fn func(page int, img *image.RGBA) error) error {
	const chunk = 4
	for start := 0; start < len(pages); start += chunk {
		if err := ctx.Err(); err != nil {
			return err
		}
		end := min(start+chunk, len(pages))
		imgs := make([]*image.RGBA, 0, chunk)
		err := pdfium.With(ctx, func(p pdfium.Pdfium) error {
			doc, err := openDoc(p, data, password)
			if err != nil {
				return err
			}
			defer closeDoc(p, doc)
			cnt, err := p.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: doc})
			if err != nil {
				return err
			}
			for _, pg := range pages[start:end] {
				if pg < 1 || pg > cnt.PageCount {
					return fmt.Errorf("page %d does not exist", pg)
				}
				sz, err := p.GetPageSize(&requests.GetPageSize{Page: pageRef(doc, pg-1)})
				if err != nil {
					return err
				}
				if px := sz.Width * float64(dpi) / 72 * sz.Height * float64(dpi) / 72; px > maxRenderPixels {
					return fmt.Errorf("page %d is too large to render at %d DPI", pg, dpi)
				}
				r, err := p.RenderPageInDPI(&requests.RenderPageInDPI{Page: pageRef(doc, pg-1), DPI: dpi, RenderFlags: 0x01, RenderForm: true, Document: &doc})
				if err != nil {
					return fmt.Errorf("render page %d: %w", pg, err)
				}
				imgs = append(imgs, copyRGBA(r.Result.RenderedImage))
				r.Cleanup()
			}
			return nil
		})
		if err != nil {
			return err
		}
		for k, img := range imgs {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := fn(pages[start+k], img); err != nil {
				return err
			}
		}
	}
	return nil
}
