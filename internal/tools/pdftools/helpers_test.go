package pdftools

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/daemonx666/omnikit/internal/jobs"
	"github.com/daemonx666/omnikit/internal/outpath"
	"github.com/daemonx666/omnikit/internal/pdfium"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

// textPDF builds a PDF with Helvetica text. pages[i] are the lines of page i+1.
// info is an optional raw Info dictionary body.
func textPDF(pages [][]string, w, h int, info string) []byte {
	var objs []string
	objs = append(objs, "<< /Type /Catalog /Pages 2 0 R >>")
	var kids []string
	n := 4 // 1 catalog, 2 pages, 3 font
	for range pages {
		kids = append(kids, fmt.Sprintf("%d 0 R", n))
		n += 2
	}
	objs = append(objs, fmt.Sprintf("<< /Type /Pages /Count %d /Kids [%s] >>", len(pages), strings.Join(kids, " ")))
	objs = append(objs, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	for i, lines := range pages {
		var c strings.Builder
		for j, l := range lines {
			fmt.Fprintf(&c, "BT /F1 24 Tf 50 %d Td (%s) Tj ET\n", h-80-j*40, l)
		}
		objs = append(objs, fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %d %d] /Contents %d 0 R /Resources << /Font << /F1 3 0 R >> >> >>", w, h, 5+i*2))
		objs = append(objs, fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", c.Len(), c.String()))
	}
	trailerInfo := ""
	if info != "" {
		objs = append(objs, "<< "+info+" >>")
		trailerInfo = fmt.Sprintf(" /Info %d 0 R", len(objs))
	}
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	var offs []int
	for i, o := range objs {
		offs = append(offs, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	x := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for _, o := range offs {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R%s >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, trailerInfo, x)
	return b.Bytes()
}

func writeFile(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func noisyJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	r := rand.New(rand.NewSource(1))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = uint8(r.Intn(256)), uint8(r.Intn(256)), uint8(r.Intn(256)), 255
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func solidPNG(t *testing.T, w, h int, c color.Color) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// run executes a tool on files with JSON options, outputs into dir.
func run(t *testing.T, tool jobs.Tool, dir string, files []string, opts any) (jobs.Result, error) {
	t.Helper()
	raw, _ := json.Marshal(opts)
	task := &jobs.Task{Input: files[0], Inputs: files, Options: raw, Out: outpath.Policy{Folder: dir}, Progress: func(float64) {}}
	return tool.Run(context.Background(), task)
}

func pageCount(t *testing.T, data []byte) int {
	t.Helper()
	n, err := api.PageCount(context.Background(), bytes.NewReader(data), model.NewStatelessConfiguration())
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func pageCountFile(t *testing.T, path string) int {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return pageCount(t, b)
}

// pdfText extracts the text of every page with PDFium.
func pdfText(t *testing.T, data []byte) []string {
	t.Helper()
	var out []string
	err := pdfium.With(context.Background(), func(p pdfium.Pdfium) error {
		doc, err := openDoc(p, data, "")
		if err != nil {
			return err
		}
		defer closeDoc(p, doc)
		n, _ := p.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: doc})
		for i := 0; i < n.PageCount; i++ {
			r, err := p.GetPageText(&requests.GetPageText{Page: pageRef(doc, i)})
			if err != nil {
				return err
			}
			out = append(out, r.Text)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func samplePages(n int, prefix string) [][]string {
	var p [][]string
	for i := 1; i <= n; i++ {
		p = append(p, []string{fmt.Sprintf("%s page %d", prefix, i)})
	}
	return p
}

func newTask(input string, opts []byte, out string) *jobs.Task {
	return &jobs.Task{Input: input, Inputs: []string{input}, Options: opts, Out: outpath.Policy{Folder: out}, Progress: func(float64) {}}
}
