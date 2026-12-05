package pdftools

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

func dataURL(b []byte) string { return "data:image/png;base64," + base64.StdEncoding.EncodeToString(b) }

func TestOpenAndRender(t *testing.T) {
	dir := t.TempDir()
	in := writeFile(t, dir, "a.pdf", textPDF(samplePages(3, "x"), 300, 400, ""))
	s := New(Deps{})
	defer s.Close()
	d, err := s.OpenPDF(in, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Pages) != 3 || d.Pages[0].W != 300 || d.Pages[0].H != 400 || d.Name != "a.pdf" {
		t.Fatalf("%+v", d)
	}
	u, err := s.RenderPage(d.ID, 2, 450)
	if err != nil || !strings.HasPrefix(u, "data:image/jpeg;base64,") {
		t.Fatal(err)
	}
	raw, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(u, "data:image/jpeg;base64,"))
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width != 450 || cfg.Height != 600 {
		t.Fatalf("%v %v", cfg, err)
	}
	if _, err := s.RenderPage(d.ID, 4, 450); err == nil {
		t.Fatal("page 4")
	}
	s.ClosePDF(d.ID)
	if _, err := s.RenderPage(d.ID, 1, 450); err == nil {
		t.Fatal("closed doc")
	}
	// Encrypted.
	enc := encrypted(t, t.TempDir(), textPDF(samplePages(1, "x"), 300, 400, ""), "pw")
	if _, err := s.OpenPDF(enc, ""); err == nil || !strings.HasPrefix(err.Error(), "PASSWORD_REQUIRED") {
		t.Fatal(err)
	}
	if _, err := s.OpenPDF(enc, "no"); err == nil || !strings.HasPrefix(err.Error(), "PASSWORD_WRONG") {
		t.Fatal(err)
	}
	if _, err := s.OpenPDF(enc, "pw"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.OpenPDF(filepath.Join(dir, "missing.pdf"), ""); err == nil {
		t.Fatal("missing")
	}
	bad := writeFile(t, dir, "bad.pdf", []byte("hello"))
	if _, err := s.OpenPDF(bad, ""); err == nil {
		t.Fatal("not a pdf")
	}
	// Doc cap.
	for i := 0; i < maxOpenDocs+2; i++ {
		if _, err := s.OpenPDF(in, ""); err != nil {
			t.Fatal(err)
		}
	}
	if len(s.docs) != maxOpenDocs {
		t.Fatalf("docs %d", len(s.docs))
	}
}

// redPixelBox finds the bounding box of strongly red pixels of page 1 at 72 dpi (top-left origin).
func redBox(t *testing.T, data []byte) (x0, y0, x1, y1 int, found bool) {
	t.Helper()
	x0, y0 = 1<<30, 1<<30
	err := renderPages(context.Background(), data, "", []int{1}, 72, func(_ int, im *image.RGBA) error {
		for y := 0; y < im.Bounds().Dy(); y++ {
			for x := 0; x < im.Bounds().Dx(); x++ {
				c := im.RGBAAt(x, y)
				if c.R > 200 && c.G < 60 && c.B < 60 {
					found = true
					x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x), max(y1, y)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return
}

func TestSign(t *testing.T) {
	dir := t.TempDir()
	in := writeFile(t, dir, "a.pdf", textPDF(samplePages(2, "x"), 300, 400, ""))
	s := New(Deps{})
	d, err := s.OpenPDF(in, "")
	if err != nil {
		t.Fatal(err)
	}
	red := dataURL(solidPNG(t, 40, 20, color.NRGBA{255, 0, 0, 255}))
	out := filepath.Join(dir, "signed.pdf")
	// 0.2..0.6 across, from 0.5 down on page 1 (height follows the image aspect).
	_, err = s.SaveSigned(d.ID, out, []SignItem{{Box: Box{Page: 1, X: 0.2, Y: 0.5, W: 0.4, H: 0.15}, Image: red}})
	if err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(out)
	if pageCount(t, data) != 2 {
		t.Fatal("pages")
	}
	x0, y0, x1, y1, ok := redBox(t, data)
	if !ok || abs(x0-60) > 2 || abs(x1-180) > 2 || abs(y0-200) > 2 || abs(y1-260) > 2 {
		t.Fatalf("placed at %d,%d-%d,%d found=%v, want 60,200-180,260", x0, y0, x1, y1, ok)
	}
	// The original text is still there.
	if !strings.Contains(pdfText(t, data)[0], "x page 1") {
		t.Fatal("original content lost")
	}
	// Never overwrite the source.
	if _, err := s.SaveSigned(d.ID, in, []SignItem{{Box: Box{Page: 1, X: 0, Y: 0, W: 0.1, H: 0.1}, Image: red}}); err == nil {
		t.Fatal("overwrite allowed")
	}
	if _, err := s.SaveSigned(d.ID, out, nil); err == nil {
		t.Fatal("empty items allowed")
	}
	if _, err := s.SaveSigned(d.ID, out, []SignItem{{Box: Box{Page: 9, W: 1, H: 1}, Image: red}}); err == nil {
		t.Fatal("bad page")
	}
	if _, err := s.SaveSigned(d.ID, out, []SignItem{{Box: Box{Page: 1, W: 1, H: 1}, Image: "data:image/png;base64,AAAA"}}); err == nil {
		t.Fatal("bad image")
	}
	// Two items on one page, second page too.
	out2 := filepath.Join(dir, "signed2.pdf")
	if _, err := s.SaveSigned(d.ID, out2, []SignItem{
		{Box: Box{Page: 1, X: 0, Y: 0, W: 0.1, H: 0.1}, Image: red},
		{Box: Box{Page: 1, X: 0.5, Y: 0.8, W: 0.2, H: 0.1}, Image: red},
		{Box: Box{Page: 2, X: 0.5, Y: 0.8, W: 0.2, H: 0.1}, Image: red},
	}); err != nil {
		t.Fatal(err)
	}
}

func abs(a int) int {
	if a < 0 {
		return -a
	}
	return a
}

func TestSignRotatedPage(t *testing.T) {
	for _, rot := range []int{90, 180, 270} {
		dir := t.TempDir()
		plain := writeFile(t, dir, "p.pdf", textPDF(samplePages(1, "x"), 300, 400, ""))
		rotated := filepath.Join(dir, "r.pdf")
		if err := api.RotateFile(context.Background(), plain, rotated, rot, nil, model.NewStatelessConfiguration()); err != nil {
			t.Fatal(err)
		}
		s := New(Deps{})
		d, err := s.OpenPDF(rotated, "")
		if err != nil {
			t.Fatal(err)
		}
		pw, ph := d.Pages[0].W, d.Pages[0].H
		if rot != 180 && (pw != 400 || ph != 300) {
			t.Fatalf("rot %d: size %v %v", rot, pw, ph)
		}
		out := filepath.Join(dir, "o.pdf")
		red := dataURL(solidPNG(t, 40, 20, color.NRGBA{255, 0, 0, 255}))
		// A box in the top-left quarter of the displayed page.
		if _, err := s.SaveSigned(d.ID, out, []SignItem{{Box: Box{Page: 1, X: 0.1, Y: 0.1, W: 0.3, H: 0.2}, Image: red}}); err != nil {
			t.Fatal(err)
		}
		data, _ := os.ReadFile(out)
		x0, y0, x1, y1, ok := redBox(t, data)
		wantX0, wantY0, wantX1, wantY1 := int(0.1*pw), int(0.1*ph), int(0.4*pw), int(0.1*ph+0.3*pw/2)
		if !ok || abs(x0-wantX0) > 2 || abs(y0-wantY0) > 2 || abs(x1-wantX1) > 2 || abs(y1-wantY1) > 2 {
			t.Fatalf("rot %d: placed %d,%d-%d,%d want %d,%d-%d,%d (found=%v)", rot, x0, y0, x1, y1, wantX0, wantY0, wantX1, wantY1, ok)
		}
	}
}

func TestFindTextAndRedact(t *testing.T) {
	dir := t.TempDir()
	pdf := textPDF([][]string{{"Public intro page"}, {"Account SECRET-1234 here", "other line"}, {"Closing words"}}, 400, 300,
		"/Author (Alice Example) /Title (Confidential memo)")
	in := writeFile(t, dir, "doc.pdf", pdf)
	s := New(Deps{})
	d, err := s.OpenPDF(in, "")
	if err != nil {
		t.Fatal(err)
	}
	hits, err := s.FindText(d.ID, "secret-1234", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 || hits[0].Page != 2 || hits[0].W <= 0 || hits[0].H <= 0 {
		t.Fatalf("hits %+v", hits)
	}
	if h, _ := s.FindText(d.ID, "secret-1234", true); len(h) != 0 {
		t.Fatal("match case ignored")
	}
	if h, _ := s.FindText(d.ID, "page", false); len(h) != 1 { // "Public intro page" only
		t.Fatalf("page: %+v", h)
	}
	if _, err := s.FindText(d.ID, "", false); err == nil {
		t.Fatal("empty query")
	}
	// The box covers where the text is: top-left origin fractions. Text baseline y=300-80-0 on page 2, x from 50.
	b := hits[0]
	if b.X < 0.1 || b.X > 0.5 || b.Y < 0.15 || b.Y > 0.35 {
		t.Fatalf("box position %+v", b)
	}

	out := filepath.Join(dir, "redacted.pdf")
	if _, err := s.SaveRedacted(d.ID, out, hits, 150, true); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(out)
	if pageCount(t, data) != 3 {
		t.Fatalf("pages %d", pageCount(t, data))
	}
	txt := pdfText(t, data)
	if strings.Contains(txt[1], "SECRET") || strings.Contains(txt[1], "1234") || strings.Contains(txt[1], "Account") {
		t.Fatalf("page 2 text is still extractable: %q", txt[1])
	}
	if !strings.Contains(txt[0], "Public intro page") || !strings.Contains(txt[2], "Closing words") {
		t.Fatalf("other pages must keep their text: %q", txt)
	}
	if bytes.Contains(data, []byte("SECRET")) || bytes.Contains(data, []byte("Alice Example")) || bytes.Contains(data, []byte("Confidential memo")) {
		t.Fatal("secret or metadata still in the file bytes")
	}
	// The black box is really black in a render of page 2.
	var black bool
	renderPages(context.Background(), data, "", []int{2}, 72, func(_ int, im *image.RGBA) error {
		px := im.Bounds().Dx()
		py := im.Bounds().Dy()
		c := im.RGBAAt(int((b.X+b.W/2)*float64(px)), int((b.Y+b.H/2)*float64(py)))
		black = c.R < 10 && c.G < 10 && c.B < 10
		return nil
	})
	if !black {
		t.Fatal("box is not black")
	}
	// Page size preserved.
	infos, _ := readPageInfos(context.Background(), data, "")
	if infos[1].W != 400 || infos[1].H != 300 {
		t.Fatalf("page size %+v", infos[1])
	}
}

func TestRedactKeepsMetadataWhenAsked(t *testing.T) {
	dir := t.TempDir()
	in := writeFile(t, dir, "doc.pdf", textPDF(samplePages(2, "p"), 400, 300, "/Author (Alice Example)"))
	s := New(Deps{})
	d, _ := s.OpenPDF(in, "")
	out := filepath.Join(dir, "o.pdf")
	if _, err := s.SaveRedacted(d.ID, out, []Box{{Page: 1, X: 0, Y: 0, W: 0.5, H: 0.5}}, 0, false); err != nil {
		t.Fatal(err)
	}
	// No-op requests are refused.
	if _, err := s.SaveRedacted(d.ID, filepath.Join(dir, "o2.pdf"), nil, 150, false); err == nil {
		t.Fatal("nothing to redact must fail")
	}
	// Metadata only.
	o3 := filepath.Join(dir, "o3.pdf")
	if _, err := s.SaveRedacted(d.ID, o3, nil, 150, true); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(o3)
	if bytes.Contains(data, []byte("Alice")) {
		t.Fatal("metadata kept")
	}
	if !strings.Contains(pdfText(t, data)[0], "p page 1") {
		t.Fatal("text lost when only stripping metadata")
	}
	if _, err := s.SaveRedacted(d.ID, in, []Box{{Page: 1, W: 0.1, H: 0.1}}, 150, false); err == nil {
		t.Fatal("overwrite allowed")
	}
	if _, err := s.SaveRedacted(d.ID, out, []Box{{Page: 5, W: 0.1, H: 0.1}}, 150, false); err == nil {
		t.Fatal("bad page")
	}
}

func TestRedactAllPagesAndRotated(t *testing.T) {
	dir := t.TempDir()
	plain := writeFile(t, dir, "p.pdf", textPDF(samplePages(2, "top"), 400, 300, ""))
	rotated := filepath.Join(dir, "r.pdf")
	if err := api.RotateFile(context.Background(), plain, rotated, 90, nil, model.NewStatelessConfiguration()); err != nil {
		t.Fatal(err)
	}
	s := New(Deps{})
	d, err := s.OpenPDF(rotated, "")
	if err != nil {
		t.Fatal(err)
	}
	hits, err := s.FindText(d.ID, "top page", false)
	if err != nil || len(hits) != 2 {
		t.Fatalf("hits %v %v", hits, err)
	}
	out := filepath.Join(dir, "o.pdf")
	if _, err := s.SaveRedacted(d.ID, out, hits, 100, false); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(out)
	for i, tx := range pdfText(t, data) {
		if strings.Contains(tx, "top") {
			t.Fatalf("page %d text remains", i+1)
		}
	}
	// On the displayed (rotated) page the black box sits where the text was drawn.
	renderPages(context.Background(), data, "", []int{1}, 72, func(_ int, im *image.RGBA) error {
		b := hits[0]
		c := im.RGBAAt(int((b.X+b.W/2)*float64(im.Bounds().Dx())), int((b.Y+b.H/2)*float64(im.Bounds().Dy())))
		if c.R > 10 {
			t.Errorf("rotated box not black at centre: %v", c)
		}
		return nil
	})
}

func TestAppendCharBox(t *testing.T) {
	var boxes []Box
	boxes = appendCharBox(boxes, Box{Page: 1, X: 0.1, Y: 0.1, W: 0.02, H: 0.03})
	boxes = appendCharBox(boxes, Box{Page: 1, X: 0.12, Y: 0.1, W: 0.02, H: 0.03})
	boxes = appendCharBox(boxes, Box{Page: 1, X: 0.1, Y: 0.3, W: 0.02, H: 0.03}) // next line
	if len(boxes) != 2 || boxes[0].W < 0.039 || boxes[0].W > 0.041 {
		t.Fatalf("%+v", boxes)
	}
}
