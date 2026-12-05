package textextract

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/xuri/excelize/v2"
	"golang.org/x/text/encoding/simplifiedchinese"
)

func write(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func zipFile(t *testing.T, dir, name string, parts map[string]string) string {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for k, v := range parts {
		w, _ := zw.Create(k)
		w.Write([]byte(v))
	}
	zw.Close()
	return write(t, dir, name, buf.Bytes())
}

func extract(t *testing.T, p string) Doc {
	t.Helper()
	d, err := File(context.Background(), p)
	if err != nil {
		t.Fatal(p, err)
	}
	return d
}

func TestPlainCharsets(t *testing.T) {
	dir := t.TempDir()
	want := "你好，世界\nhello"
	gbk, _ := simplifiedchinese.GB18030.NewEncoder().String(want)
	u16 := utf16.Encode([]rune(want))
	le, be := []byte{0xFF, 0xFE}, []byte{0xFE, 0xFF}
	for _, c := range u16 {
		le = append(le, byte(c), byte(c>>8))
		be = append(be, byte(c>>8), byte(c))
	}
	var noBOM []byte
	for _, c := range utf16.Encode([]rune("plain ascii text in utf16")) {
		noBOM = append(noBOM, byte(c), byte(c>>8))
	}
	cases := map[string]struct {
		data []byte
		want string
	}{
		"utf8.txt":    {[]byte(want), want},
		"bom.txt":     {append([]byte{0xEF, 0xBB, 0xBF}, want...), want},
		"gbk.txt":     {[]byte(gbk), want},
		"le.txt":      {le, want},
		"be.txt":      {be, want},
		"nobom16.txt": {noBOM, "plain ascii text in utf16"},
		"latin1.txt":  {[]byte("caf\xe9 au lait"), "café au lait"},
	}
	for name, c := range cases {
		d := extract(t, write(t, dir, name, c.data))
		if d.Text != c.want {
			t.Errorf("%s: got %q want %q", name, d.Text, c.want)
		}
	}
}

func TestUnsupportedAndEmpty(t *testing.T) {
	dir := t.TempDir()
	if _, err := File(context.Background(), write(t, dir, "a.bin", []byte("x"))); !errors.Is(err, ErrUnsupported) {
		t.Fatal(err)
	}
	if _, err := File(context.Background(), write(t, dir, "e.txt", []byte("  \n"))); !errors.Is(err, ErrNoText) {
		t.Fatal(err)
	}
	if _, err := File(context.Background(), dir); err == nil {
		t.Fatal("folder")
	}
}

func TestExtsIncludesFormats(t *testing.T) {
	for _, e := range []string{".pdf", ".docx", ".pptx", ".xlsx", ".html", ".htm", ".epub", ".odt", ".rtf", ".txt"} {
		if !Supported("x" + e) {
			t.Errorf("%s not supported", e)
		}
	}
}

func TestDOCX(t *testing.T) {
	dir := t.TempDir()
	doc := `<?xml version="1.0"?><w:document xmlns:w="w"><w:body>
<w:p><w:r><w:t>第一段</w:t></w:r><w:r><w:tab/><w:t xml:space="preserve"> tail</w:t></w:r></w:p>
<w:p><w:r><w:t>Second</w:t></w:r></w:p>
<w:tbl><w:tr><w:tc><w:p><w:r><w:t>A1</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>B1</w:t></w:r></w:p></w:tc></w:tr></w:tbl>
</w:body></w:document>`
	core := `<cp:coreProperties xmlns:cp="a" xmlns:dc="b"><dc:title>My Doc</dc:title></cp:coreProperties>`
	d := extract(t, zipFile(t, dir, "a.docx", map[string]string{"word/document.xml": doc, "docProps/core.xml": core}))
	if d.Title != "My Doc" || d.Text != "第一段\t tail\nSecond\nA1\tB1" {
		t.Fatalf("%q %q", d.Title, d.Text)
	}
	if _, err := File(context.Background(), zipFile(t, dir, "bad.docx", map[string]string{"x": "y"})); err == nil {
		t.Fatal("expected error")
	}
	if _, err := File(context.Background(), write(t, dir, "notzip.docx", []byte("hi"))); err == nil {
		t.Fatal("expected error")
	}
}

func TestPPTX(t *testing.T) {
	dir := t.TempDir()
	slide := func(s string) string {
		return `<p:sld xmlns:p="p" xmlns:a="a"><p:txBody><a:p><a:r><a:t>` + s + `</a:t></a:r></a:p></p:txBody></p:sld>`
	}
	parts := map[string]string{
		"ppt/slides/slide10.xml":          slide("ten"),
		"ppt/slides/slide2.xml":           slide("two"),
		"ppt/slides/slide1.xml":           slide("one"),
		"ppt/notesSlides/notesSlide2.xml": slide("note two"),
	}
	d := extract(t, zipFile(t, dir, "a.pptx", parts))
	i1, i2, i10 := strings.Index(d.Text, "one"), strings.Index(d.Text, "two"), strings.Index(d.Text, "ten")
	if !(i1 >= 0 && i1 < i2 && i2 < i10) || !strings.Contains(d.Text, "Notes: note two") {
		t.Fatal(d.Text)
	}
}

func TestXLSX(t *testing.T) {
	dir := t.TempDir()
	f := excelize.NewFile()
	f.SetCellValue("Sheet1", "A1", "name")
	f.SetCellValue("Sheet1", "B1", "qty")
	f.SetCellValue("Sheet1", "A2", "苹果")
	f.SetCellValue("Sheet1", "B2", 3)
	f.NewSheet("Empty")
	f.NewSheet("Two")
	f.SetCellValue("Two", "A1", "x\ty")
	p := filepath.Join(dir, "a.xlsx")
	if err := f.SaveAs(p); err != nil {
		t.Fatal(err)
	}
	d := extract(t, p)
	want := "## Sheet1\nname\tqty\n苹果\t3\n\n## Two\nx y"
	if d.Text != want {
		t.Fatalf("%q", d.Text)
	}
}

func TestHTML(t *testing.T) {
	dir := t.TempDir()
	src := `<html><head><title>Page &amp; Title</title><style>p{color:red}</style><script>var x="<p>no</p>";</script></head>
<body><h1>Head</h1><p>one   two
three</p><p>second <b>bold</b> &lt;ok&gt;</p><ul><li>a</li><li>b</li></ul><pre>x
  y</pre><table><tr><td>1</td><td>2</td></tr></table></body></html>`
	d := extract(t, write(t, dir, "a.html", []byte(src)))
	if d.Title != "Page & Title" {
		t.Fatal(d.Title)
	}
	for _, s := range []string{"Head\n\none two three\n\nsecond bold <ok>", "- a\n- b", "x\n  y", "1\t2"} {
		if !strings.Contains(d.Text, s) {
			t.Errorf("missing %q in %q", s, d.Text)
		}
	}
	if strings.Contains(d.Text, "color") || strings.Contains(d.Text, "no") && strings.Contains(d.Text, "var x") {
		t.Fatal(d.Text)
	}
	// GBK page
	gbk, _ := simplifiedchinese.GBK.NewEncoder().String("<html><meta charset=gbk><body><p>中文内容</p></body></html>")
	d = extract(t, write(t, dir, "g.htm", []byte(gbk)))
	if !strings.Contains(d.Text, "中文内容") {
		t.Fatal(d.Text)
	}
}

func TestEPUB(t *testing.T) {
	dir := t.TempDir()
	parts := map[string]string{
		"META-INF/container.xml": `<container><rootfiles><rootfile full-path="OEBPS/content.opf"/></rootfiles></container>`,
		"OEBPS/content.opf": `<package><metadata><dc:title xmlns:dc="d">Book</dc:title></metadata>
<manifest><item id="c1" href="c1.xhtml"/><item id="c2" href="text/c2.xhtml"/></manifest>
<spine><itemref idref="c2"/><itemref idref="c1"/></spine></package>`,
		"OEBPS/c1.xhtml":      `<html><body><p>chapter one</p></body></html>`,
		"OEBPS/text/c2.xhtml": `<html><body><p>chapter two</p></body></html>`,
	}
	d := extract(t, zipFile(t, dir, "a.epub", parts))
	if d.Title != "Book" || d.Text != "chapter two\n\nchapter one" {
		t.Fatalf("%q %q", d.Title, d.Text)
	}
}

func TestODT(t *testing.T) {
	dir := t.TempDir()
	content := `<office:document-content xmlns:office="o" xmlns:text="t"><office:body><office:text><text:h>Title</text:h><text:p>a<text:s text:c="2"/>b<text:tab/>c<text:line-break/>d</text:p><text:p>两段</text:p></office:text></office:body></office:document-content>`
	meta := `<office:document-meta xmlns:office="o" xmlns:dc="d"><office:meta><dc:title>ODT T</dc:title></office:meta></office:document-meta>`
	d := extract(t, zipFile(t, dir, "a.odt", map[string]string{"content.xml": content, "meta.xml": meta}))
	if d.Title != "ODT T" || d.Text != "Title\na  b\tc\nd\n两段" {
		t.Fatalf("%q %q", d.Title, d.Text)
	}
}

func TestRTF(t *testing.T) {
	dir := t.TempDir()
	src := `{\rtf1\ansi\ansicpg1252\deff0{\fonttbl{\f0 Arial;}}{\colortbl;\red0\green0\blue0;}{\*\generator X;}\pard Hello \b bold\b0\par Caf\'e9 \u20013?\tab end\par}`
	d := extract(t, write(t, dir, "a.rtf", []byte(src)))
	if !strings.Contains(d.Text, "Hello bold\n") || strings.Contains(d.Text, "Arial") || strings.Contains(d.Text, "generator") || !strings.Contains(d.Text, "中") || !strings.Contains(d.Text, "\tend") {
		t.Fatalf("%q", d.Text)
	}
	gb, _ := simplifiedchinese.GBK.NewEncoder().Bytes([]byte("你好"))
	src2 := `{\rtf1\ansi\ansicpg936 ` + fmt.Sprintf(`\'%02x\'%02x\'%02x\'%02x`, gb[0], gb[1], gb[2], gb[3]) + `}`
	d = extract(t, write(t, dir, "b.rtf", []byte(src2)))
	if d.Text != "你好" {
		t.Fatalf("%q", d.Text)
	}
	if _, err := File(context.Background(), write(t, dir, "c.rtf", []byte("plain"))); err == nil {
		t.Fatal("expected error")
	}
}

func TestZipBomb(t *testing.T) {
	dir := t.TempDir()
	// A part bigger than the per-entry cap is refused (cap is 128 MB; build 130 MB of zeros, which compresses tiny).
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("word/document.xml")
	chunk := make([]byte, 1<<20)
	for i := 0; i < 130; i++ {
		w.Write(chunk)
	}
	zw.Close()
	p := write(t, dir, "bomb.docx", buf.Bytes())
	if _, err := File(context.Background(), p); !errors.Is(err, errTooLarge) {
		t.Fatalf("got %v", err)
	}
}

func TestClip(t *testing.T) {
	s := strings.Repeat("字", MaxChars+10)
	out, cut := clip(s)
	if !cut || len([]rune(out)) != MaxChars {
		t.Fatal(cut, len([]rune(out)))
	}
}

func TestCancelled(t *testing.T) {
	dir := t.TempDir()
	p := zipFile(t, dir, "a.pptx", map[string]string{"ppt/slides/slide1.xml": "<a:p xmlns:a='a'><a:t>x</a:t></a:p>"})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := File(ctx, p); err == nil {
		t.Fatal("expected cancel error")
	}
}
