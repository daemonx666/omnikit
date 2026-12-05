package pdftools

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"math"
	"sort"

	"github.com/daemonx666/omnikit/internal/pdfium"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

// maxFindBoxes bounds the result of one text search.
const maxFindBoxes = 5000

// FindText searches every page for query and returns one box per matched line
// piece, in page fractions. Used by "search and redact all matches".
func (s *Service) FindText(id, query string, matchCase bool) ([]Box, error) {
	d, err := s.doc(id)
	if err != nil {
		return nil, err
	}
	if query == "" {
		return nil, errors.New("empty search text")
	}
	var out []Box
	ctx := context.Background()
	err = pdfium.With(ctx, func(p pdfium.Pdfium) error {
		doc, err := openDoc(p, d.data, d.password)
		if err != nil {
			return err
		}
		defer closeDoc(p, doc)
		flags := requests.FPDFText_FindStartFlag(0)
		if matchCase {
			flags = requests.FPDFText_FindStartFlag_MATCHCASE
		}
		for i, pi := range d.pages {
			pg, err := p.FPDF_LoadPage(&requests.FPDF_LoadPage{Document: doc, Index: i})
			if err != nil {
				return err
			}
			pref := requests.Page{ByReference: &pg.Page}
			tp, err := p.FPDFText_LoadPage(&requests.FPDFText_LoadPage{Page: pref})
			if err != nil {
				p.FPDF_ClosePage(&requests.FPDF_ClosePage{Page: pg.Page})
				return err
			}
			func() {
				defer p.FPDF_ClosePage(&requests.FPDF_ClosePage{Page: pg.Page})
				defer p.FPDFText_ClosePage(&requests.FPDFText_ClosePage{TextPage: tp.TextPage})
				fs, err := p.FPDFText_FindStart(&requests.FPDFText_FindStart{TextPage: tp.TextPage, Find: query, Flags: flags, StartIndex: 0})
				if err != nil {
					return
				}
				defer p.FPDFText_FindClose(&requests.FPDFText_FindClose{Search: fs.Search})
				sx, sy := int(math.Round(pi.W*100)), int(math.Round(pi.H*100))
				toFrac := func(px, py float64) (float64, float64) {
					r, err := p.FPDF_PageToDevice(&requests.FPDF_PageToDevice{Page: pref, StartX: 0, StartY: 0, SizeX: sx, SizeY: sy, Rotate: 0, PageX: px, PageY: py})
					if err != nil {
						return 0, 0
					}
					return float64(r.DeviceX) / float64(sx), float64(r.DeviceY) / float64(sy)
				}
				for len(out) < maxFindBoxes {
					n, err := p.FPDFText_FindNext(&requests.FPDFText_FindNext{Search: fs.Search})
					if err != nil || !n.GotMatch {
						return
					}
					ix, err1 := p.FPDFText_GetSchResultIndex(&requests.FPDFText_GetSchResultIndex{Search: fs.Search})
					cn, err2 := p.FPDFText_GetSchCount(&requests.FPDFText_GetSchCount{Search: fs.Search})
					if err1 != nil || err2 != nil {
						return
					}
					var boxes []Box
					for c := ix.Index; c < ix.Index+cn.Count; c++ {
						cb, err := p.FPDFText_GetCharBox(&requests.FPDFText_GetCharBox{TextPage: tp.TextPage, Index: c})
						if err != nil || cb.Right <= cb.Left || cb.Top <= cb.Bottom {
							continue
						}
						x0, y0 := toFrac(cb.Left, cb.Top)
						x1, y1 := toFrac(cb.Right, cb.Bottom)
						b := Box{Page: i + 1, X: math.Min(x0, x1), Y: math.Min(y0, y1), W: math.Abs(x1 - x0), H: math.Abs(y1 - y0)}
						boxes = appendCharBox(boxes, b)
					}
					out = append(out, boxes...)
				}
			}()
		}
		return nil
	})
	return out, err
}

// appendCharBox adds b to the last box when it continues the same line (horizontal
// text, or vertical text on a rotated page), else starts a new box.
func appendCharBox(boxes []Box, b Box) []Box {
	if n := len(boxes); n > 0 {
		l := &boxes[n-1]
		unit := math.Max(math.Max(l.H, b.H), math.Max(l.W, b.W))
		overlapY := math.Min(l.Y+l.H, b.Y+b.H) - math.Max(l.Y, b.Y)
		overlapX := math.Min(l.X+l.W, b.X+b.W) - math.Max(l.X, b.X)
		gapX := math.Max(b.X-(l.X+l.W), l.X-(b.X+b.W))
		gapY := math.Max(b.Y-(l.Y+l.H), l.Y-(b.Y+b.H))
		sameRow := overlapY > 0.5*math.Min(l.H, b.H) && gapX < 2*unit
		sameCol := overlapX > 0.5*math.Min(l.W, b.W) && gapY < 2*unit && math.Min(l.W, b.W) > 0
		if (sameRow && overlapX > -2*unit) || (sameCol && overlapY > -2*unit) {
			x0, x1 := math.Min(l.X, b.X), math.Max(l.X+l.W, b.X+b.W)
			y0, y1 := math.Min(l.Y, b.Y), math.Max(l.Y+l.H, b.Y+b.H)
			l.X, l.Y, l.W, l.H = x0, y0, x1-x0, y1-y0
			return boxes
		}
	}
	return append(boxes, b)
}

// paintBlack fills the box (page fractions) in img with opaque black, with a small pad.
func paintBlack(img *image.RGBA, b Box) {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	pad := 1.0
	x0 := int(math.Floor(b.X*float64(w) - pad))
	y0 := int(math.Floor(b.Y*float64(h) - pad))
	x1 := int(math.Ceil((b.X+b.W)*float64(w) + pad))
	y1 := int(math.Ceil((b.Y+b.H)*float64(h) + pad))
	x0, y0, x1, y1 = max(0, x0), max(0, y0), min(w, x1), min(h, y1)
	for y := y0; y < y1; y++ {
		row := img.Pix[y*img.Stride : y*img.Stride+w*4]
		for x := x0; x < x1; x++ {
			row[x*4], row[x*4+1], row[x*4+2], row[x*4+3] = 0, 0, 0, 255
		}
	}
}

// SaveRedacted writes a copy of the PDF in which every page with a box is replaced
// by a picture of itself (rendered at dpi) with the boxes painted black. The text
// and graphics under the boxes no longer exist anywhere in the file; the redacted
// pages lose their selectable text. Other pages are copied unchanged.
func (s *Service) SaveRedacted(id, outPath string, boxes []Box, dpi int, stripMetadata bool) (SaveResult, error) {
	d, err := s.doc(id)
	if err != nil {
		return SaveResult{}, err
	}
	if err := checkSavePath(d, outPath); err != nil {
		return SaveResult{}, err
	}
	data, err := RedactPDF(context.Background(), d.data, d.password, d.pages, boxes, dpi, stripMetadata)
	if err != nil {
		return SaveResult{}, err
	}
	if err := writeAtomic(outPath, data); err != nil {
		return SaveResult{}, err
	}
	return SaveResult{Path: outPath, Size: int64(len(data)), Pages: len(d.pages)}, nil
}

// RedactPDF does the work of SaveRedacted on bytes.
func RedactPDF(ctx context.Context, data []byte, password string, pages []PageInfo, boxes []Box, dpi int, strip bool) ([]byte, error) {
	if dpi == 0 {
		dpi = 200
	}
	if dpi < 72 || dpi > 600 {
		return nil, errors.New("DPI must be between 72 and 600")
	}
	byPage := map[int][]Box{}
	for _, b := range boxes {
		if b.Page < 1 || b.Page > len(pages) {
			return nil, fmt.Errorf("page %d does not exist", b.Page)
		}
		if b.W <= 0 || b.H <= 0 {
			continue
		}
		byPage[b.Page] = append(byPage[b.Page], b)
	}
	if len(byPage) == 0 && !strip {
		return nil, errors.New("nothing to redact")
	}
	var redacted []int
	for p := range byPage {
		redacted = append(redacted, p)
	}
	sort.Ints(redacted)

	// Image pages for the redacted pages, one small PDF each.
	imgPDF := map[int][]byte{}
	err := renderPages(ctx, data, password, redacted, dpi, func(page int, img *image.RGBA) error {
		for _, b := range byPage[page] {
			paintBlack(img, b)
		}
		pi := pages[page-1]
		im := flateImage(img)
		var buf bytes.Buffer
		if err := writePDF(&buf, []pdfPage{{W: pi.W, H: pi.H, Images: []pdfImage{im}, Place: []pdfPlace{{0, 0, 0, pi.W, pi.H}}}}); err != nil {
			return err
		}
		imgPDF[page] = buf.Bytes()
		return nil
	})
	if err != nil {
		return nil, err
	}

	// Untouched pages in runs, image pages between them.
	var src *model.Context
	var parts [][]byte
	for p := 1; p <= len(pages); {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if b, ok := imgPDF[p]; ok {
			parts = append(parts, b)
			p++
			continue
		}
		q := p
		for q+1 <= len(pages) && imgPDF[q+1] == nil {
			q++
		}
		if src == nil {
			if src, err = readContext(ctx, data, password, model.COLLECT); err != nil {
				return nil, err
			}
		}
		run := make([]int, 0, q-p+1)
		for k := p; k <= q; k++ {
			run = append(run, k)
		}
		dst, err := pdfcpu.ExtractPages(ctx, src, run, false)
		if err != nil {
			return nil, err
		}
		var buf bytes.Buffer
		if err := api.WriteContext(ctx, dst, &buf); err != nil {
			return nil, err
		}
		parts = append(parts, buf.Bytes())
		p = q + 1
	}
	merged := parts[0]
	if len(parts) > 1 {
		readers := make([]io.ReadSeeker, len(parts))
		for i, b := range parts {
			readers[i] = rs(b)
		}
		var buf bytes.Buffer
		if err := api.MergeRaw(ctx, readers, &buf, false, newConf("", model.MERGECREATE)); err != nil {
			return nil, err
		}
		merged = buf.Bytes()
	}
	if !strip {
		return merged, nil
	}
	return stripMetadata(ctx, merged)
}

// stripMetadata removes the Info dictionary contents and XMP metadata.
func stripMetadata(ctx context.Context, data []byte) ([]byte, error) {
	c, err := api.ReadContext(ctx, rs(data), newConf("", model.OPTIMIZE))
	if err != nil {
		return nil, err
	}
	x := c.XRefTable
	if x.Info != nil {
		if d, err := x.DereferenceDict(*x.Info); err == nil && d != nil {
			for k := range d {
				delete(d, k)
			}
		}
	}
	x.DirectInfoDict = nil
	x.Title, x.Subject, x.Author, x.Creator, x.Keywords = "", "", "", "", ""
	x.KeywordList = nil
	x.Properties = nil
	x.CatalogXMPMeta = nil
	if cat, err := x.Catalog(); err == nil {
		delete(cat, "Metadata")
	}
	for p := 1; p <= x.PageCount; p++ {
		if pd, _, _, err := x.PageDict(ctx, p, false); err == nil && pd != nil {
			delete(pd, "Metadata")
			delete(pd, "PieceInfo")
		}
	}
	var buf bytes.Buffer
	if err := api.WriteContext(ctx, c, &buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
