package officetools

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/daemonx666/omnikit/internal/imageio"
	"github.com/daemonx666/omnikit/internal/jobs"
	"github.com/daemonx666/omnikit/internal/outpath"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
)

func mdToWordTool() jobs.Tool {
	return jobs.Tool{ID: "office.md-to-word", Mode: jobs.Each, Run: func(ctx context.Context, t *jobs.Task) (jobs.Result, error) {
		src, err := os.ReadFile(t.Input)
		if err != nil {
			return jobs.Result{}, err
		}
		if err := ctx.Err(); err != nil {
			return jobs.Result{}, err
		}
		out := t.Out.For(t.Input, "", ".docx")
		f, err := outpath.Create(out)
		if err != nil {
			return jobs.Result{}, err
		}
		st, err := markdownToDocx(f, []byte(decodeText(src)), filepath.Dir(t.Input))
		if err == nil {
			err = ctx.Err()
		}
		if err != nil {
			f.Abort()
			return jobs.Result{}, err
		}
		if err := f.Commit(); err != nil {
			return jobs.Result{}, err
		}
		note := ""
		if st.Images > 0 {
			note = fmt.Sprintf("%d images", st.Images)
		}
		return jobs.Result{Outputs: []string{f.Path()}, Note: note, Data: st}, nil
	}}
}

// DocxStats is what a conversion produced.
type DocxStats struct {
	Images        int `json:"images"`
	MissingImages int `json:"missingImages"`
}

const (
	maxImageEMU = 5731200 // A4 text width (15.92 cm)
	maxImageH   = 8000000
)

type docxRel struct {
	id, typ, target string
	external        bool
}

type docxMedia struct {
	name string
	data []byte
}

type docxBuilder struct {
	src     []byte
	baseDir string
	body    strings.Builder
	rels    []docxRel
	media   []docxMedia
	byPath  map[string]string // image path → rel id
	imgSize map[string][2]int
	nextID  int
	docPrID int
	nums    []int // start values of ordered lists (numId = index + 2)
	stats   DocxStats
}

type blockCtx struct {
	quote   int
	depth   int // list depth
	numID   int
	item    bool // inside a list item
	bullet  bool // next paragraph starts a list item
	inTable bool
}

type runProps struct {
	bold, italic, strike, code, link bool
}

const (
	nsW   = "http://schemas.openxmlformats.org/wordprocessingml/2006/main"
	nsR   = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	nsWP  = "http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing"
	nsA   = "http://schemas.openxmlformats.org/drawingml/2006/main"
	nsPic = "http://schemas.openxmlformats.org/drawingml/2006/picture"
)

// markdownToDocx converts Markdown to a .docx written to w. Relative image paths resolve against baseDir.
func markdownToDocx(w io.Writer, src []byte, baseDir string) (DocxStats, error) {
	md := goldmark.New(goldmark.WithExtensions(extension.GFM))
	doc := md.Parser().Parse(text.NewReader(src))
	b := &docxBuilder{src: src, baseDir: baseDir, byPath: map[string]string{}, imgSize: map[string][2]int{}, nextID: 1}
	b.blocks(doc, blockCtx{})
	if b.body.Len() == 0 {
		b.body.WriteString(`<w:p/>`)
	}
	zw := zip.NewWriter(w)
	add := func(name, content string) error {
		f, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = io.WriteString(f, content)
		return err
	}
	docXML := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<w:document xmlns:w="` + nsW + `" xmlns:r="` + nsR + `" xmlns:wp="` + nsWP + `" xmlns:a="` + nsA + `" xmlns:pic="` + nsPic + `"><w:body>` +
		b.body.String() +
		`<w:sectPr><w:pgSz w:w="11906" w:h="16838"/><w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440" w:header="851" w:footer="992" w:gutter="0"/></w:sectPr></w:body></w:document>`
	var rels strings.Builder
	rels.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	rels.WriteString(`<Relationship Id="rIdStyles" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>`)
	rels.WriteString(`<Relationship Id="rIdNumbering" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/numbering" Target="numbering.xml"/>`)
	for _, r := range b.rels {
		mode := ""
		if r.external {
			mode = ` TargetMode="External"`
		}
		fmt.Fprintf(&rels, `<Relationship Id="%s" Type="%s" Target="%s"%s/>`, r.id, r.typ, attrEsc(r.target), mode)
	}
	rels.WriteString(`</Relationships>`)
	steps := []struct{ name, body string }{
		{"[Content_Types].xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
			`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/>` +
			`<Default Extension="png" ContentType="image/png"/><Default Extension="jpeg" ContentType="image/jpeg"/>` +
			`<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>` +
			`<Override PartName="/word/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"/>` +
			`<Override PartName="/word/numbering.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.numbering+xml"/></Types>`},
		{"_rels/.rels", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`},
		{"word/document.xml", docXML},
		{"word/_rels/document.xml.rels", rels.String()},
		{"word/styles.xml", docxStyles},
		{"word/numbering.xml", b.numberingXML()},
	}
	for _, s := range steps {
		if err := add(s.name, s.body); err != nil {
			return b.stats, err
		}
	}
	for _, m := range b.media {
		f, err := zw.Create("word/media/" + m.name)
		if err != nil {
			return b.stats, err
		}
		if _, err := f.Write(m.data); err != nil {
			return b.stats, err
		}
	}
	return b.stats, zw.Close()
}

func (b *docxBuilder) relID() string {
	id := fmt.Sprintf("rId%d", b.nextID)
	b.nextID++
	return id
}

// --- blocks ---

func (b *docxBuilder) blocks(n ast.Node, c blockCtx) {
	for k := n.FirstChild(); k != nil; k = k.NextSibling() {
		b.block(k, c)
		c.bullet = false
	}
}

func (b *docxBuilder) pPr(style string, c blockCtx, extra string) string {
	var sb strings.Builder
	sb.WriteString("<w:pPr>")
	if style != "" {
		fmt.Fprintf(&sb, `<w:pStyle w:val="%s"/>`, style)
	}
	if c.bullet && c.depth > 0 {
		fmt.Fprintf(&sb, `<w:numPr><w:ilvl w:val="%d"/><w:numId w:val="%d"/></w:numPr>`, min(c.depth-1, 8), c.numID)
	}
	sb.WriteString(extra)
	switch {
	case c.item && !c.bullet && c.depth > 0:
		fmt.Fprintf(&sb, `<w:ind w:left="%d"/>`, 720*c.depth)
	case c.quote > 0 && style == "Quote":
		fmt.Fprintf(&sb, `<w:ind w:left="%d"/>`, 720*c.quote)
	}
	sb.WriteString("</w:pPr>")
	return sb.String()
}

func (b *docxBuilder) block(n ast.Node, c blockCtx) {
	switch x := n.(type) {
	case *ast.Heading:
		fmt.Fprintf(&b.body, "<w:p>%s%s</w:p>", b.pPr(fmt.Sprintf("Heading%d", min(x.Level, 6)), blockCtx{}, ""), b.inlines(x, runProps{}))
	case *ast.Paragraph, *ast.TextBlock:
		style := ""
		if c.quote > 0 {
			style = "Quote"
		}
		fmt.Fprintf(&b.body, "<w:p>%s%s</w:p>", b.pPr(style, c, ""), b.inlines(n, runProps{}))
	case *ast.Blockquote:
		c.quote++
		b.blocks(x, c)
	case *ast.List:
		c.depth++
		if x.IsOrdered() {
			start := x.Start
			if start < 1 {
				start = 1
			}
			b.nums = append(b.nums, start)
			c.numID = len(b.nums) + 1
		} else {
			c.numID = 1
		}
		for it := x.FirstChild(); it != nil; it = it.NextSibling() {
			ic := c
			ic.item, ic.bullet = true, true
			for k := it.FirstChild(); k != nil; k = k.NextSibling() {
				b.block(k, ic)
				if _, isList := k.(*ast.List); !isList {
					ic.bullet = false
				}
			}
		}
	case *ast.FencedCodeBlock, *ast.CodeBlock:
		lines := n.Lines()
		var out []string
		for i := 0; i < lines.Len(); i++ {
			seg := lines.At(i)
			out = append(out, strings.TrimRight(string(seg.Value(b.src)), "\r\n"))
		}
		if len(out) == 0 {
			out = []string{""}
		}
		ind := ""
		if c.quote > 0 {
			ind = fmt.Sprintf(`<w:ind w:left="%d"/>`, 720*c.quote)
		}
		for _, l := range out {
			fmt.Fprintf(&b.body, `<w:p><w:pPr><w:pStyle w:val="CodeBlock"/>%s</w:pPr>%s</w:p>`, ind, runText(l, runProps{code: true}))
		}
	case *ast.ThematicBreak:
		b.body.WriteString(`<w:p><w:pPr><w:pBdr><w:bottom w:val="single" w:sz="6" w:space="1" w:color="A0A0A0"/></w:pBdr></w:pPr></w:p>`)
	case *ast.HTMLBlock:
		lines := n.Lines()
		for i := 0; i < lines.Len(); i++ {
			seg := lines.At(i)
			l := strings.TrimRight(string(seg.Value(b.src)), "\r\n")
			if strings.TrimSpace(l) == "" {
				continue
			}
			fmt.Fprintf(&b.body, "<w:p>%s%s</w:p>", b.pPr("", c, ""), runText(l, runProps{}))
		}
	case *extast.Table:
		b.table(x)
	default:
		b.blocks(n, c)
	}
}

func (b *docxBuilder) table(t *extast.Table) {
	ncols := 0
	for r := t.FirstChild(); r != nil; r = r.NextSibling() {
		cnt := 0
		for c := r.FirstChild(); c != nil; c = c.NextSibling() {
			cnt++
		}
		ncols = max(ncols, cnt)
	}
	if ncols == 0 {
		return
	}
	const total = 9026
	b.body.WriteString(`<w:tbl><w:tblPr><w:tblStyle w:val="TableGrid"/><w:tblW w:w="5000" w:type="pct"/><w:tblBorders>`)
	for _, e := range []string{"top", "left", "bottom", "right", "insideH", "insideV"} {
		fmt.Fprintf(&b.body, `<w:%s w:val="single" w:sz="4" w:space="0" w:color="BFBFBF"/>`, e)
	}
	b.body.WriteString(`</w:tblBorders><w:tblLayout w:type="autofit"/><w:tblCellMar><w:left w:w="100" w:type="dxa"/><w:right w:w="100" w:type="dxa"/></w:tblCellMar></w:tblPr><w:tblGrid>`)
	for i := 0; i < ncols; i++ {
		fmt.Fprintf(&b.body, `<w:gridCol w:w="%d"/>`, total/ncols)
	}
	b.body.WriteString(`</w:tblGrid>`)
	for r := t.FirstChild(); r != nil; r = r.NextSibling() {
		_, header := r.(*extast.TableHeader)
		b.body.WriteString(`<w:tr>`)
		if header {
			b.body.WriteString(`<w:trPr><w:tblHeader/></w:trPr>`)
		}
		cells := 0
		for c := r.FirstChild(); c != nil; c = c.NextSibling() {
			cells++
			jc := ""
			if tc, ok := c.(*extast.TableCell); ok {
				switch tc.Alignment {
				case extast.AlignCenter:
					jc = `<w:jc w:val="center"/>`
				case extast.AlignRight:
					jc = `<w:jc w:val="right"/>`
				}
			}
			shd := ""
			if header {
				shd = `<w:shd w:val="clear" w:color="auto" w:fill="EDEDED"/>`
			}
			rp := runProps{bold: header}
			fmt.Fprintf(&b.body, `<w:tc><w:tcPr><w:tcW w:w="%d" w:type="dxa"/>%s</w:tcPr><w:p><w:pPr><w:spacing w:before="40" w:after="40"/>%s</w:pPr>%s</w:p></w:tc>`,
				total/ncols, shd, jc, b.inlines(c, rp))
		}
		for ; cells < ncols; cells++ {
			fmt.Fprintf(&b.body, `<w:tc><w:tcPr><w:tcW w:w="%d" w:type="dxa"/></w:tcPr><w:p/></w:tc>`, total/ncols)
		}
		b.body.WriteString(`</w:tr>`)
	}
	b.body.WriteString(`</w:tbl><w:p/>`)
}

// --- inlines ---

func rPr(p runProps) string {
	if p == (runProps{}) {
		return ""
	}
	var s strings.Builder
	s.WriteString("<w:rPr>")
	if p.link {
		s.WriteString(`<w:rStyle w:val="Hyperlink"/>`)
	}
	if p.code {
		s.WriteString(`<w:rFonts w:ascii="Consolas" w:hAnsi="Consolas" w:eastAsia="等线" w:cs="Consolas"/>`)
	}
	if p.bold {
		s.WriteString(`<w:b/><w:bCs/>`)
	}
	if p.italic {
		s.WriteString(`<w:i/><w:iCs/>`)
	}
	if p.strike {
		s.WriteString(`<w:strike/>`)
	}
	if p.code {
		s.WriteString(`<w:sz w:val="20"/><w:shd w:val="clear" w:color="auto" w:fill="F0F0F0"/>`)
	}
	s.WriteString("</w:rPr>")
	return s.String()
}

// runText emits runs for text, turning tabs and newlines into <w:tab/> and <w:br/>.
func runText(s string, p runProps) string {
	if s == "" {
		return ""
	}
	var out strings.Builder
	pr := rPr(p)
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			fmt.Fprintf(&out, `<w:r>%s<w:t xml:space="preserve">%s</w:t></w:r>`, pr, svgEsc(cur.String()))
			cur.Reset()
		}
	}
	for _, r := range s {
		switch r {
		case '\t':
			flush()
			fmt.Fprintf(&out, `<w:r>%s<w:tab/></w:r>`, pr)
		case '\n':
			flush()
			fmt.Fprintf(&out, `<w:r>%s<w:br/></w:r>`, pr)
		case '\r':
		default:
			cur.WriteRune(r)
		}
	}
	flush()
	return out.String()
}

func isCJK(r rune) bool {
	return (r >= 0x2E80 && r <= 0x9FFF) || (r >= 0xF900 && r <= 0xFAFF) || (r >= 0xFF00 && r <= 0xFFEF) || (r >= 0x3000 && r <= 0x303F) || (r >= 0x20000 && r <= 0x2FA1F)
}

func (b *docxBuilder) inlines(n ast.Node, p runProps) string {
	var out strings.Builder
	for k := n.FirstChild(); k != nil; k = k.NextSibling() {
		switch x := k.(type) {
		case *ast.Text:
			out.WriteString(runText(string(x.Segment.Value(b.src)), p))
			switch {
			case x.HardLineBreak():
				out.WriteString(runText("\n", p))
			case x.SoftLineBreak():
				// no space between two CJK lines
				var last rune
				if v := x.Segment.Value(b.src); len(v) > 0 {
					rs := []rune(string(v))
					last = rs[len(rs)-1]
				}
				next := rune(0)
				if nt, ok := k.NextSibling().(*ast.Text); ok {
					if v := []rune(string(nt.Segment.Value(b.src))); len(v) > 0 {
						next = v[0]
					}
				}
				if !(isCJK(last) && isCJK(next)) {
					out.WriteString(runText(" ", p))
				}
			}
		case *ast.String:
			out.WriteString(runText(string(x.Value), p))
		case *ast.CodeSpan:
			q := p
			q.code = true
			var sb strings.Builder
			for c := x.FirstChild(); c != nil; c = c.NextSibling() {
				if t, ok := c.(*ast.Text); ok {
					sb.Write(t.Segment.Value(b.src))
				}
			}
			out.WriteString(runText(strings.ReplaceAll(sb.String(), "\n", " "), q))
		case *ast.Emphasis:
			q := p
			if x.Level >= 2 {
				q.bold = true
			} else {
				q.italic = true
			}
			out.WriteString(b.inlines(x, q))
		case *extast.Strikethrough:
			q := p
			q.strike = true
			out.WriteString(b.inlines(x, q))
		case *ast.Link:
			out.WriteString(b.link(string(x.Destination), func(q runProps) string { return b.inlines(x, q) }, p))
		case *ast.AutoLink:
			u := string(x.URL(b.src))
			label := string(x.Label(b.src))
			if x.AutoLinkType == ast.AutoLinkEmail && !strings.HasPrefix(u, "mailto:") {
				u = "mailto:" + u
			}
			out.WriteString(b.link(u, func(q runProps) string { return runText(label, q) }, p))
		case *ast.Image:
			var alt strings.Builder
			for c := x.FirstChild(); c != nil; c = c.NextSibling() {
				if t, ok := c.(*ast.Text); ok {
					alt.Write(t.Segment.Value(b.src))
				}
			}
			out.WriteString(b.image(string(x.Destination), alt.String(), p))
		case *ast.RawHTML:
			var sb strings.Builder
			for i := 0; i < x.Segments.Len(); i++ {
				seg := x.Segments.At(i)
				sb.Write(seg.Value(b.src))
			}
			tag := strings.ToLower(strings.ReplaceAll(sb.String(), " ", ""))
			if tag == "<br>" || tag == "<br/>" {
				out.WriteString(runText("\n", p))
			} else {
				out.WriteString(runText(sb.String(), p))
			}
		case *extast.TaskCheckBox:
			if x.IsChecked {
				out.WriteString(runText("☑ ", p))
			} else {
				out.WriteString(runText("☐ ", p))
			}
		default:
			out.WriteString(b.inlines(k, p))
		}
	}
	return out.String()
}

func (b *docxBuilder) link(dest string, content func(runProps) string, p runProps) string {
	low := strings.ToLower(dest)
	if !(strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "https://") || strings.HasPrefix(low, "mailto:")) {
		return content(p)
	}
	id := b.relID()
	b.rels = append(b.rels, docxRel{id: id, typ: "http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink", target: dest, external: true})
	q := p
	q.link = true
	return fmt.Sprintf(`<w:hyperlink r:id="%s" w:history="1">%s</w:hyperlink>`, id, content(q))
}

func (b *docxBuilder) image(dest, alt string, p runProps) string {
	fallback := func() string {
		b.stats.MissingImages++
		if alt == "" {
			alt = dest
		}
		return runText("["+alt+"]", p)
	}
	low := strings.ToLower(dest)
	if strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "https://") || strings.HasPrefix(low, "data:") {
		return fallback()
	}
	if u, err := url.PathUnescape(dest); err == nil {
		dest = u
	}
	dest = strings.TrimPrefix(dest, "file://")
	full := dest
	if !filepath.IsAbs(full) {
		full = filepath.Join(b.baseDir, filepath.FromSlash(dest))
	}
	id, ok := b.byPath[full]
	if !ok {
		data, w, h, ext, err := loadDocxImage(full)
		if err != nil {
			return fallback()
		}
		name := fmt.Sprintf("image%d.%s", len(b.media)+1, ext)
		b.media = append(b.media, docxMedia{name: name, data: data})
		id = b.relID()
		b.rels = append(b.rels, docxRel{id: id, typ: "http://schemas.openxmlformats.org/officeDocument/2006/relationships/image", target: "media/" + name})
		b.byPath[full] = id
		b.imgSize[id] = [2]int{w, h}
	}
	sz := b.imgSize[id]
	cx, cy := int64(sz[0])*9525, int64(sz[1])*9525
	if cx > maxImageEMU {
		cy = cy * maxImageEMU / cx
		cx = maxImageEMU
	}
	if cy > maxImageH {
		cx = cx * maxImageH / cy
		cy = maxImageH
	}
	if cx < 1 || cy < 1 {
		return fallback()
	}
	b.stats.Images++
	b.docPrID++
	return fmt.Sprintf(`<w:r><w:drawing><wp:inline distT="0" distB="0" distL="0" distR="0"><wp:extent cx="%d" cy="%d"/><wp:docPr id="%d" name="Picture %d" descr="%s"/>`+
		`<wp:cNvGraphicFramePr><a:graphicFrameLocks noChangeAspect="1"/></wp:cNvGraphicFramePr><a:graphic><a:graphicData uri="%s"><pic:pic><pic:nvPicPr><pic:cNvPr id="%d" name="%s"/><pic:cNvPicPr/></pic:nvPicPr>`+
		`<pic:blipFill><a:blip r:embed="%s"/><a:stretch><a:fillRect/></a:stretch></pic:blipFill><pic:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="%d" cy="%d"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></pic:spPr></pic:pic></a:graphicData></a:graphic></wp:inline></w:drawing></w:r>`,
		cx, cy, b.docPrID, b.docPrID, attrEsc(alt), nsPic, b.docPrID, attrEsc(filepath.Base(full)), id, cx, cy)
}

// loadDocxImage returns PNG or JPEG bytes (other formats are converted to PNG) and the pixel size.
func loadDocxImage(path string) ([]byte, int, int, string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, 0, 0, "", err
	}
	if cfg, format, err := image.DecodeConfig(bytes.NewReader(data)); err == nil && (format == "png" || format == "jpeg") {
		ext := format
		return data, cfg.Width, cfg.Height, ext, nil
	}
	img, _, err := imageio.Decode(path)
	if err != nil {
		return nil, 0, 0, "", err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, 0, 0, "", err
	}
	bd := img.Bounds()
	return buf.Bytes(), bd.Dx(), bd.Dy(), "png", nil
}

// --- numbering and styles ---

func (b *docxBuilder) numberingXML() string {
	var s strings.Builder
	s.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><w:numbering xmlns:w="` + nsW + `">`)
	bullets := []string{"•", "◦", "▪"}
	s.WriteString(`<w:abstractNum w:abstractNumId="0"><w:multiLevelType w:val="hybridMultilevel"/>`)
	for i := 0; i < 9; i++ {
		fmt.Fprintf(&s, `<w:lvl w:ilvl="%d"><w:start w:val="1"/><w:numFmt w:val="bullet"/><w:lvlText w:val="%s"/><w:lvlJc w:val="left"/><w:pPr><w:ind w:left="%d" w:hanging="360"/></w:pPr></w:lvl>`, i, bullets[i%3], 720*(i+1)-0)
	}
	s.WriteString(`</w:abstractNum><w:abstractNum w:abstractNumId="1"><w:multiLevelType w:val="hybridMultilevel"/>`)
	fmts := []string{"decimal", "lowerLetter", "lowerRoman"}
	for i := 0; i < 9; i++ {
		fmt.Fprintf(&s, `<w:lvl w:ilvl="%d"><w:start w:val="1"/><w:numFmt w:val="%s"/><w:lvlText w:val="%%%d."/><w:lvlJc w:val="left"/><w:pPr><w:ind w:left="%d" w:hanging="360"/></w:pPr></w:lvl>`, i, fmts[i%3], i+1, 720*(i+1))
	}
	s.WriteString(`</w:abstractNum><w:num w:numId="1"><w:abstractNumId w:val="0"/></w:num>`)
	for i, start := range b.nums {
		fmt.Fprintf(&s, `<w:num w:numId="%d"><w:abstractNumId w:val="1"/>`, i+2)
		for l := 0; l < 9; l++ {
			fmt.Fprintf(&s, `<w:lvlOverride w:ilvl="%d"><w:startOverride w:val="%d"/></w:lvlOverride>`, l, start)
		}
		s.WriteString(`</w:num>`)
	}
	s.WriteString(`</w:numbering>`)
	return s.String()
}

func headingStyle(n int, size int) string {
	return fmt.Sprintf(`<w:style w:type="paragraph" w:styleId="Heading%d"><w:name w:val="heading %d"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/><w:qFormat/><w:pPr><w:keepNext/><w:keepLines/><w:spacing w:before="%d" w:after="120"/><w:outlineLvl w:val="%d"/></w:pPr><w:rPr><w:b/><w:bCs/><w:color w:val="1F2937"/><w:sz w:val="%d"/><w:szCs w:val="%d"/></w:rPr></w:style>`,
		n, n, 360-n*30, n-1, size, size)
}

var docxStyles = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><w:styles xmlns:w="` + nsW + `">` +
	`<w:docDefaults><w:rPrDefault><w:rPr><w:rFonts w:ascii="Calibri" w:hAnsi="Calibri" w:eastAsia="等线" w:cs="Calibri"/><w:sz w:val="22"/><w:szCs w:val="22"/><w:lang w:val="en-US" w:eastAsia="zh-CN" w:bidi="ar-SA"/></w:rPr></w:rPrDefault>` +
	`<w:pPrDefault><w:pPr><w:spacing w:after="120" w:line="288" w:lineRule="auto"/></w:pPr></w:pPrDefault></w:docDefaults>` +
	`<w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/><w:qFormat/></w:style>` +
	`<w:style w:type="character" w:default="1" w:styleId="DefaultParagraphFont"><w:name w:val="Default Paragraph Font"/><w:uiPriority w:val="1"/><w:semiHidden/></w:style>` +
	headingStyle(1, 40) + headingStyle(2, 32) + headingStyle(3, 28) + headingStyle(4, 26) + headingStyle(5, 24) + headingStyle(6, 22) +
	`<w:style w:type="paragraph" w:styleId="Quote"><w:name w:val="Quote"/><w:basedOn w:val="Normal"/><w:qFormat/><w:pPr><w:pBdr><w:left w:val="single" w:sz="18" w:space="8" w:color="C0C7D0"/></w:pBdr><w:ind w:left="720"/></w:pPr><w:rPr><w:color w:val="595959"/></w:rPr></w:style>` +
	`<w:style w:type="paragraph" w:styleId="CodeBlock"><w:name w:val="Code Block"/><w:basedOn w:val="Normal"/><w:qFormat/><w:pPr><w:shd w:val="clear" w:color="auto" w:fill="F5F5F5"/><w:spacing w:after="0" w:line="240" w:lineRule="auto"/><w:ind w:left="120" w:right="120"/></w:pPr><w:rPr><w:rFonts w:ascii="Consolas" w:hAnsi="Consolas" w:eastAsia="等线" w:cs="Consolas"/><w:sz w:val="19"/><w:szCs w:val="19"/></w:rPr></w:style>` +
	`<w:style w:type="character" w:styleId="Hyperlink"><w:name w:val="Hyperlink"/><w:rPr><w:color w:val="0563C1"/><w:u w:val="single"/></w:rPr></w:style>` +
	`<w:style w:type="table" w:default="1" w:styleId="TableNormal"><w:name w:val="Normal Table"/><w:semiHidden/><w:tblPr><w:tblInd w:w="0" w:type="dxa"/><w:tblCellMar><w:top w:w="0" w:type="dxa"/><w:left w:w="108" w:type="dxa"/><w:bottom w:w="0" w:type="dxa"/><w:right w:w="108" w:type="dxa"/></w:tblCellMar></w:tblPr></w:style>` +
	`<w:style w:type="table" w:styleId="TableGrid"><w:name w:val="Table Grid"/><w:basedOn w:val="TableNormal"/></w:style>` +
	`</w:styles>`
