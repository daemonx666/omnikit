package officetools

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/xml"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/daemonx666/omnikit/internal/pdfium"
	"github.com/klippa-app/go-pdfium/requests"
	qrcode "github.com/skip2/go-qrcode"
)

func zipEntries(t *testing.T, b []byte) map[string]string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		data, _ := io.ReadAll(rc)
		rc.Close()
		out[f.Name] = string(data)
	}
	return out
}

func wellFormed(t *testing.T, name, s string) {
	t.Helper()
	d := xml.NewDecoder(strings.NewReader(s))
	for {
		_, err := d.Token()
		if err == io.EOF {
			return
		}
		if err != nil {
			t.Fatalf("%s is not well-formed: %v", name, err)
		}
	}
}

func pngBytes(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for x := 0; x < w; x++ {
		for y := 0; y < h; y++ {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), 80, 255})
		}
	}
	var b bytes.Buffer
	png.Encode(&b, img)
	return b.Bytes()
}

func TestMarkdownToDocx(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "small pic.png"), pngBytes(200, 100), 0o644)
	os.WriteFile(filepath.Join(dir, "big.png"), pngBytes(2000, 1000), 0o644)
	md := "# 标题 Title\n\n正文 **粗体** *斜体* ~~删除~~ `code` [链接](https://example.com/a?b=1&c=2) 与 <https://go.dev>。\n软换行\n中文续行\n\n" +
		"- 项目一\n  - 子项 A\n  - 子项 B\n- [x] 完成\n- [ ] 待办\n\n3. 三\n4. 四\n\n> 引用\n>\n> > 嵌套\n\n```go\nfunc main() {\n\tprintln(\"<hi>\")\n}\n```\n\n" +
		"| 名称 | 数量 |\n|:--|--:|\n| 苹果 | 3 |\n| 梨 | 4 |\n\n---\n\n![图](small%20pic.png)\n\n![大](big.png)\n\n![远程](https://example.com/x.png)\n\n![缺](nope.png)\n"
	var buf bytes.Buffer
	st, err := markdownToDocx(&buf, []byte(md), dir)
	if err != nil {
		t.Fatal(err)
	}
	if st.Images != 2 || st.MissingImages != 2 {
		t.Fatalf("%+v", st)
	}
	files := zipEntries(t, buf.Bytes())
	for name, body := range files {
		if strings.HasSuffix(name, ".xml") || strings.HasSuffix(name, ".rels") {
			wellFormed(t, name, body)
		}
	}
	doc := files["word/document.xml"]
	for _, want := range []string{
		`<w:pStyle w:val="Heading1"/>`, "标题", " Title", `<w:b/>`, `<w:i/>`, `<w:strike/>`, `Consolas`, `<w:hyperlink r:id=`,
		`<w:numPr>`, `☑ `, `☐ `, `<w:tbl>`, `<w:jc w:val="right"/>`, `w:val="CodeBlock"`, `&lt;hi&gt;`, `<w:tab/>`,
		`<wp:extent cx="1905000" cy="952500"/>`, `<wp:extent cx="5731200" cy="2865600"/>`, `[远程]`, `[缺]`, `<w:pBdr>`, `w:left="1440"`,
		"软换行", "中文续行",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("document.xml lacks %q", want)
		}
	}
	if strings.Contains(doc, `软换行</w:t></w:r><w:r><w:t xml:space="preserve"> </w:t>`) {
		t.Error("space inserted between two CJK lines")
	}
	if !strings.Contains(files["word/_rels/document.xml.rels"], `Target="https://example.com/a?b=1&amp;c=2" TargetMode="External"`) ||
		!strings.Contains(files["word/_rels/document.xml.rels"], `https://go.dev`) {
		t.Errorf("rels: %s", files["word/_rels/document.xml.rels"])
	}
	if files["word/media/image1.png"] == "" || files["word/media/image2.png"] == "" {
		t.Error("media missing")
	}
	if !strings.Contains(files["word/styles.xml"], `w:eastAsia="等线"`) || !strings.Contains(files["word/styles.xml"], `w:styleId="Heading6"`) {
		t.Error("styles")
	}
	if !strings.Contains(files["word/numbering.xml"], `<w:startOverride w:val="3"/>`) {
		t.Error("ordered list start")
	}
	// empty input still gives a valid document
	var e bytes.Buffer
	if _, err := markdownToDocx(&e, nil, dir); err != nil {
		t.Fatal(err)
	}
	wellFormed(t, "empty", zipEntries(t, e.Bytes())["word/document.xml"])
}

func TestInvoiceTextRules(t *testing.T) {
	text := "电子发票（普通发票）\r\n发票号码：25312000000123456789\r\n开票日期：2025年05月01日\r\n购买方信息 名称：北京测试有限公司 统一社会信用代码/纳税人识别号：91110000MA01ABCDEF\r\n销售方信息 名称：上海样例科技有限公司\r\n统一社会信用代码/纳税人识别号：91310000MA02GHIJKL\r\n合 计 ¥100.00 ¥6.00\r\n价税合计（大写） 壹佰零陆元整 （小写）¥106.00\r\n"
	inv := parseInvoiceText(text)
	want := InvoiceInfo{Type: "电子发票（普通发票）", Number: "25312000000123456789", Date: "2025-05-01", BuyerName: "北京测试有限公司", BuyerTaxID: "91110000MA01ABCDEF",
		SellerName: "上海样例科技有限公司", SellerTax: "91310000MA02GHIJKL", Amount: "100.00", Tax: "6.00", Total: "106.00", Warnings: []string{}}
	if inv.Type != want.Type || inv.Number != want.Number || inv.Date != want.Date || inv.BuyerName != want.BuyerName || inv.BuyerTaxID != want.BuyerTaxID ||
		inv.SellerName != want.SellerName || inv.SellerTax != want.SellerTax || inv.Amount != want.Amount || inv.Tax != want.Tax || inv.Total != want.Total {
		t.Fatalf("got %+v", inv)
	}
	old := parseInvoiceText("发票代码：044001900111\n发票号码：12345678\n开票日期：2023年1月5日\n校验码：12345 67890 12345 67890\n")
	if old.Code != "044001900111" || old.Number != "12345678" || old.Date != "2023-01-05" || old.CheckCode != "12345678901234567890" {
		t.Fatalf("%+v", old)
	}
	qr, ok := parseInvoiceQR("01,10,044001900111,12345678,88.50,20230105,12345678901234567890,A1B2,")
	if !ok || qr.Type != "增值税电子普通发票" || qr.Amount != "88.50" || qr.Date != "2023-01-05" || qr.Code != "044001900111" {
		t.Fatalf("%+v", qr)
	}
	if _, ok := parseInvoiceQR("hello,world"); ok {
		t.Fatal("not an invoice qr")
	}
}

func TestInvoiceXML(t *testing.T) {
	x := `<?xml version="1.0" encoding="UTF-8"?><EInvoice><Header><EIid>25312000000123456789</EIid><InherentLabel><GeneralOrSpecialVAT><LabelCode>02</LabelCode></GeneralOrSpecialVAT></InherentLabel></Header>` +
		`<EInvoiceData><SellerInformation><SellerIdNum>91310000MA02GHIJKL</SellerIdNum><SellerName>上海样例</SellerName></SellerInformation>` +
		`<BuyerInformation><BuyerIdNum>91110000MA01ABCDEF</BuyerIdNum><BuyerName>北京测试</BuyerName></BuyerInformation>` +
		`<BasicInformation><TotalAmWithoutTax>100.00</TotalAmWithoutTax><TotalTaxAm>6.00</TotalTaxAm><TotalTax-includedAmount>106.00</TotalTax-includedAmount><RequestTime>2025-05-01 10:00:00</RequestTime></BasicInformation></EInvoiceData></EInvoice>`
	inv, score := parseInvoiceXML([]byte(x))
	if score < 5 || inv.Number != "25312000000123456789" || inv.Total != "106.00" || inv.Tax != "6.00" || inv.Amount != "100.00" || inv.Date != "2025-05-01" ||
		inv.SellerName != "上海样例" || inv.BuyerTaxID != "91110000MA01ABCDEF" || !strings.Contains(inv.Type, "普通发票") {
		t.Fatalf("%d %+v", score, inv)
	}
	p := filepath.Join(t.TempDir(), "e.xml")
	os.WriteFile(p, []byte(x), 0o644)
	got, err := readInvoice(context.Background(), p)
	if err != nil || got.File != "e.xml" || got.Source != "xml" {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err := readInvoice(context.Background(), writeFile(t, t.TempDir(), "x.xml", "<a><b>1</b></a>")); err == nil {
		t.Fatal("expected error")
	}
}

func qrImage(t *testing.T, content string) image.Image {
	t.Helper()
	b, err := qrcode.Encode(content, qrcode.Medium, 300)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func TestInvoiceQRImageAndPDF(t *testing.T) {
	content := "01,10,044001900111,12345678,88.50,20230105,12345678901234567890,A1B2,"
	// place the QR in the upper right of a larger white page
	page := image.NewRGBA(image.Rect(0, 0, 1654, 2339))
	for i := range page.Pix {
		page.Pix[i] = 255
	}
	q := qrImage(t, content)
	for x := 0; x < 300; x++ {
		for y := 0; y < 300; y++ {
			page.Set(1200+x, 100+y, q.At(x, y))
		}
	}
	dir := t.TempDir()
	ppath := filepath.Join(dir, "qr.png")
	f, _ := os.Create(ppath)
	png.Encode(f, page)
	f.Close()
	inv, err := readInvoice(context.Background(), ppath)
	if err != nil || inv.Number != "12345678" || inv.Source != "image" || inv.Amount != "88.50" {
		t.Fatalf("%+v %v", inv, err)
	}
	// the same image as a PDF page: QR decoded from the PDFium render
	var jb bytes.Buffer
	jpeg.Encode(&jb, page, &jpeg.Options{Quality: 90})
	pdfPath := filepath.Join(dir, "inv.pdf")
	pf, _ := os.Create(pdfPath)
	if err := writePDF(pf, []pdfPage{{jpeg: jb.Bytes(), wPt: 595, hPt: 842}}); err != nil {
		t.Fatal(err)
	}
	pf.Close()
	inv, err = readInvoice(context.Background(), pdfPath)
	if err != nil {
		t.Fatal(err)
	}
	if inv.Number != "12345678" || inv.Code != "044001900111" || inv.Date != "2023-01-05" || inv.Source != "pdf" || inv.Type != "增值税电子普通发票" {
		t.Fatalf("%+v", inv)
	}
	// text + QR merge
	m := combineInvoice("发票号码：99999999\n名称：甲公司\n名称：乙公司\n（小写）¥10.00", content, true)
	if m.Number != "12345678" || m.SellerName != "乙公司" || m.Total != "10.00" || len(m.Warnings) != 1 || m.Warnings[0] != "qrMismatch" {
		t.Fatalf("%+v", m)
	}
}

// buildOFD makes a small OFD package: a page with a template, text, a path, an image and a stamp.
func buildOFD(t *testing.T, pages int) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	add := func(name, body string) {
		w, _ := zw.Create(name)
		io.WriteString(w, body)
	}
	const ns = ` xmlns:ofd="http://www.ofdspec.org/2016"`
	add("OFD.xml", `<?xml version="1.0" encoding="UTF-8"?><ofd:OFD`+ns+` Version="1.1"><ofd:DocBody><ofd:DocInfo><ofd:DocID>1</ofd:DocID></ofd:DocInfo><ofd:DocRoot>Doc_0/Document.xml</ofd:DocRoot><ofd:Signatures>Doc_0/Signs/Signatures.xml</ofd:Signatures></ofd:DocBody></ofd:OFD>`)
	pg := ""
	for i := 0; i < pages; i++ {
		pg += `<ofd:Page ID="` + string(rune('1'+i)) + `" BaseLoc="Pages/Page_` + string(rune('0'+i)) + `/Content.xml"/>`
	}
	add("Doc_0/Document.xml", `<ofd:Document`+ns+`><ofd:CommonData><ofd:MaxUnitID>20</ofd:MaxUnitID><ofd:PageArea><ofd:PhysicalBox>0 0 210 140</ofd:PhysicalBox></ofd:PageArea><ofd:PublicRes>PublicRes.xml</ofd:PublicRes><ofd:DocumentRes>DocumentRes.xml</ofd:DocumentRes><ofd:TemplatePage ID="9" BaseLoc="Tpls/Tpl_0/Content.xml" ZOrder="Background"/></ofd:CommonData><ofd:Pages>`+pg+`</ofd:Pages></ofd:Document>`)
	add("Doc_0/PublicRes.xml", `<ofd:Res`+ns+` BaseLoc="Res"><ofd:Fonts><ofd:Font ID="3" FontName="宋体" FamilyName="SimSun"/></ofd:Fonts></ofd:Res>`)
	add("Doc_0/DocumentRes.xml", `<ofd:Res`+ns+` BaseLoc="Res"><ofd:MultiMedias><ofd:MultiMedia ID="4" Type="Image"><ofd:MediaFile>img.png</ofd:MediaFile></ofd:MultiMedia></ofd:MultiMedias></ofd:Res>`)
	zf, _ := zw.Create("Doc_0/Res/img.png")
	zf.Write(pngBytes(4, 4))
	txt := func(id, x, y, s string) string {
		return `<ofd:TextObject ID="` + id + `" Boundary="0 0 200 10" Font="3" Size="3.5"><ofd:FillColor Value="0 0 0"/><ofd:TextCode X="` + x + `" Y="` + y + `" DeltaX="g 3 4 3">` + s + `</ofd:TextCode></ofd:TextObject>`
	}
	add("Doc_0/Tpls/Tpl_0/Content.xml", `<ofd:Page`+ns+`><ofd:Content><ofd:Layer ID="8">`+txt("10", "10", "10", "发票号码：")+txt("11", "10", "15", "开票日期：")+`</ofd:Layer></ofd:Content></ofd:Page>`)
	content := `<ofd:Page` + ns + `><ofd:Template TemplateID="9" ZOrder="Background"/><ofd:Content><ofd:Layer ID="7">` +
		txt("20", "40", "10", "25123456789012345678") + txt("21", "40", "15", "2025年05月01日") +
		`<ofd:PathObject ID="22" Boundary="5 5 50 20" LineWidth="0.5" Fill="true"><ofd:FillColor Value="255 0 0"/><ofd:AbbreviatedData>S 1 1 L 10 1 L 10 10 C</ofd:AbbreviatedData></ofd:PathObject>` +
		`<ofd:ImageObject ID="23" Boundary="100 20 20 20" ResourceID="4" CTM="20 0 0 20 0 0"/>` +
		`<ofd:TextObject ID="24" Boundary="0 0 10 10" Font="3" Size="3"><ofd:TextCode X="1" Y="1">A&amp;B</ofd:TextCode></ofd:TextObject>` +
		`</ofd:Layer></ofd:Content></ofd:Page>`
	for i := 0; i < pages; i++ {
		add("Doc_0/Pages/Page_"+string(rune('0'+i))+"/Content.xml", content)
	}
	add("Doc_0/Signs/Signatures.xml", `<ofd:Signatures`+ns+`><ofd:Signature ID="s1" BaseLoc="Sign_0/Signature.xml" Type="Seal"/></ofd:Signatures>`)
	add("Doc_0/Signs/Sign_0/Signature.xml", `<ofd:Signature`+ns+`><ofd:SignedInfo><ofd:StampAnnot ID="30" PageRef="1" Boundary="150 90 30 30"/></ofd:SignedInfo><ofd:SignedValue>SignedValue.dat</ofd:SignedValue></ofd:Signature>`)
	sv, _ := zw.Create("Doc_0/Signs/Sign_0/SignedValue.dat")
	sv.Write([]byte("\x30\x82\x01garbage"))
	sv.Write(pngBytes(8, 8))
	sv.Write([]byte("trailer"))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestOFDRender(t *testing.T) {
	d, err := openOFD(buildOFD(t, 2))
	if err != nil {
		t.Fatal(err)
	}
	if len(d.pages) != 2 || d.fonts["3"][0] != "宋体" || d.media["4"] != "Doc_0/Res/img.png" {
		t.Fatalf("%+v", d)
	}
	svg, w, h, err := d.pageSVG(0)
	if err != nil {
		t.Fatal(err)
	}
	wellFormed(t, "svg", svg)
	if w != 210 || h != 140 {
		t.Fatalf("%v %v", w, h)
	}
	for _, want := range []string{`viewBox="0 0 210 140"`, "发票号码：", "25123456789012345678", `x="40 44 48 51"`[:6], `d="M 1 1 L 10 1 L 10 10 Z"`, `fill="rgb(255,0,0)"`,
		`<image width="1" height="1"`, `matrix(20 0 0 20 0 0)`, "A&amp;B", "'宋体'", `<image href="data:image/png;base64,`, `x="150" y="90" width="30" height="30"`} {
		if !strings.Contains(svg, want) {
			t.Errorf("svg lacks %q", want)
		}
	}
	// template (background) text comes before page text
	if strings.Index(svg, "发票号码：") > strings.Index(svg, "25123456789012345678") {
		t.Error("template drawn after content")
	}
	lines := d.textLines()
	if len(lines) != 6 || lines[1] != "发票号码： 25123456789012345678" {
		t.Fatalf("lines %q", lines)
	}
	if _, _, _, err := d.pageSVG(5); err == nil {
		t.Fatal("expected out of range")
	}
	if _, err := openOFD([]byte("not a zip")); err == nil {
		t.Fatal("expected error")
	}
	// invoice reader on OFD text layer
	p := filepath.Join(t.TempDir(), "x.ofd")
	os.WriteFile(p, buildOFD(t, 1), 0o644)
	inv, err := readInvoice(context.Background(), p)
	if err != nil || inv.Number != "25123456789012345678" || inv.Date != "2025-05-01" || inv.Source != "ofd" {
		t.Fatalf("%+v %v", inv, err)
	}
}

func TestOFDServiceAndPDF(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "doc.ofd")
	os.WriteFile(p, buildOFD(t, 2), 0o644)
	s := New(Deps{})
	defer s.OfdClose()
	info, err := s.OfdOpen(p)
	if err != nil || info.Pages != 2 || info.Sizes[0].W != 210 {
		t.Fatalf("%+v %v", info, err)
	}
	if svg, err := s.OfdPage(1); err != nil || !strings.HasPrefix(svg, "<svg") {
		t.Fatal(err)
	}
	if err := s.OfdPdfBegin(); err != nil {
		t.Fatal(err)
	}
	var jb bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 420, 280))
	for i := range img.Pix {
		img.Pix[i] = 200
	}
	jpeg.Encode(&jb, img, nil)
	b64 := "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(jb.Bytes())
	if err := s.OfdPdfAddPage(0, b64); err != nil {
		t.Fatal(err)
	}
	if _, err := s.OfdPdfFinish(""); err == nil {
		t.Fatal("expected missing page error")
	}
	s.OfdPdfBegin()
	s.OfdPdfAddPage(0, b64)
	s.OfdPdfAddPage(1, b64)
	if err := s.OfdPdfAddPage(1, "AAAA"); err == nil {
		t.Fatal("expected JPEG error")
	}
	out, err := s.OfdPdfFinish("")
	if err != nil || filepath.Base(out) != "doc.pdf" {
		t.Fatal(out, err)
	}
	// the PDF opens in PDFium with 2 pages of 595x397 pt
	err = pdfium.With(context.Background(), func(pd pdfium.Pdfium) error {
		doc, err := pd.OpenDocument(&requests.OpenDocument{FilePath: &out})
		if err != nil {
			return err
		}
		defer pd.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: doc.Document})
		pc, err := pd.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: doc.Document})
		if err != nil || pc.PageCount != 2 {
			t.Fatalf("pages %v %v", pc, err)
		}
		sz, err := pd.FPDF_GetPageWidthF(&requests.FPDF_GetPageWidthF{Page: requests.Page{ByIndex: &requests.PageByIndex{Document: doc.Document, Index: 0}}})
		if err != nil || sz.PageWidth < 595 || sz.PageWidth > 596 {
			t.Fatalf("width %v %v", sz, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// second export never overwrites
	s.OfdPdfBegin()
	s.OfdPdfAddPage(0, b64)
	s.OfdPdfAddPage(1, b64)
	out2, err := s.OfdPdfFinish("")
	if err != nil || filepath.Base(out2) != "doc (2).pdf" {
		t.Fatal(out2, err)
	}
	// export to a chosen path
	s.OfdPdfBegin()
	s.OfdPdfAddPage(0, b64)
	s.OfdPdfAddPage(1, b64)
	chosen := filepath.Join(dir, "chosen.pdf")
	if got, err := s.OfdPdfFinish(chosen); err != nil || got != chosen {
		t.Fatal(got, err)
	}
}

func TestInvoiceExport(t *testing.T) {
	s := New(Deps{})
	p := filepath.Join(t.TempDir(), "inv.xlsx")
	hs := []string{"f", "t", "c", "n", "d", "k", "b", "bt", "s", "st", "a", "tx", "tt"}
	items := []InvoiceInfo{
		{File: "a.pdf", Number: "00012345678901234567", Amount: "100.10", Tax: "6.00", Total: "106.10"},
		{File: "b.pdf", Number: "2", Amount: "0.20", Tax: "0.01", Total: "0.21"},
	}
	if err := s.InvoiceExport(p, hs, "TOTAL", items); err != nil {
		t.Fatal(err)
	}
	rows := readAll(t, p, "")
	if len(rows) != 4 || rows[1][3] != "00012345678901234567" || rows[3][0] != "TOTAL" || rows[3][10] != "100.30" || rows[3][12] != "106.31" {
		t.Fatalf("%v", rows)
	}
}
