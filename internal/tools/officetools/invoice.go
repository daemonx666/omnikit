package officetools

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/daemonx666/omnikit/internal/imageio"
	"github.com/daemonx666/omnikit/internal/jobs"
	"github.com/daemonx666/omnikit/internal/pdfium"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
	"github.com/xuri/excelize/v2"
)

// InvoiceInfo holds the fields read from one e-invoice.
type InvoiceInfo struct {
	File       string `json:"file"`
	Source     string `json:"source"` // ofd, xml, pdf, image
	Type       string `json:"type"`
	Code       string `json:"code"`
	Number     string `json:"number"`
	Date       string `json:"date"` // YYYY-MM-DD
	CheckCode  string `json:"checkCode"`
	BuyerName  string `json:"buyerName"`
	BuyerTaxID string `json:"buyerTaxId"`
	SellerName string `json:"sellerName"`
	SellerTax  string `json:"sellerTaxId"`
	Amount     string `json:"amount"` // before tax
	Tax        string `json:"tax"`
	Total      string `json:"total"` // 价税合计
	// Warnings are keys the front end translates: qrAmount, qrMismatch.
	Warnings []string `json:"warnings"`

	reqDate string
}

func invoiceReaderTool() jobs.Tool {
	return jobs.Tool{ID: "office.invoice-reader", Mode: jobs.Each, Run: func(ctx context.Context, t *jobs.Task) (jobs.Result, error) {
		inv, err := readInvoice(ctx, t.Input)
		if err != nil {
			return jobs.Result{}, err
		}
		return jobs.Result{Note: inv.Number, Data: inv}, nil
	}}
}

func readInvoice(ctx context.Context, path string) (InvoiceInfo, error) {
	var inv InvoiceInfo
	var err error
	switch ext := extOf(path); ext {
	case "xml":
		var b []byte
		if b, err = os.ReadFile(path); err != nil {
			return inv, err
		}
		var score int
		inv, score = parseInvoiceXML(b)
		if score == 0 {
			return inv, errors.New("no invoice fields found in this XML")
		}
		inv.Source = "xml"
	case "ofd":
		inv, err = readInvoiceOFD(path)
		inv.Source = "ofd"
	case "pdf":
		inv, err = readInvoicePDF(ctx, path)
		inv.Source = "pdf"
	case "png", "jpg", "jpeg", "bmp", "webp", "tif", "tiff", "gif":
		var img image.Image
		if img, _, err = imageio.Decode(path); err != nil {
			return inv, err
		}
		s, ok := decodeQR(img)
		if !ok {
			return inv, errors.New("no invoice QR code found in the image")
		}
		var qr InvoiceInfo
		if qr, ok = parseInvoiceQR(s); !ok {
			return inv, errors.New("the QR code is not an invoice QR code")
		}
		inv = qr
		inv.Source = "image"
	default:
		return inv, fmt.Errorf("unsupported file type .%s", ext)
	}
	if err != nil {
		return inv, err
	}
	inv.File = filepath.Base(path)
	if inv.Warnings == nil {
		inv.Warnings = []string{}
	}
	if inv.Number == "" && inv.Total == "" && inv.SellerName == "" {
		return inv, errors.New("could not find invoice fields (scanned image PDFs without a QR code are not supported)")
	}
	return inv, nil
}

// --- merging and normalising ---

func fillBlank(dst *InvoiceInfo, src InvoiceInfo) {
	set := func(d *string, s string) {
		if *d == "" {
			*d = s
		}
	}
	set(&dst.Type, src.Type)
	set(&dst.Code, src.Code)
	set(&dst.Number, src.Number)
	set(&dst.Date, src.Date)
	set(&dst.CheckCode, src.CheckCode)
	set(&dst.BuyerName, src.BuyerName)
	set(&dst.BuyerTaxID, src.BuyerTaxID)
	set(&dst.SellerName, src.SellerName)
	set(&dst.SellerTax, src.SellerTax)
	set(&dst.Amount, src.Amount)
	set(&dst.Tax, src.Tax)
	set(&dst.Total, src.Total)
}

var reDateDigits = regexp.MustCompile(`(\d{4})\D{0,2}(\d{1,2})\D{0,2}(\d{1,2})`)

func normDate(s string) string {
	m := reDateDigits.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return strings.TrimSpace(s)
	}
	mo, _ := strconv.Atoi(m[2])
	d, _ := strconv.Atoi(m[3])
	return fmt.Sprintf("%s-%02d-%02d", m[1], mo, d)
}

func normMoney(s string) string {
	s = strings.NewReplacer(",", "", "¥", "", "￥", "", " ", "", "元", "").Replace(strings.TrimSpace(s))
	if s == "" || strings.Contains(s, "*") {
		return ""
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return s
	}
	return strconv.FormatFloat(f, 'f', 2, 64)
}

// --- XML (全电发票 XML, OFD invoice metadata) ---

var xmlSkip = map[string]bool{"ofd.xml": true, "document.xml": true, "content.xml": true, "publicres.xml": true, "documentres.xml": true, "signatures.xml": true, "signature.xml": true}

func parseInvoiceXML(b []byte) (InvoiceInfo, int) {
	root, err := parseXML(b)
	if err != nil {
		return InvoiceInfo{}, 0
	}
	var inv InvoiceInfo
	var walk func(n *xnode, anc string)
	walk = func(n *xnode, anc string) {
		name := strings.ToLower(n.Name)
		if len(n.Kids) == 0 {
			if v := n.text(); v != "" {
				assignInvoiceField(&inv, anc, name, v)
			}
			return
		}
		for _, k := range n.Kids {
			walk(k, anc+"/"+name)
		}
	}
	walk(root, "")
	if inv.Date == "" {
		inv.Date = inv.reqDate
	}
	inv.Date = normDate(inv.Date)
	inv.Amount, inv.Tax, inv.Total = normMoney(inv.Amount), normMoney(inv.Tax), normMoney(inv.Total)
	score := 0
	for _, v := range []string{inv.Number, inv.Date, inv.Total, inv.SellerName, inv.BuyerName, inv.Code} {
		if v != "" {
			score++
		}
	}
	if inv.Number == "" {
		score = 0
	}
	return inv, score
}

func assignInvoiceField(inv *InvoiceInfo, anc, name, v string) {
	set := func(d *string) {
		if *d == "" {
			*d = v
		}
	}
	buyer := strings.Contains(anc, "buyer") || strings.HasPrefix(name, "buyer")
	seller := strings.Contains(anc, "seller") || strings.HasPrefix(name, "seller")
	isName := strings.HasSuffix(name, "name") && !strings.Contains(name, "bank") && !strings.Contains(name, "contact")
	isTax := strings.Contains(name, "idnum") || strings.Contains(name, "taxid") || strings.Contains(name, "taxpayer") || name == "buyerid" || name == "sellerid"
	switch {
	case buyer && isName:
		set(&inv.BuyerName)
	case buyer && isTax:
		set(&inv.BuyerTaxID)
	case seller && isName:
		set(&inv.SellerName)
	case seller && isTax:
		set(&inv.SellerTax)
	}
	switch name {
	case "invoicecode":
		set(&inv.Code)
	case "invoiceno", "invoicenumber", "eiid":
		set(&inv.Number)
	case "issuedate", "issuetime", "invoicedate":
		set(&inv.Date)
	case "requesttime":
		set(&inv.reqDate)
	case "checkcode":
		set(&inv.CheckCode)
	case "taxexclusivetotalamount", "totalamwithouttax", "amountwithouttax":
		set(&inv.Amount)
	case "taxtotalamount", "totaltaxam":
		set(&inv.Tax)
	case "taxinclusivetotalamount", "totaltax-includedamount", "totaltaxincludedamount":
		set(&inv.Total)
	case "invoicetype", "invoicetypename":
		set(&inv.Type)
	case "labelcode":
		if strings.Contains(anc, "generalorspecialvat") && inv.Type == "" {
			switch v {
			case "01":
				inv.Type = "电子发票（增值税专用发票）"
			case "02":
				inv.Type = "电子发票（普通发票）"
			}
		}
	}
}

// --- OFD ---

func readInvoiceOFD(path string) (InvoiceInfo, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return InvoiceInfo{}, err
	}
	var best InvoiceInfo
	bestScore := 0
	if zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data))); err == nil {
		for _, f := range zr.File {
			base := strings.ToLower(filepath.Base(f.Name))
			if !strings.HasSuffix(base, ".xml") || xmlSkip[base] || f.UncompressedSize64 > 2<<20 {
				continue
			}
			rc, err := f.Open()
			if err != nil {
				continue
			}
			b, _ := io.ReadAll(io.LimitReader(rc, 2<<20))
			rc.Close()
			if inv, score := parseInvoiceXML(b); score > bestScore {
				best, bestScore = inv, score
			}
		}
	}
	d, derr := openOFD(data)
	if derr != nil && bestScore == 0 {
		return InvoiceInfo{}, derr
	}
	if derr == nil && (bestScore < 5 || best.Total == "" || best.SellerName == "") {
		txt := parseInvoiceText(strings.Join(d.textLines(), "\n"))
		fillBlank(&best, txt)
	}
	return best, nil
}

// --- PDF ---

func readInvoicePDF(ctx context.Context, path string) (InvoiceInfo, error) {
	var text, qrText string
	var qrOK bool
	err := pdfium.With(ctx, func(p pdfium.Pdfium) error {
		doc, err := p.OpenDocument(&requests.OpenDocument{FilePath: &path})
		if err != nil {
			return err
		}
		defer p.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: doc.Document})
		pc, err := p.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: doc.Document})
		if err != nil {
			return err
		}
		var sb strings.Builder
		for i := 0; i < pc.PageCount && i < 3; i++ {
			r, err := p.GetPageText(&requests.GetPageText{Page: requests.Page{ByIndex: &requests.PageByIndex{Document: doc.Document, Index: i}}})
			if err == nil {
				sb.WriteString(r.Text)
				sb.WriteString("\n")
			}
		}
		text = sb.String()
		if err := ctx.Err(); err != nil {
			return err
		}
		render, err := p.RenderPageInDPI(&requests.RenderPageInDPI{DPI: 200, Page: requests.Page{ByIndex: &requests.PageByIndex{Document: doc.Document, Index: 0}}})
		if err != nil {
			return nil // text only
		}
		defer render.Cleanup()
		img := render.Result.RenderedImage
		if img == nil {
			return nil
		}
		qrText, qrOK = decodeQR(img)
		return nil
	})
	if err != nil {
		return InvoiceInfo{}, err
	}
	return combineInvoice(text, qrText, qrOK), nil
}

// combineInvoice merges the QR fields (reliable core fields) with the text-layer fields.
func combineInvoice(text, qrText string, qrOK bool) InvoiceInfo {
	inv := parseInvoiceText(text)
	if qrOK {
		if qr, ok := parseInvoiceQR(qrText); ok {
			if inv.Number != "" && qr.Number != "" && inv.Number != qr.Number {
				inv.Warnings = append(inv.Warnings, "qrMismatch")
			}
			qrAmount := qr.Amount
			qr.Amount = ""
			// QR values win for the core fields
			if qr.Code != "" {
				inv.Code = qr.Code
			}
			if qr.Number != "" {
				inv.Number = qr.Number
			}
			if qr.Date != "" {
				inv.Date = qr.Date
			}
			if qr.CheckCode != "" && inv.CheckCode == "" {
				inv.CheckCode = qr.CheckCode
			}
			if inv.Type == "" {
				inv.Type = qr.Type
			}
			if inv.Amount == "" && inv.Total == "" && qrAmount != "" {
				inv.Amount = qrAmount
				inv.Warnings = append(inv.Warnings, "qrAmount")
			}
		}
	}
	return inv
}

// --- QR ---

func decodeQR(img image.Image) (string, bool) {
	b := img.Bounds()
	tries := []image.Rectangle{b}
	h, w := b.Dy(), b.Dx()
	tries = append(tries,
		image.Rect(b.Min.X, b.Min.Y, b.Max.X, b.Min.Y+h*45/100),
		image.Rect(b.Min.X+w/2, b.Min.Y, b.Max.X, b.Min.Y+h*45/100),
		image.Rect(b.Min.X, b.Min.Y, b.Min.X+w/2, b.Min.Y+h*45/100),
	)
	hints := map[gozxing.DecodeHintType]interface{}{gozxing.DecodeHintType_TRY_HARDER: true, gozxing.DecodeHintType_CHARACTER_SET: "UTF-8"}
	for _, r := range tries {
		sub := img
		if r != b {
			if s, ok := img.(interface {
				SubImage(image.Rectangle) image.Image
			}); ok {
				sub = s.SubImage(r)
			} else {
				continue
			}
		}
		bmp, err := gozxing.NewBinaryBitmapFromImage(sub)
		if err != nil {
			continue
		}
		res, err := qrcode.NewQRCodeReader().Decode(bmp, hints)
		if err == nil && res != nil && res.GetText() != "" {
			return res.GetText(), true
		}
	}
	return "", false
}

var qrTypes = map[string]string{
	"01": "增值税专用发票", "02": "货运运输业增值税专用发票", "03": "机动车销售统一发票", "04": "增值税普通发票",
	"08": "增值税电子专用发票", "10": "增值税电子普通发票", "11": "增值税普通发票（卷式）", "14": "通行费电子发票", "15": "二手车销售统一发票",
	"31": "电子发票（增值税专用发票）", "32": "电子发票（普通发票）",
}

// parseInvoiceQR reads the invoice QR text: 01,type,code,number,amount,date,check code,…
func parseInvoiceQR(s string) (InvoiceInfo, bool) {
	f := strings.Split(strings.TrimSpace(s), ",")
	if len(f) < 6 || f[0] != "01" {
		return InvoiceInfo{}, false
	}
	number := strings.TrimSpace(f[3])
	if len(number) < 8 || strings.Trim(number, "0123456789") != "" {
		return InvoiceInfo{}, false
	}
	inv := InvoiceInfo{Type: qrTypes[strings.TrimSpace(f[1])], Code: strings.TrimSpace(f[2]), Number: number, Amount: normMoney(f[4]), Date: normDate(f[5])}
	if len(f) > 6 {
		inv.CheckCode = strings.TrimSpace(f[6])
	}
	return inv, true
}

// --- text layer ---

var (
	reNumber   = regexp.MustCompile(`发票号码\s*[：:]?\s*([0-9]{8,20})`)
	reCode     = regexp.MustCompile(`发票代码\s*[：:]?\s*([0-9]{10,12})`)
	reDateCN   = regexp.MustCompile(`开票日期\s*[：:]?\s*(\d{4})\s*年\s*(\d{1,2})\s*月\s*(\d{1,2})\s*日`)
	reDateISO  = regexp.MustCompile(`开票日期\s*[：:]?\s*(\d{4})[-/.](\d{1,2})[-/.](\d{1,2})`)
	reCheck    = regexp.MustCompile(`校\s*验\s*码\s*[：:]?\s*((?:\d[ ]?){20})`)
	reNameLbl  = regexp.MustCompile(`名\s*称\s*[：:]\s*([^\r\n]*)`)
	reTaxID    = regexp.MustCompile(`(?:纳税人识别号|识别号)\s*[：:]?\s*([0-9A-Za-z]{15,20})`)
	reSum      = regexp.MustCompile(`合\s*计[^\d¥￥\n]*[¥￥]\s*([\d,]+\.\d{1,2}|\*+)[^\d¥￥\n]*[¥￥]\s*([\d,]+\.\d{1,2}|\*+)`)
	reTotal    = regexp.MustCompile(`[（(]\s*小写\s*[）)]\s*[¥￥]?\s*([\d,]+\.\d{1,2})`)
	reTotal2   = regexp.MustCompile(`价税合计[^\d¥￥]*?[¥￥]\s*([\d,]+\.\d{1,2})`)
	reType     = regexp.MustCompile(`电子发票\s*[（(][^）)\r\n]{2,16}[）)]|增值税(?:电子)?(?:专用|普通)发票[（(]?[^\r\n）)]{0,6}[）)]?`)
	reNum20    = regexp.MustCompile(`(?:^|[^\d])(\d{20})(?:[^\d]|$)`)
	nameCutter = []string{"名称", "名 称", "统一社会信用代码", "纳税人识别号", "销售方", "购买方", "购 买 方", "销 售 方", "地址", "开户行", "买方", "卖方", "信息"}
)

func cleanName(s string) string {
	s = strings.TrimSpace(s)
	for _, c := range nameCutter {
		if i := strings.Index(s, c); i > 0 {
			s = s[:i]
		}
	}
	return strings.TrimSpace(s)
}

// parseInvoiceText applies the regex rules to a PDF / OFD text layer.
func parseInvoiceText(text string) InvoiceInfo {
	var inv InvoiceInfo
	if m := reNumber.FindStringSubmatch(text); m != nil {
		inv.Number = m[1]
	} else if m := reNum20.FindStringSubmatch(text); m != nil {
		inv.Number = m[1]
	}
	if m := reCode.FindStringSubmatch(text); m != nil {
		inv.Code = m[1]
	}
	if m := reDateCN.FindStringSubmatch(text); m != nil {
		inv.Date = normDate(m[1] + "-" + m[2] + "-" + m[3])
	} else if m := reDateISO.FindStringSubmatch(text); m != nil {
		inv.Date = normDate(m[1] + "-" + m[2] + "-" + m[3])
	}
	if m := reCheck.FindStringSubmatch(text); m != nil {
		inv.CheckCode = strings.ReplaceAll(m[1], " ", "")
	}
	names := reNameLbl.FindAllStringSubmatch(text, -1)
	if len(names) > 0 {
		inv.BuyerName = cleanName(names[0][1])
	}
	if len(names) > 1 {
		inv.SellerName = cleanName(names[1][1])
	}
	ids := reTaxID.FindAllStringSubmatch(text, -1)
	if len(ids) > 0 {
		inv.BuyerTaxID = strings.ToUpper(ids[0][1])
	}
	if len(ids) > 1 {
		inv.SellerTax = strings.ToUpper(ids[1][1])
	}
	if m := reSum.FindStringSubmatch(text); m != nil {
		inv.Amount, inv.Tax = normMoney(m[1]), normMoney(m[2])
	}
	if m := reTotal.FindStringSubmatch(text); m != nil {
		inv.Total = normMoney(m[1])
	} else if m := reTotal2.FindStringSubmatch(text); m != nil {
		inv.Total = normMoney(m[1])
	}
	if m := reType.FindString(text); m != "" {
		inv.Type = strings.NewReplacer("(", "（", ")", "）", " ", "").Replace(m)
	}
	inv.Warnings = []string{}
	return inv
}

// --- export ---

func cents(s string) int64 {
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return 0
	}
	return int64(math.Round(f * 100))
}

// InvoiceExport writes the table to an .xlsx file at path (picked in a Save dialog) with a totals row.
// headers are the 13 column titles in order: file, type, code, number, date, check code, buyer, buyer tax id,
// seller, seller tax id, amount, tax, total. totalLabel is written in the totals row.
func (s *Service) InvoiceExport(path string, headers []string, totalLabel string, items []InvoiceInfo) error {
	if len(headers) != 13 {
		return errors.New("expected 13 column headers")
	}
	f := excelize.NewFile()
	defer f.Close()
	sheet := f.GetSheetName(0)
	hs, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}, Fill: excelize.Fill{Type: "pattern", Color: []string{"#EDEDED"}, Pattern: 1}})
	ms, _ := f.NewStyle(&excelize.Style{NumFmt: 4})
	bold, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}, NumFmt: 4})
	for i, h := range headers {
		_ = f.SetCellStr(sheet, cellRef(i, 0), h)
	}
	_ = f.SetCellStyle(sheet, "A1", cellRef(12, 0), hs)
	var sa, st, sg int64
	for r, it := range items {
		row := r + 1
		strs := []string{it.File, it.Type, it.Code, it.Number, it.Date, it.CheckCode, it.BuyerName, it.BuyerTaxID, it.SellerName, it.SellerTax}
		for c, v := range strs {
			_ = f.SetCellStr(sheet, cellRef(c, row), v) // text: keeps leading zeros and long numbers
		}
		for k, v := range []string{it.Amount, it.Tax, it.Total} {
			if v == "" {
				continue
			}
			x, err := strconv.ParseFloat(v, 64)
			if err != nil {
				_ = f.SetCellStr(sheet, cellRef(10+k, row), v)
				continue
			}
			_ = f.SetCellFloat(sheet, cellRef(10+k, row), x, 2, 64)
			_ = f.SetCellStyle(sheet, cellRef(10+k, row), cellRef(10+k, row), ms)
		}
		sa += cents(it.Amount)
		st += cents(it.Tax)
		sg += cents(it.Total)
	}
	tr := len(items) + 1
	_ = f.SetCellStr(sheet, cellRef(0, tr), totalLabel)
	for k, v := range []int64{sa, st, sg} {
		_ = f.SetCellFloat(sheet, cellRef(10+k, tr), float64(v)/100, 2, 64)
	}
	_ = f.SetCellStyle(sheet, cellRef(10, tr), cellRef(12, tr), bold)
	widths := []float64{26, 22, 14, 24, 12, 24, 30, 22, 30, 22, 12, 12, 12}
	for i, w := range widths {
		col, _ := excelize.ColumnNumberToName(i + 1)
		_ = f.SetColWidth(sheet, col, col, w)
	}
	out, err := createReplace(path)
	if err != nil {
		return err
	}
	defer out.Abort()
	if _, err := f.WriteTo(out); err != nil {
		return err
	}
	return out.Commit()
}
