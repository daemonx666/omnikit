package pdftools

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"

	"github.com/daemonx666/omnikit/internal/jobs"
	"github.com/daemonx666/omnikit/internal/outpath"
	"github.com/gen2brain/webp"
)

type toImagesOptions struct {
	Format   string `json:"format"` // png | jpeg | webp
	DPI      int    `json:"dpi"`    // 72..600
	Quality  int    `json:"quality"`
	Pages    string `json:"pages"` // "" = all, otherwise "1-3,5,8-"
	Password string `json:"password"`
}

func encodePageImage(img *image.RGBA, format string, quality int) ([]byte, string, error) {
	if quality < 1 || quality > 100 {
		quality = 85
	}
	var buf bytes.Buffer
	switch format {
	case "", "png":
		if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, img); err != nil {
			return nil, "", err
		}
		return buf.Bytes(), ".png", nil
	case "jpeg", "jpg":
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}); err != nil {
			return nil, "", err
		}
		return buf.Bytes(), ".jpg", nil
	case "webp":
		if err := webp.Encode(&buf, img, webp.Options{Quality: quality}); err != nil {
			return nil, "", err
		}
		return buf.Bytes(), ".webp", nil
	}
	return nil, "", fmt.Errorf("unknown format %q", format)
}

func toImagesTool() jobs.Tool {
	return jobs.Tool{
		ID:    "pdf.to-images",
		Mode:  jobs.Each,
		Heavy: true,
		Run: func(ctx context.Context, t *jobs.Task) (jobs.Result, error) {
			var o toImagesOptions
			if err := t.Decode(&o); err != nil {
				return jobs.Result{}, err
			}
			if o.DPI == 0 {
				o.DPI = 150
			}
			if o.DPI < 72 || o.DPI > 600 {
				return jobs.Result{}, fmt.Errorf("DPI must be between 72 and 600")
			}
			data, err := readPDFFile(t.Input)
			if err != nil {
				return jobs.Result{}, err
			}
			infos, err := readPageInfos(ctx, data, o.Password)
			if err != nil {
				return jobs.Result{}, err
			}
			total := len(infos)
			pages := make([]int, 0, total)
			if o.Pages == "" {
				for p := 1; p <= total; p++ {
					pages = append(pages, p)
				}
			} else {
				rs, err := ParseRanges(o.Pages, total)
				if err != nil {
					return jobs.Result{}, err
				}
				pages = ExpandPages(rs)
			}
			stem := stemOf(t.Input)
			folder := t.Out.Named(t.Input, stem+"-pages")
			outpath.Release(folder)
			if err := os.MkdirAll(folder, 0o755); err != nil {
				return jobs.Result{}, err
			}
			width := max(3, digits(total))
			var written []string
			var size int64
			fail := func(err error) (jobs.Result, error) {
				for _, f := range written {
					os.Remove(f)
				}
				os.Remove(folder)
				return jobs.Result{}, err
			}
			done := 0
			err = renderPages(ctx, data, o.Password, pages, o.DPI, func(page int, img *image.RGBA) error {
				b, ext, err := encodePageImage(img, o.Format, o.Quality)
				if err != nil {
					return err
				}
				path := outpath.Free(filepath.Join(folder, fmt.Sprintf("%s-%0*d%s", stem, width, page, ext)))
				if err := outpath.Write(path, b); err != nil {
					return err
				}
				written = append(written, path)
				size += int64(len(b))
				done++
				t.Progress(float64(done) / float64(len(pages)))
				return nil
			})
			if err != nil {
				return fail(err)
			}
			return jobs.Result{Outputs: []string{folder}, OutSize: size, Note: fmt.Sprintf("%d", len(written)), Data: map[string]int{"images": len(written)}}, nil
		},
	}
}
