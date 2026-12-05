package officetools

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"math"
	"path"
	"sort"
	"strconv"
	"strings"
)

// xnode is a namespace-free XML element tree (OFD files use prefixes like ofd:Page).
type xnode struct {
	Name string
	Attr map[string]string
	Text string
	Kids []*xnode
}

func (n *xnode) child(name string) *xnode {
	for _, k := range n.Kids {
		if k.Name == name {
			return k
		}
	}
	return nil
}

func (n *xnode) children(name string) []*xnode {
	var out []*xnode
	for _, k := range n.Kids {
		if k.Name == name {
			out = append(out, k)
		}
	}
	return out
}

func (n *xnode) text() string { return strings.TrimSpace(n.Text) }

func parseXML(b []byte) (*xnode, error) {
	dec := xml.NewDecoder(bytes.NewReader(b))
	dec.Strict = false
	dec.CharsetReader = func(_ string, in io.Reader) (io.Reader, error) { return in, nil }
	var stack []*xnode
	var root *xnode
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			if root != nil {
				break // keep what was parsed from a slightly broken file
			}
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			n := &xnode{Name: t.Name.Local, Attr: map[string]string{}}
			for _, a := range t.Attr {
				n.Attr[a.Name.Local] = a.Value
			}
			if len(stack) > 0 {
				p := stack[len(stack)-1]
				p.Kids = append(p.Kids, n)
			} else if root == nil {
				root = n
			}
			stack = append(stack, n)
		case xml.EndElement:
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		case xml.CharData:
			if len(stack) > 0 {
				stack[len(stack)-1].Text += string(t)
			}
		}
	}
	if root == nil {
		return nil, errors.New("empty XML")
	}
	return root, nil
}

type ofdPageRef struct {
	id  string
	loc string
	box [4]float64
}

type ofdStamp struct {
	pageID   string
	boundary [4]float64
	png      []byte
	nested   *ofdDoc
}

type ofdDoc struct {
	zr        *zip.Reader
	files     map[string]*zip.File
	root      string // directory of Document.xml
	pages     []ofdPageRef
	box       [4]float64
	fonts     map[string][2]string // id → name, family
	media     map[string]string    // id → path inside the package
	templates map[string]string    // id → page content path
	tplZ      map[string]string
	stamps    []ofdStamp
	warnings  map[string]bool
	depth     int
}

const ofdMaxEntry = 64 << 20

func (d *ofdDoc) read(name string) ([]byte, error) {
	name = strings.TrimPrefix(path.Clean("/"+name), "/")
	f := d.files[name]
	if f == nil {
		// case-insensitive fallback
		for k, v := range d.files {
			if strings.EqualFold(k, name) {
				f = v
				break
			}
		}
	}
	if f == nil {
		return nil, fmt.Errorf("%s not found in package", name)
	}
	if f.UncompressedSize64 > ofdMaxEntry {
		return nil, fmt.Errorf("%s is too large", name)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(io.LimitReader(rc, ofdMaxEntry))
}

func resolveLoc(base, loc string) string {
	loc = strings.TrimSpace(loc)
	if strings.HasPrefix(loc, "/") {
		return strings.TrimPrefix(path.Clean(loc), "/")
	}
	return strings.TrimPrefix(path.Clean(path.Join(base, loc)), "/")
}

func parseBox(s string) [4]float64 {
	f := strings.Fields(s)
	var b [4]float64
	if len(f) >= 4 {
		for i := 0; i < 4; i++ {
			b[i], _ = strconv.ParseFloat(f[i], 64)
		}
	}
	return b
}

// openOFD parses the package structure (page list, resources, stamps). Pages render lazily.
func openOFD(data []byte) (*ofdDoc, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, errors.New("not a valid OFD file (not a zip package)")
	}
	d := &ofdDoc{zr: zr, files: map[string]*zip.File{}, fonts: map[string][2]string{}, media: map[string]string{},
		templates: map[string]string{}, tplZ: map[string]string{}, warnings: map[string]bool{}}
	for _, f := range zr.File {
		d.files[strings.TrimPrefix(f.Name, "/")] = f
	}
	ob, err := d.read("OFD.xml")
	if err != nil {
		return nil, errors.New("OFD.xml not found: not an OFD package")
	}
	ofd, err := parseXML(ob)
	if err != nil {
		return nil, err
	}
	body := ofd.child("DocBody")
	if body == nil {
		return nil, errors.New("OFD.xml has no DocBody")
	}
	rootLoc := ""
	if r := body.child("DocRoot"); r != nil {
		rootLoc = r.text()
	}
	if rootLoc == "" {
		return nil, errors.New("OFD.xml has no DocRoot")
	}
	docPath := resolveLoc("", rootLoc)
	d.root = path.Dir(docPath)
	db, err := d.read(docPath)
	if err != nil {
		return nil, err
	}
	doc, err := parseXML(db)
	if err != nil {
		return nil, err
	}
	cd := doc.child("CommonData")
	if cd != nil {
		if pa := cd.child("PageArea"); pa != nil {
			if pb := pa.child("PhysicalBox"); pb != nil {
				d.box = parseBox(pb.text())
			}
		}
		for _, tag := range []string{"PublicRes", "DocumentRes"} {
			for _, r := range cd.children(tag) {
				d.loadRes(resolveLoc(d.root, r.text()))
			}
		}
		for _, tp := range cd.children("TemplatePage") {
			d.templates[tp.Attr["ID"]] = resolveLoc(d.root, tp.Attr["BaseLoc"])
			d.tplZ[tp.Attr["ID"]] = tp.Attr["ZOrder"]
		}
	}
	if d.box[2] <= 0 || d.box[3] <= 0 {
		d.box = [4]float64{0, 0, 210, 297}
	}
	if pages := doc.child("Pages"); pages != nil {
		for _, p := range pages.children("Page") {
			d.pages = append(d.pages, ofdPageRef{id: p.Attr["ID"], loc: resolveLoc(d.root, p.Attr["BaseLoc"])})
		}
	}
	if len(d.pages) == 0 {
		return nil, errors.New("the document has no pages")
	}
	if sg := body.child("Signatures"); sg != nil && sg.text() != "" {
		d.loadStamps(resolveLoc("", sg.text()))
	} else if _, ok := d.files[path.Join(d.root, "Signs/Signatures.xml")]; ok {
		d.loadStamps(path.Join(d.root, "Signs/Signatures.xml"))
	}
	return d, nil
}

func (d *ofdDoc) loadRes(loc string) {
	b, err := d.read(loc)
	if err != nil {
		return
	}
	res, err := parseXML(b)
	if err != nil {
		return
	}
	base := path.Join(path.Dir(loc), res.Attr["BaseLoc"])
	if fs := res.child("Fonts"); fs != nil {
		for _, f := range fs.children("Font") {
			d.fonts[f.Attr["ID"]] = [2]string{f.Attr["FontName"], f.Attr["FamilyName"]}
		}
	}
	if ms := res.child("MultiMedias"); ms != nil {
		for _, m := range ms.children("MultiMedia") {
			mf := m.child("MediaFile")
			if mf == nil {
				continue
			}
			name := mf.text()
			cands := []string{resolveLoc(base, name), resolveLoc(path.Dir(loc), name), resolveLoc(d.root, "Res/"+name), resolveLoc(d.root, name)}
			for _, c := range cands {
				if _, ok := d.files[c]; ok {
					d.media[m.Attr["ID"]] = c
					break
				}
			}
		}
	}
}

func (d *ofdDoc) loadStamps(loc string) {
	b, err := d.read(loc)
	if err != nil {
		return
	}
	root, err := parseXML(b)
	if err != nil {
		return
	}
	for _, sg := range root.children("Signature") {
		sigPath := resolveLoc(path.Dir(loc), sg.Attr["BaseLoc"])
		sb, err := d.read(sigPath)
		if err != nil {
			continue
		}
		sig, err := parseXML(sb)
		if err != nil {
			continue
		}
		var dat []byte
		if sv := sig.child("SignedValue"); sv != nil {
			dat, _ = d.read(resolveLoc(path.Dir(sigPath), sv.text()))
		}
		si := sig.child("SignedInfo")
		if si == nil {
			continue
		}
		for _, sa := range si.children("StampAnnot") {
			st := ofdStamp{pageID: sa.Attr["PageRef"], boundary: parseBox(sa.Attr["Boundary"])}
			st.png = extractPNG(dat)
			if st.png == nil && d.depth < 2 {
				if i := bytes.Index(dat, []byte("PK\x03\x04")); i >= 0 {
					if nd, err := openOFD(dat[i:]); err == nil {
						nd.depth = d.depth + 1
						st.nested = nd
					}
				}
			}
			if st.png != nil || st.nested != nil {
				d.stamps = append(d.stamps, st)
			}
		}
	}
}

var pngMagic = []byte("\x89PNG\r\n\x1a\n")

func extractPNG(b []byte) []byte {
	i := bytes.Index(b, pngMagic)
	if i < 0 {
		return nil
	}
	b = b[i:]
	j := bytes.Index(b, []byte("IEND"))
	if j < 0 || j+8 > len(b) {
		return nil
	}
	return b[:j+8]
}

// pageSize returns the page's width and height in millimetres.
func (d *ofdDoc) pageSize(i int) (float64, float64, *xnode, error) {
	if i < 0 || i >= len(d.pages) {
		return 0, 0, nil, errors.New("page out of range")
	}
	b, err := d.read(d.pages[i].loc)
	if err != nil {
		return 0, 0, nil, err
	}
	pg, err := parseXML(b)
	if err != nil {
		return 0, 0, nil, err
	}
	box := d.box
	if a := pg.child("Area"); a != nil {
		if pb := a.child("PhysicalBox"); pb != nil {
			if bb := parseBox(pb.text()); bb[2] > 0 && bb[3] > 0 {
				box = bb
			}
		}
	}
	return box[2], box[3], pg, nil
}

// --- SVG rendering ---

func num(v float64) string {
	s := strconv.FormatFloat(v, 'f', 4, 64)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	if s == "" || s == "-0" {
		return "0"
	}
	return s
}

func floats(s string) []float64 {
	var out []float64
	for _, f := range strings.Fields(strings.ReplaceAll(s, ",", " ")) {
		v, err := strconv.ParseFloat(f, 64)
		if err != nil {
			return nil
		}
		out = append(out, v)
	}
	return out
}

func svgEsc(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '&':
			b.WriteString("&amp;")
		case r == '<':
			b.WriteString("&lt;")
		case r == '>':
			b.WriteString("&gt;")
		case r < 0x20 && r != '\t' && r != '\n' && r != '\r', r == 0xFFFE, r == 0xFFFF, r >= 0xD800 && r <= 0xDFFF:
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func attrEsc(s string) string {
	return strings.NewReplacer(`"`, "&quot;", "'", "&apos;").Replace(svgEsc(s))
}

// colorOf reads a Color element's Value ("r g b", gray, or "c m y k") into an SVG color.
func colorOf(n *xnode, def string) string {
	if n == nil {
		return def
	}
	v := strings.TrimSpace(n.Attr["Value"])
	if v == "" {
		return def
	}
	if strings.HasPrefix(v, "#") {
		h := strings.Fields(v)
		if len(h) >= 3 {
			var c [3]int
			for i := 0; i < 3; i++ {
				x, _ := strconv.ParseInt(strings.TrimPrefix(h[i], "#"), 16, 32)
				c[i] = int(x)
			}
			return fmt.Sprintf("rgb(%d,%d,%d)", c[0], c[1], c[2])
		}
		return v
	}
	f := floats(v)
	clamp := func(x float64) int { return int(math.Max(0, math.Min(255, math.Round(x)))) }
	switch len(f) {
	case 1:
		return fmt.Sprintf("rgb(%d,%d,%d)", clamp(f[0]), clamp(f[0]), clamp(f[0]))
	case 3:
		return fmt.Sprintf("rgb(%d,%d,%d)", clamp(f[0]), clamp(f[1]), clamp(f[2]))
	case 4:
		mx := 255.0
		if f[0] <= 1 && f[1] <= 1 && f[2] <= 1 && f[3] <= 1 {
			mx = 1
		}
		k := 1 - f[3]/mx
		return fmt.Sprintf("rgb(%d,%d,%d)", clamp(255*(1-f[0]/mx)*k), clamp(255*(1-f[1]/mx)*k), clamp(255*(1-f[2]/mx)*k))
	}
	return def
}

func objTransform(n *xnode) string {
	b := parseBox(n.Attr["Boundary"])
	tf := ""
	if b[0] != 0 || b[1] != 0 {
		tf = fmt.Sprintf("translate(%s %s)", num(b[0]), num(b[1]))
	}
	if c := floats(n.Attr["CTM"]); len(c) == 6 {
		tf += fmt.Sprintf(" matrix(%s %s %s %s %s %s)", num(c[0]), num(c[1]), num(c[2]), num(c[3]), num(c[4]), num(c[5]))
	}
	return strings.TrimSpace(tf)
}

// deltaList expands "g 3 1.5 2 2" style lists into n-1 offsets.
func deltaList(s string) []float64 {
	toks := strings.Fields(s)
	var out []float64
	for i := 0; i < len(toks); i++ {
		if toks[i] == "g" && i+2 < len(toks) {
			cnt, _ := strconv.Atoi(toks[i+1])
			v, _ := strconv.ParseFloat(toks[i+2], 64)
			for k := 0; k < cnt && k < 100000; k++ {
				out = append(out, v)
			}
			i += 2
			continue
		}
		v, err := strconv.ParseFloat(toks[i], 64)
		if err != nil {
			continue
		}
		out = append(out, v)
	}
	return out
}

func positions(start float64, delta []float64, n int) []float64 {
	out := make([]float64, n)
	x := start
	for i := 0; i < n; i++ {
		out[i] = x
		if len(delta) > 0 {
			k := i
			if k >= len(delta) {
				k = len(delta) - 1
			}
			x += delta[k]
		}
	}
	return out
}

func joinNums(v []float64) string {
	s := make([]string, len(v))
	for i, x := range v {
		s[i] = num(x)
	}
	return strings.Join(s, " ")
}

var fallbackFonts = `'Songti SC','STSong','SimSun','Noto Serif CJK SC','Microsoft YaHei',serif`

func (d *ofdDoc) fontFamily(id string) string {
	var parts []string
	if f, ok := d.fonts[id]; ok {
		for _, n := range f {
			if n != "" {
				parts = append(parts, "'"+strings.ReplaceAll(attrEsc(n), "'", "")+"'")
			}
		}
	}
	parts = append(parts, fallbackFonts)
	return strings.Join(parts, ",")
}

// ofdText is one text run with its page position (used by the invoice reader).
type ofdText struct {
	X, Y float64
	Text string
}

func (d *ofdDoc) renderObjects(b *strings.Builder, nodes []*xnode, texts *[]ofdText) {
	for _, n := range nodes {
		if n.Attr["Visible"] == "false" {
			continue
		}
		switch n.Name {
		case "Layer", "PageBlock":
			d.renderObjects(b, n.Kids, texts)
		case "TextObject":
			d.renderText(b, n, texts)
		case "PathObject":
			if b != nil {
				d.renderPath(b, n)
			}
		case "ImageObject":
			if b != nil {
				d.renderImage(b, n)
			}
		}
	}
}

func opacityAttr(n *xnode) string {
	if a := n.Attr["Alpha"]; a != "" {
		if v, err := strconv.ParseFloat(a, 64); err == nil && v >= 0 && v < 255 {
			return fmt.Sprintf(` opacity="%s"`, num(v/255))
		}
	}
	return ""
}

func (d *ofdDoc) renderText(b *strings.Builder, n *xnode, texts *[]ofdText) {
	size, _ := strconv.ParseFloat(n.Attr["Size"], 64)
	if size <= 0 {
		size = 3.5
	}
	bd := parseBox(n.Attr["Boundary"])
	fill := colorOf(n.child("FillColor"), "rgb(0,0,0)")
	weight, _ := strconv.Atoi(n.Attr["Weight"])
	for _, tc := range n.children("TextCode") {
		raw := tc.Text
		if strings.TrimSpace(raw) == "" {
			continue
		}
		runes := []rune(raw)
		x, _ := strconv.ParseFloat(tc.Attr["X"], 64)
		y, _ := strconv.ParseFloat(tc.Attr["Y"], 64)
		if texts != nil {
			*texts = append(*texts, ofdText{X: bd[0] + x, Y: bd[1] + y, Text: raw})
		}
		if b == nil {
			continue
		}
		var attrs strings.Builder
		fmt.Fprintf(&attrs, `font-size="%s" font-family="%s" fill="%s"`, num(size), d.fontFamily(n.Attr["Font"]), fill)
		if weight >= 600 {
			attrs.WriteString(` font-weight="bold"`)
		}
		if n.Attr["Italic"] == "true" {
			attrs.WriteString(` font-style="italic"`)
		}
		xs := tc.Attr["DeltaX"]
		ys := tc.Attr["DeltaY"]
		xAttr := num(x)
		if xs != "" {
			xAttr = joinNums(positions(x, deltaList(xs), len(runes)))
		}
		yAttr := num(y)
		if ys != "" {
			yAttr = joinNums(positions(y, deltaList(ys), len(runes)))
		}
		tf := objTransform(n)
		fmt.Fprintf(b, `<text xml:space="preserve" x="%s" y="%s" %s%s`, xAttr, yAttr, attrs.String(), opacityAttr(n))
		if tf != "" {
			fmt.Fprintf(b, ` transform="%s"`, tf)
		}
		fmt.Fprintf(b, ">%s</text>\n", svgEsc(raw))
	}
}

func abbrevToSVG(data string) string {
	toks := strings.Fields(data)
	var out strings.Builder
	need := map[string]int{"S": 2, "M": 2, "L": 2, "Q": 4, "B": 6, "A": 7}
	for i := 0; i < len(toks); {
		c := toks[i]
		i++
		if c == "C" {
			out.WriteString("Z ")
			continue
		}
		n, ok := need[c]
		if !ok || i+n > len(toks) {
			continue
		}
		args := toks[i : i+n]
		i += n
		switch c {
		case "S", "M":
			out.WriteString("M " + strings.Join(args, " ") + " ")
		case "L":
			out.WriteString("L " + strings.Join(args, " ") + " ")
		case "Q":
			out.WriteString("Q " + strings.Join(args, " ") + " ")
		case "B":
			out.WriteString("C " + strings.Join(args, " ") + " ")
		case "A":
			flag := func(s string) string {
				if s == "true" || s == "1" {
					return "1"
				}
				return "0"
			}
			// OFD: rx ry angle large sweep x y; SVG sweep direction matches
			out.WriteString(fmt.Sprintf("A %s %s %s %s %s %s %s ", args[0], args[1], args[2], flag(args[3]), flag(args[4]), args[5], args[6]))
		}
	}
	return strings.TrimSpace(out.String())
}

func (d *ofdDoc) renderPath(b *strings.Builder, n *xnode) {
	ad := n.child("AbbreviatedData")
	if ad == nil {
		return
	}
	dstr := abbrevToSVG(ad.text())
	if dstr == "" {
		return
	}
	fillOn := n.Attr["Fill"] == "true"
	strokeOn := n.Attr["Stroke"] != "false"
	lw := 0.353
	if v, err := strconv.ParseFloat(n.Attr["LineWidth"], 64); err == nil && v > 0 {
		lw = v
	}
	fill, stroke := "none", "none"
	if fillOn {
		fill = colorOf(n.child("FillColor"), "rgb(0,0,0)")
	}
	if strokeOn {
		stroke = colorOf(n.child("StrokeColor"), "rgb(0,0,0)")
	}
	fmt.Fprintf(b, `<path d="%s" fill="%s" stroke="%s" stroke-width="%s"`, dstr, fill, stroke, num(lw))
	if strings.EqualFold(n.Attr["Rule"], "Even-Odd") {
		b.WriteString(` fill-rule="evenodd"`)
	}
	if dp := floats(n.Attr["DashPattern"]); len(dp) > 0 {
		fmt.Fprintf(b, ` stroke-dasharray="%s"`, joinNums(dp))
		if off, err := strconv.ParseFloat(n.Attr["DashOffset"], 64); err == nil && off != 0 {
			fmt.Fprintf(b, ` stroke-dashoffset="%s"`, num(off))
		}
	}
	switch n.Attr["Cap"] {
	case "Round":
		b.WriteString(` stroke-linecap="round"`)
	case "Square":
		b.WriteString(` stroke-linecap="square"`)
	}
	switch n.Attr["Join"] {
	case "Round":
		b.WriteString(` stroke-linejoin="round"`)
	case "Bevel":
		b.WriteString(` stroke-linejoin="bevel"`)
	}
	b.WriteString(opacityAttr(n))
	if tf := objTransform(n); tf != "" {
		fmt.Fprintf(b, ` transform="%s"`, tf)
	}
	b.WriteString("/>\n")
}

func imageDataURI(data []byte) (string, bool) {
	switch {
	case bytes.HasPrefix(data, pngMagic):
		return "data:image/png;base64," + base64.StdEncoding.EncodeToString(data), true
	case bytes.HasPrefix(data, []byte{0xFF, 0xD8}):
		return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(data), true
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return "", false
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return "", false
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()), true
}

func (d *ofdDoc) renderImage(b *strings.Builder, n *xnode) {
	loc, ok := d.media[n.Attr["ResourceID"]]
	if !ok {
		d.warnings["image"] = true
		return
	}
	data, err := d.read(loc)
	if err != nil {
		d.warnings["image"] = true
		return
	}
	uri, ok := imageDataURI(data)
	if !ok {
		d.warnings["image"] = true
		return
	}
	tf := ""
	bd := parseBox(n.Attr["Boundary"])
	if c := floats(n.Attr["CTM"]); len(c) == 6 {
		tf = objTransform(n)
	} else {
		tf = fmt.Sprintf("translate(%s %s) matrix(%s 0 0 %s 0 0)", num(bd[0]), num(bd[1]), num(bd[2]), num(bd[3]))
	}
	fmt.Fprintf(b, `<image width="1" height="1" preserveAspectRatio="none" href="%s" transform="%s"%s/>`+"\n", uri, tf, opacityAttr(n))
}

// pageBody renders one page (templates, content, stamps) as SVG elements in mm. texts, when
// not nil, also collects the text runs.
func (d *ofdDoc) pageBody(i int, b *strings.Builder, texts *[]ofdText) (float64, float64, error) {
	w, h, pg, err := d.pageSize(i)
	if err != nil {
		return 0, 0, err
	}
	var before, after []string
	for _, t := range pg.children("Template") {
		id := t.Attr["TemplateID"]
		if _, ok := d.templates[id]; !ok {
			continue
		}
		z := t.Attr["ZOrder"]
		if z == "" {
			z = d.tplZ[id]
		}
		if z == "Foreground" {
			after = append(after, id)
		} else {
			before = append(before, id)
		}
	}
	renderTpl := func(ids []string) {
		for _, id := range ids {
			tb, err := d.read(d.templates[id])
			if err != nil {
				continue
			}
			tp, err := parseXML(tb)
			if err != nil {
				continue
			}
			if c := tp.child("Content"); c != nil {
				d.renderObjects(b, c.Kids, texts)
			}
		}
	}
	renderTpl(before)
	if c := pg.child("Content"); c != nil {
		d.renderObjects(b, c.Kids, texts)
	}
	renderTpl(after)
	if b != nil {
		for _, st := range d.stamps {
			if st.pageID != d.pages[i].id {
				continue
			}
			bd := st.boundary
			switch {
			case st.png != nil:
				fmt.Fprintf(b, `<image href="data:image/png;base64,%s" x="%s" y="%s" width="%s" height="%s" preserveAspectRatio="none"/>`+"\n",
					base64.StdEncoding.EncodeToString(st.png), num(bd[0]), num(bd[1]), num(bd[2]), num(bd[3]))
			case st.nested != nil:
				var nb strings.Builder
				nw, nh, err := st.nested.pageBody(0, &nb, nil)
				if err == nil && nw > 0 && nh > 0 {
					fmt.Fprintf(b, `<g transform="translate(%s %s) scale(%s %s)">%s</g>`+"\n", num(bd[0]), num(bd[1]), num(bd[2]/nw), num(bd[3]/nh), nb.String())
				}
			}
		}
	}
	return w, h, nil
}

// pageSVG renders page i as a standalone SVG document (units: mm, 96 dpi pixel size).
func (d *ofdDoc) pageSVG(i int) (string, float64, float64, error) {
	var body strings.Builder
	w, h, err := d.pageBody(i, &body, nil)
	if err != nil {
		return "", 0, 0, err
	}
	pxW, pxH := w/25.4*96, h/25.4*96
	svg := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="%s" height="%s" viewBox="0 0 %s %s"><rect width="%s" height="%s" fill="#fff"/>`+"\n%s</svg>",
		num(pxW), num(pxH), num(w), num(h), num(w), num(h), body.String())
	return svg, w, h, nil
}

// textLines returns the text of every page grouped into lines (top to bottom, left to right).
func (d *ofdDoc) textLines() []string {
	var lines []string
	for i := range d.pages {
		var texts []ofdText
		if _, _, err := d.pageBody(i, nil, &texts); err != nil {
			continue
		}
		sort.SliceStable(texts, func(a, b int) bool { return texts[a].Y < texts[b].Y })
		var cur []ofdText
		flush := func() {
			if len(cur) == 0 {
				return
			}
			sort.SliceStable(cur, func(a, b int) bool { return cur[a].X < cur[b].X })
			parts := make([]string, len(cur))
			for k, t := range cur {
				parts[k] = strings.TrimSpace(t.Text)
			}
			lines = append(lines, strings.Join(parts, " "))
			cur = nil
		}
		var y float64
		for _, t := range texts {
			if len(cur) > 0 && math.Abs(t.Y-y) > 1.2 {
				flush()
			}
			if len(cur) == 0 {
				y = t.Y
			}
			cur = append(cur, t)
		}
		flush()
	}
	return lines
}
