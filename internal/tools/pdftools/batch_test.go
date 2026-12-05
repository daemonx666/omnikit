package pdftools

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

func TestMerge(t *testing.T) {
	dir := t.TempDir()
	a := writeFile(t, dir, "a.pdf", textPDF(samplePages(2, "alpha"), 300, 400, ""))
	b := writeFile(t, dir, "b.pdf", textPDF(samplePages(3, "beta"), 300, 400, ""))
	out := t.TempDir()
	res, err := run(t, mergeTool(), out, []string{a, b}, mergeOptions{Bookmarks: true, Name: "../all"})
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(res.Outputs[0]) != out || filepath.Base(res.Outputs[0]) != "all.pdf" {
		t.Fatalf("output %v", res.Outputs)
	}
	data, _ := os.ReadFile(res.Outputs[0])
	if pageCount(t, data) != 5 {
		t.Fatal("pages")
	}
	txt := pdfText(t, data)
	if !strings.Contains(txt[0], "alpha page 1") || !strings.Contains(txt[4], "beta page 3") {
		t.Fatalf("order: %q", txt)
	}
	bms, err := api.Bookmarks(context.Background(), bytes.NewReader(data), model.NewStatelessConfiguration())
	if err != nil || len(bms) != 2 {
		t.Fatalf("bookmarks %v %v", bms, err)
	}
	// Without bookmarks.
	res, err = run(t, mergeTool(), out, []string{a, b}, mergeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(res.Outputs[0])
	if bms, _ := api.Bookmarks(context.Background(), bytes.NewReader(data), model.NewStatelessConfiguration()); len(bms) != 0 {
		t.Fatalf("unexpected bookmarks %v", bms)
	}
	if filepath.Base(res.Outputs[0]) != "merged.pdf" {
		t.Fatal(res.Outputs)
	}
	if _, err := run(t, mergeTool(), out, []string{a}, mergeOptions{}); err == nil {
		t.Fatal("one file must fail")
	}
}

func encrypted(t *testing.T, dir string, data []byte, pw string) string {
	t.Helper()
	plain := writeFile(t, dir, "plain.pdf", data)
	enc := filepath.Join(dir, "locked.pdf")
	conf := model.NewStatelessConfiguration()
	conf.UserPW, conf.OwnerPW = pw, pw+"-owner"
	conf.Permissions = model.PermissionsAll
	if err := api.EncryptFile(context.Background(), plain, enc, conf); err != nil {
		t.Fatal(err)
	}
	return enc
}

func TestPasswords(t *testing.T) {
	dir := t.TempDir()
	enc := encrypted(t, dir, textPDF(samplePages(3, "secret"), 300, 400, ""), "pw1")
	other := writeFile(t, dir, "o.pdf", textPDF(samplePages(1, "o"), 300, 400, ""))
	_, err := run(t, splitTool(), t.TempDir(), []string{enc}, splitOptions{Mode: "each"})
	if err == nil || !strings.HasPrefix(err.Error(), "PASSWORD_REQUIRED") {
		t.Fatalf("required: %v", err)
	}
	_, err = run(t, splitTool(), t.TempDir(), []string{enc}, splitOptions{Mode: "each", Password: "nope"})
	if err == nil || !strings.HasPrefix(err.Error(), "PASSWORD_WRONG") {
		t.Fatalf("wrong: %v", err)
	}
	out := t.TempDir()
	res, err := run(t, splitTool(), out, []string{enc}, splitOptions{Mode: "each", Password: "pw1"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Note != "3" {
		t.Fatal(res.Note)
	}
	_, err = run(t, toImagesTool(), t.TempDir(), []string{enc}, toImagesOptions{DPI: 72})
	if err == nil || !strings.HasPrefix(err.Error(), "PASSWORD_REQUIRED") {
		t.Fatalf("to-images required: %v", err)
	}
	if _, err = run(t, toImagesTool(), t.TempDir(), []string{enc}, toImagesOptions{DPI: 72, Password: "pw1"}); err != nil {
		t.Fatal(err)
	}
	_, err = run(t, mergeTool(), t.TempDir(), []string{enc, other}, mergeOptions{})
	if err == nil || !strings.HasPrefix(err.Error(), "PASSWORD_REQUIRED") {
		t.Fatalf("merge required: %v", err)
	}
	if _, err = run(t, compressTool(), t.TempDir(), []string{enc}, compressOptions{Password: "bad"}); err == nil || !strings.HasPrefix(err.Error(), "PASSWORD_WRONG") {
		t.Fatalf("compress wrong: %v", err)
	}
	if _, err = run(t, mergeTool(), t.TempDir(), []string{enc, other}, mergeOptions{Password: "pw1"}); err == nil {
		// other.pdf is not encrypted; pdfcpu accepts a password for it.
		t.Log("merge of encrypted + plain with password works")
	}
}

func names(t *testing.T, dir string) []string {
	t.Helper()
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range es {
		out = append(out, e.Name())
	}
	sort.Strings(out)
	return out
}

func TestSplit(t *testing.T) {
	dir := t.TempDir()
	in := writeFile(t, dir, "doc.pdf", textPDF(samplePages(10, "d"), 300, 400, ""))
	cases := []struct {
		name  string
		opts  splitOptions
		files []string
		pages []int
	}{
		{"each", splitOptions{Mode: "each"}, []string{"doc-p01.pdf", "doc-p02.pdf", "doc-p03.pdf", "doc-p04.pdf", "doc-p05.pdf", "doc-p06.pdf", "doc-p07.pdf", "doc-p08.pdf", "doc-p09.pdf", "doc-p10.pdf"}, nil},
		{"every", splitOptions{Mode: "every", Every: 4}, []string{"doc-p01-04.pdf", "doc-p05-08.pdf", "doc-p09-10.pdf"}, []int{4, 4, 2}},
		{"ranges", splitOptions{Mode: "ranges", Ranges: "1-3,5,8-"}, []string{"doc-p01-03.pdf", "doc-p05.pdf", "doc-p08-10.pdf"}, []int{3, 1, 3}},
	}
	for _, c := range cases {
		out := t.TempDir()
		res, err := run(t, splitTool(), out, []string{in}, c.opts)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		folder := res.Outputs[0]
		if filepath.Base(folder) != "doc-split" {
			t.Fatalf("%s: folder %s", c.name, folder)
		}
		got := names(t, folder)
		if strings.Join(got, ",") != strings.Join(c.files, ",") {
			t.Fatalf("%s: files %v want %v", c.name, got, c.files)
		}
		for i, p := range c.pages {
			if n := pageCountFile(t, filepath.Join(folder, c.files[i])); n != p {
				t.Fatalf("%s: %s has %d pages, want %d", c.name, c.files[i], n, p)
			}
		}
	}
	// Content check for ranges.
	out := t.TempDir()
	res, _ := run(t, splitTool(), out, []string{in}, splitOptions{Mode: "ranges", Ranges: "5"})
	if len(res.Outputs) != 1 || filepath.Base(res.Outputs[0]) != "doc-p05.pdf" || filepath.Dir(res.Outputs[0]) != out {
		t.Fatalf("single output %v", res.Outputs)
	}
	b, _ := os.ReadFile(res.Outputs[0])
	if !strings.Contains(pdfText(t, b)[0], "d page 5") {
		t.Fatal("wrong page")
	}
	// Extract: one file, in the order typed.
	res, err := run(t, splitTool(), t.TempDir(), []string{in}, splitOptions{Mode: "extract", Ranges: "9,2-3"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Outputs) != 1 {
		t.Fatal(res.Outputs)
	}
	b, _ = os.ReadFile(res.Outputs[0])
	txt := pdfText(t, b)
	if len(txt) != 3 || !strings.Contains(txt[0], "d page 9") || !strings.Contains(txt[2], "d page 3") {
		t.Fatalf("extract %q (%s)", txt, res.Outputs[0])
	}
	// Errors.
	for _, o := range []splitOptions{{Mode: "ranges", Ranges: "12"}, {Mode: "every", Every: 0}, {Mode: "ranges", Ranges: "x"}, {Mode: "nope"}} {
		if _, err := run(t, splitTool(), t.TempDir(), []string{in}, o); err == nil {
			t.Fatalf("expected error for %+v", o)
		}
	}
}

func TestSplitNeverOverwrites(t *testing.T) {
	dir := t.TempDir()
	in := writeFile(t, dir, "doc.pdf", textPDF(samplePages(2, "d"), 300, 400, ""))
	r1, err := run(t, splitTool(), dir, []string{in}, splitOptions{Mode: "each"})
	if err != nil {
		t.Fatal(err)
	}
	r2, err := run(t, splitTool(), dir, []string{in}, splitOptions{Mode: "each"})
	if err != nil {
		t.Fatal(err)
	}
	if r1.Outputs[0] == r2.Outputs[0] {
		t.Fatal("folder reused")
	}
}

func pdfWithImage(t *testing.T, jpg []byte, px, py int, wpt, hpt float64) []byte {
	t.Helper()
	im, err := loadImage(writeFile(t, t.TempDir(), "i.jpg", jpg))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := writePDF(&buf, []pdfPage{{W: 600, H: 800, Images: []pdfImage{im}, Place: []pdfPlace{{0, 50, 50, wpt, hpt}}}}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestCompress(t *testing.T) {
	dir := t.TempDir()
	// 1600x1600 noisy JPEG shown at 200x200 pt: 576 DPI.
	pdf := pdfWithImage(t, noisyJPEG(t, 1600, 1600), 0, 0, 200, 200)
	in := writeFile(t, dir, "scan.pdf", pdf)
	out := t.TempDir()
	res, err := run(t, compressTool(), out, []string{in}, compressOptions{Level: "images", Quality: 60, MaxDPI: 150})
	if err != nil {
		t.Fatal(err)
	}
	st := res.Data.(CompressStats)
	if st.Images != 1 || st.Recoded != 1 || st.Resized != 1 || st.KeptInput {
		t.Fatalf("stats %+v", st)
	}
	fi, _ := os.Stat(res.Outputs[0])
	if fi.Size() >= int64(len(pdf))/4 {
		t.Fatalf("not much smaller: %d -> %d", len(pdf), fi.Size())
	}
	data, _ := os.ReadFile(res.Outputs[0])
	// Still a valid PDF that renders: check size of the image object at 150 dpi (200pt -> 417 px).
	if err := api.Validate(context.Background(), rs(data), model.NewStatelessConfiguration(), nil); err != nil {
		t.Fatal(err)
	}
	var w int
	err = renderPages(context.Background(), data, "", []int{1}, 72, func(_ int, img *image.RGBA) error {
		w = img.Bounds().Dx()
		// The picture is still drawn: pixel inside the image area is not white.
		c := img.RGBAAt(150, 800-150)
		if c.R > 250 && c.G > 250 && c.B > 250 {
			t.Error("image area is blank")
		}
		return nil
	})
	if err != nil || w != 600 {
		t.Fatal(err, w)
	}
	// No DPI limit: only recompress, size unchanged.
	res, err = run(t, compressTool(), t.TempDir(), []string{in}, compressOptions{Level: "images", Quality: 50})
	if err != nil {
		t.Fatal(err)
	}
	if st := res.Data.(CompressStats); st.Resized != 0 || st.Recoded != 1 {
		t.Fatalf("stats %+v", st)
	}
	// Lossless never leaves the image alone being touched.
	res, err = run(t, compressTool(), t.TempDir(), []string{in}, compressOptions{Level: "lossless"})
	if err != nil {
		t.Fatal(err)
	}
	if st := res.Data.(CompressStats); st.Images != 0 {
		t.Fatalf("lossless touched images %+v", st)
	}
}

func TestCompressNeverGrows(t *testing.T) {
	dir := t.TempDir()
	pdf := textPDF(samplePages(1, "tiny"), 100, 100, "")
	in := writeFile(t, dir, "tiny.pdf", pdf)
	for _, level := range []string{"lossless", "images"} {
		res, err := run(t, compressTool(), t.TempDir(), []string{in}, compressOptions{Level: level, Quality: 50, MaxDPI: 100})
		if err != nil {
			t.Fatal(err)
		}
		fi, _ := os.Stat(res.Outputs[0])
		if fi.Size() > int64(len(pdf)) {
			t.Fatalf("%s: output %d bigger than input %d", level, fi.Size(), len(pdf))
		}
		if fi.Size() == int64(len(pdf)) {
			if st := res.Data.(CompressStats); !st.KeptInput || res.Note != "=" {
				t.Fatalf("%s: kept input but stats %+v note %q", level, st, res.Note)
			}
			b, _ := os.ReadFile(res.Outputs[0])
			if !bytes.Equal(b, pdf) {
				t.Fatal("kept copy differs")
			}
		}
	}
}

func TestScanDo(t *testing.T) {
	s := []byte("q 0.5 0 0 0.5 10 10 cm q 200 0 0 100 0 0 cm /Im0 Do Q (a Do q) Tj /Im1 Do BI /W 1 /H 1 ID \x00 EI Q q 30 0 0 30 0 0 cm /Im#32 Do Q % /Im9 Do\n")
	got := scanDo(s)
	if g := got["Im0"]; g[0] != 100 || g[1] != 50 {
		t.Fatalf("Im0 %v", g)
	}
	if g := got["Im1"]; g[0] != 0.5 {
		t.Fatalf("Im1 %v", g)
	}
	if g := got["Im2"]; g[0] != 30 {
		t.Fatalf("Im2 %v", g)
	}
	if _, ok := got["Im9"]; ok {
		t.Fatal("comment parsed")
	}
}

func TestToImages(t *testing.T) {
	dir := t.TempDir()
	in := writeFile(t, dir, "report.pdf", textPDF(samplePages(4, "r"), 300, 200, ""))
	out := t.TempDir()
	res, err := run(t, toImagesTool(), out, []string{in}, toImagesOptions{Format: "png", DPI: 144, Pages: "2-3"})
	if err != nil {
		t.Fatal(err)
	}
	folder := res.Outputs[0]
	if filepath.Base(folder) != "report-pages" {
		t.Fatal(folder)
	}
	if got := names(t, folder); strings.Join(got, ",") != "report-002.png,report-003.png" {
		t.Fatal(got)
	}
	f, _ := os.Open(filepath.Join(folder, "report-002.png"))
	cfg, _, err := image.DecodeConfig(f)
	f.Close()
	if err != nil || cfg.Width != 600 || cfg.Height != 400 {
		t.Fatalf("size %v %v", cfg, err)
	}
	for _, format := range []string{"jpeg", "webp"} {
		res, err := run(t, toImagesTool(), t.TempDir(), []string{in}, toImagesOptions{Format: format, DPI: 72, Quality: 70})
		if err != nil {
			t.Fatalf("%s: %v", format, err)
		}
		if len(names(t, res.Outputs[0])) != 4 {
			t.Fatalf("%s: files %v", format, names(t, res.Outputs[0]))
		}
		if res.OutSize <= 0 {
			t.Fatal("out size")
		}
	}
	for _, o := range []toImagesOptions{{DPI: 50}, {DPI: 700}, {DPI: 72, Pages: "9"}, {DPI: 72, Format: "gif"}} {
		if _, err := run(t, toImagesTool(), t.TempDir(), []string{in}, o); err == nil {
			t.Fatalf("expected error for %+v", o)
		}
	}
	// A failed run leaves nothing behind.
	bad := t.TempDir()
	run(t, toImagesTool(), bad, []string{in}, toImagesOptions{DPI: 72, Format: "gif"})
	if n := len(names(t, bad)); n != 0 {
		t.Fatalf("left behind %v", names(t, bad))
	}
}

func TestToImagesCancel(t *testing.T) {
	dir := t.TempDir()
	in := writeFile(t, dir, "r.pdf", textPDF(samplePages(3, "r"), 300, 200, ""))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	out := t.TempDir()
	task := toImagesTool()
	raw := []byte(`{"dpi":72}`)
	_, err := task.Run(ctx, newTask(in, raw, out))
	if err == nil {
		t.Fatal("expected cancel error")
	}
	if n := len(names(t, out)); n != 0 {
		t.Fatalf("left behind %v", names(t, out))
	}
}

func TestFromImages(t *testing.T) {
	dir := t.TempDir()
	jpg := noisyJPEG(t, 400, 200) // landscape
	j := writeFile(t, dir, "a.jpg", jpg)
	p := writeFile(t, dir, "b.png", solidPNG(t, 100, 300, color.NRGBA{255, 0, 0, 128})) // portrait, translucent
	out := t.TempDir()
	res, err := run(t, fromImagesTool(), out, []string{j, p}, fromImagesOptions{PageSize: "a4", Orientation: "auto", Margin: 10, Name: "scan"})
	if err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(res.Outputs[0])
	if filepath.Base(res.Outputs[0]) != "scan.pdf" || pageCount(t, data) != 2 {
		t.Fatal(res.Outputs)
	}
	// JPEG passthrough: the file's bytes are inside the PDF.
	if !bytes.Contains(data, jpg) {
		t.Fatal("JPEG was re-encoded")
	}
	infos, err := readPageInfos(context.Background(), data, "")
	if err != nil {
		t.Fatal(err)
	}
	if infos[0].W < infos[0].H || infos[1].W > infos[1].H {
		t.Fatalf("orientation (auto): %+v", infos) // first is landscape image -> landscape page? checked below
	}
}

func TestFromImagesLayout(t *testing.T) {
	dir := t.TempDir()
	j := writeFile(t, dir, "a.jpg", noisyJPEG(t, 400, 200))
	p := writeFile(t, dir, "b.png", solidPNG(t, 100, 300, color.NRGBA{255, 0, 0, 128}))
	get := func(o fromImagesOptions) []PageInfo {
		res, err := run(t, fromImagesTool(), t.TempDir(), []string{j, p}, o)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := os.ReadFile(res.Outputs[0])
		infos, err := readPageInfos(context.Background(), data, "")
		if err != nil {
			t.Fatal(err)
		}
		return infos
	}
	near := func(a, b float64) bool { return a > b-0.6 && a < b+0.6 }
	a4 := get(fromImagesOptions{PageSize: "a4", Orientation: "auto"})
	if !near(a4[0].W, 841.9) || !near(a4[0].H, 595.3) || !near(a4[1].W, 595.3) {
		t.Fatalf("a4 auto %+v", a4)
	}
	p4 := get(fromImagesOptions{PageSize: "letter", Orientation: "portrait"})
	if !near(p4[0].W, 612) || !near(p4[0].H, 792) || !near(p4[1].W, 612) {
		t.Fatalf("letter portrait %+v", p4)
	}
	fit := get(fromImagesOptions{PageSize: "fit", DPI: 72, Margin: 0})
	if !near(fit[0].W, 400) || !near(fit[0].H, 200) || !near(fit[1].W, 100) || !near(fit[1].H, 300) {
		t.Fatalf("fit %+v", fit)
	}
	fitm := get(fromImagesOptions{PageSize: "fit", DPI: 72, Margin: 10})
	if !near(fitm[0].W, 400+2*28.35) {
		t.Fatalf("fit margin %+v", fitm)
	}
}

func TestFromImagesBad(t *testing.T) {
	dir := t.TempDir()
	bad := writeFile(t, dir, "x.png", []byte("not an image"))
	if _, err := run(t, fromImagesTool(), t.TempDir(), []string{bad}, fromImagesOptions{}); err == nil || !strings.Contains(err.Error(), "x.png") {
		t.Fatalf("err %v", err)
	}
}

func TestInvoiceLayout(t *testing.T) {
	dir := t.TempDir()
	var files []string
	for i := 1; i <= 5; i++ {
		files = append(files, writeFile(t, dir, "inv"+string(rune('0'+i))+".pdf", textPDF([][]string{{"INVOICE " + string(rune('0'+i))}, {"second page"}}, 595, 420, "")))
	}
	img := writeFile(t, dir, "scan.png", solidPNG(t, 300, 200, color.NRGBA{0, 0, 255, 255}))
	res, err := run(t, invoiceTool(), t.TempDir(), append(files, img), invoiceOptions{PerPage: 2, Orientation: "portrait", CutLines: true, Rotate: true, Margin: 5})
	if err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(res.Outputs[0])
	if pageCount(t, data) != 3 { // 6 invoices, 2 per sheet
		t.Fatalf("sheets = %d", pageCount(t, data))
	}
	infos, _ := readPageInfos(context.Background(), data, "")
	if infos[0].W > 596 || infos[0].H < 841 {
		t.Fatalf("not A4 portrait: %+v", infos[0])
	}
	txt := pdfText(t, data) // vector text survives (not rasterized)
	if !strings.Contains(txt[0], "INVOICE 1") || !strings.Contains(txt[0], "INVOICE 2") || !strings.Contains(txt[1], "INVOICE 3") || !strings.Contains(txt[1], "INVOICE 4") || !strings.Contains(txt[2], "INVOICE 5") {
		t.Fatalf("order/text: %q", txt)
	}
	if strings.Contains(strings.Join(txt, ""), "second page") {
		t.Fatal("only the first page of each PDF should be used")
	}
	if res.Note != "6 → 3 p" {
		t.Fatal(res.Note)
	}
	// Cut line is drawn at the sheet centre (y = H/2), dashed grey.
	var found bool
	renderPages(context.Background(), data, "", []int{1}, 72, func(_ int, im *image.RGBA) error {
		mid := im.Bounds().Dy() / 2
		for dy := -1; dy <= 1; dy++ {
			for x := 0; x < im.Bounds().Dx(); x++ {
				c := im.RGBAAt(x, mid+dy)
				if c.R < 215 && c.R == c.G && c.G == c.B {
					found = true
				}
			}
		}
		return nil
	})
	if !found {
		t.Error("cut line not found")
	}
	// All pages + four per sheet landscape.
	res, err = run(t, invoiceTool(), t.TempDir(), files[:3], invoiceOptions{PerPage: 4, Orientation: "landscape", AllPages: true})
	if err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(res.Outputs[0])
	infos, _ = readPageInfos(context.Background(), data, "")
	if pageCount(t, data) != 2 || infos[0].W < infos[0].H { // 6 pages, 4 per sheet
		t.Fatalf("4-up %d %+v", pageCount(t, data), infos[0])
	}
	if _, err := run(t, invoiceTool(), t.TempDir(), files[:1], invoiceOptions{PerPage: 3}); err == nil {
		t.Fatal("3 per page unsupported")
	}
}
