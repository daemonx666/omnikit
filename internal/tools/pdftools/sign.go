package pdftools

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// SignItem is an image (signature, typed name, date stamp) placed on a page.
// The rectangle is in fractions of the displayed page, origin top-left.
type SignItem struct {
	Box
	Image string `json:"image"` // PNG data URL, transparent background
}

// stampPlacement converts a displayed-page rectangle to the offset (points) from
// the bottom-left corner of the displayed page. pdfcpu places stamps relative to
// the page as shown, so a rotated page needs no special handling. The stamp keeps
// the image's aspect ratio: its width is the box width and the box top stays put.
func stampPlacement(b Box, pi PageInfo, imgW, imgH int) (dx, dy, w, h float64) {
	w = b.W * pi.W
	h = w * float64(imgH) / float64(imgW)
	return b.X * pi.W, pi.H - b.Y*pi.H - h, w, h
}

// SaveSigned stamps the items on the opened PDF and writes the result to outPath.
// This is a visible signature only, not a cryptographic digital signature.
func (s *Service) SaveSigned(id, outPath string, items []SignItem) (SaveResult, error) {
	d, err := s.doc(id)
	if err != nil {
		return SaveResult{}, err
	}
	if len(items) == 0 {
		return SaveResult{}, errors.New("nothing to place on the PDF")
	}
	if err := checkSavePath(d, outPath); err != nil {
		return SaveResult{}, err
	}
	ctx := context.Background()
	conf := newConf(d.password, model.ADDWATERMARKS)
	m := map[int][]*model.Watermark{}
	for _, it := range items {
		if it.Page < 1 || it.Page > len(d.pages) {
			return SaveResult{}, fmt.Errorf("page %d does not exist", it.Page)
		}
		if it.W <= 0 || it.H <= 0 {
			continue
		}
		raw, err := decodeDataURL(it.Image)
		if err != nil {
			return SaveResult{}, err
		}
		pi := d.pages[it.Page-1]
		cfgW, cfgH, err := imageSize(raw)
		if err != nil {
			return SaveResult{}, err
		}
		dx, dy, w, _ := stampPlacement(it.Box, pi, cfgW, cfgH)
		// The natural size of an image stamp is its pixel size in points; scale to the wanted width.
		desc := fmt.Sprintf("pos:bl, off:%s %s, scale:%s abs, rot:0, opacity:1", fnum(dx), fnum(dy), fnum6(w/float64(cfgW)))
		wm, err := api.ImageWatermarkForReader(ctx, bytes.NewReader(raw), desc, true, false, types.POINTS)
		if err != nil {
			return SaveResult{}, mapPDFErr(err, d.password)
		}
		m[it.Page] = append(m[it.Page], wm)
	}
	if len(m) == 0 {
		return SaveResult{}, errors.New("nothing to place on the PDF")
	}
	var buf bytes.Buffer
	if err := api.AddWatermarksSliceMap(ctx, bytes.NewReader(d.data), &buf, m, conf); err != nil {
		return SaveResult{}, mapPDFErr(err, d.password)
	}
	if err := writeAtomic(outPath, buf.Bytes()); err != nil {
		return SaveResult{}, err
	}
	return SaveResult{Path: outPath, Size: int64(buf.Len()), Pages: len(d.pages)}, nil
}

// checkSavePath refuses to write over the source file.
func checkSavePath(d *heldDoc, outPath string) error {
	if outPath == "" {
		return errors.New("no save path")
	}
	if a, err := filepath.Abs(outPath); err == nil {
		if b, err := filepath.Abs(d.path); err == nil && a == b {
			return errors.New("choose a different file name: the original is never overwritten")
		}
	}
	if fo, err := os.Stat(outPath); err == nil {
		if fi, err := os.Stat(d.path); err == nil && os.SameFile(fo, fi) {
			return errors.New("choose a different file name: the original is never overwritten")
		}
	}
	return nil
}

func fnum6(f float64) string { return fmt.Sprintf("%.6f", f) }
