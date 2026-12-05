package textextract

import (
	"bytes"
	"context"
	"encoding/xml"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
)

func init() {
	extractors[".docx"] = readDOCX
	extractors[".pptx"] = readPPTX
	extractors[".xlsx"] = readXLSX
	extractors[".odt"] = readODF
	extractors[".odp"] = readODF
}

// walkXML calls fn for every token of an XML part.
func walkXML(data []byte, fn func(tok xml.Token)) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = false
	for {
		tok, err := dec.Token()
		if err != nil {
			if err != io.EOF {
				// Broken XML: keep what was read so far.
			}
			return
		}
		fn(tok)
	}
}

// coreTitle reads dc:title from docProps/core.xml.
func coreTitle(a *archive) string {
	b, _ := a.read("docProps/core.xml")
	if b == nil {
		return ""
	}
	title, in := "", false
	walkXML(b, func(tok xml.Token) {
		switch t := tok.(type) {
		case xml.StartElement:
			in = t.Name.Local == "title"
		case xml.EndElement:
			in = false
		case xml.CharData:
			if in {
				title += string(t)
			}
		}
	})
	return strings.TrimSpace(title)
}

// wordText converts a WordprocessingML or DrawingML part into text: w:p / a:p
// are paragraphs, table cells are tab-separated, rows are lines.
func wordText(data []byte) string {
	var b bytes.Buffer
	inText := false
	walkXML(data, func(tok xml.Token) {
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "t":
				inText = true
			case "tab":
				b.WriteByte('\t')
			case "br", "cr":
				b.WriteByte('\n')
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inText = false
			case "p":
				b.WriteByte('\n')
			case "tc":
				// cell end: a tab unless a paragraph just ended the line
				if n := b.Len(); n > 0 && b.Bytes()[n-1] == '\n' {
					b.Truncate(n - 1)
				}
				b.WriteByte('\t')
			case "tr":
				for n := b.Len(); n > 0 && b.Bytes()[n-1] == '\t'; n = b.Len() {
					b.Truncate(n - 1)
				}
				b.WriteByte('\n')
			}
		case xml.CharData:
			if inText {
				b.Write(t)
			}
		}
	})
	return b.String()
}

func readDOCX(ctx context.Context, path string) (Doc, error) {
	a, err := openArchive(path)
	if err != nil {
		return Doc{}, err
	}
	defer a.Close()
	b, err := a.read("word/document.xml")
	if err != nil {
		return Doc{}, err
	}
	if b == nil {
		return Doc{}, errNotOffice
	}
	return Doc{Title: coreTitle(a), Text: tidy(wordText(b))}, nil
}

var errNotOffice = errString("not a valid Office document")

type errString string

func (e errString) Error() string { return string(e) }

var numRe = regexp.MustCompile(`(\d+)\.xml$`)

func sortedParts(a *archive, prefix string) []string {
	names := a.names(prefix, ".xml")
	num := func(s string) int {
		m := numRe.FindStringSubmatch(s)
		if m == nil {
			return 0
		}
		n, _ := strconv.Atoi(m[1])
		return n
	}
	sort.Slice(names, func(i, j int) bool { return num(names[i]) < num(names[j]) })
	return names
}

func readPPTX(ctx context.Context, path string) (Doc, error) {
	a, err := openArchive(path)
	if err != nil {
		return Doc{}, err
	}
	defer a.Close()
	slides := sortedParts(a, "ppt/slides/slide")
	if len(slides) == 0 {
		return Doc{}, errNotOffice
	}
	var out strings.Builder
	for i, name := range slides {
		if err := ctx.Err(); err != nil {
			return Doc{}, err
		}
		b, err := a.read(name)
		if err != nil {
			return Doc{}, err
		}
		out.WriteString("--- Slide " + strconv.Itoa(i+1) + " ---\n")
		out.WriteString(tidy(wordText(b)))
		out.WriteString("\n")
		// Speaker notes share the slide number.
		if m := numRe.FindStringSubmatch(name); m != nil {
			if nb, _ := a.read("ppt/notesSlides/notesSlide" + m[1] + ".xml"); nb != nil {
				if nt := tidy(wordText(nb)); nt != "" {
					out.WriteString("Notes: " + nt + "\n")
				}
			}
		}
		out.WriteString("\n")
		if roomy(&out) {
			break
		}
	}
	return Doc{Title: coreTitle(a), Text: strings.TrimSpace(out.String())}, nil
}

func readXLSX(ctx context.Context, path string) (Doc, error) {
	f, err := excelize.OpenFile(path, excelize.Options{UnzipSizeLimit: maxTotalBytes, UnzipXMLSizeLimit: maxEntryBytes})
	if err != nil {
		return Doc{}, err
	}
	defer f.Close()
	var out strings.Builder
	for _, sheet := range f.GetSheetList() {
		if err := ctx.Err(); err != nil {
			return Doc{}, err
		}
		rows, err := f.Rows(sheet)
		if err != nil {
			continue
		}
		var sb strings.Builder
		for rows.Next() {
			cols, err := rows.Columns()
			if err != nil {
				break
			}
			for len(cols) > 0 && cols[len(cols)-1] == "" {
				cols = cols[:len(cols)-1]
			}
			if len(cols) == 0 {
				continue
			}
			for i, c := range cols {
				cols[i] = strings.NewReplacer("\t", " ", "\r\n", " ", "\n", " ", "\r", " ").Replace(c)
			}
			sb.WriteString(strings.Join(cols, "\t"))
			sb.WriteByte('\n')
			if roomy(&sb) {
				break
			}
		}
		rows.Close()
		if strings.TrimSpace(sb.String()) == "" {
			continue
		}
		if out.Len() > 0 {
			out.WriteString("\n")
		}
		out.WriteString("## " + sheet + "\n" + sb.String())
		if roomy(&out) {
			break
		}
	}
	title := ""
	if p, err := f.GetDocProps(); err == nil && p != nil {
		title = strings.TrimSpace(p.Title)
	}
	return Doc{Title: title, Text: strings.TrimSpace(out.String())}, nil
}

// readODF reads OpenDocument text and presentations (content.xml).
func readODF(ctx context.Context, path string) (Doc, error) {
	a, err := openArchive(path)
	if err != nil {
		return Doc{}, err
	}
	defer a.Close()
	b, err := a.read("content.xml")
	if err != nil {
		return Doc{}, err
	}
	if b == nil {
		return Doc{}, errNotOffice
	}
	var out bytes.Buffer
	skip := 0 // inside a non-text subtree (office:forms, annotations)
	walkXML(b, func(tok xml.Token) {
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "annotation", "forms":
				skip++
			case "tab":
				out.WriteByte('\t')
			case "line-break":
				out.WriteByte('\n')
			case "s":
				n := 1
				for _, at := range t.Attr {
					if at.Name.Local == "c" {
						if v, err := strconv.Atoi(at.Value); err == nil && v > 0 && v < 1000 {
							n = v
						}
					}
				}
				out.WriteString(strings.Repeat(" ", n))
			case "page":
				if out.Len() > 0 {
					out.WriteString("\n")
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "annotation", "forms":
				skip--
			case "p", "h":
				if skip == 0 {
					out.WriteByte('\n')
				}
			case "table-cell":
				out.WriteByte('\t')
			case "table-row":
				for n := out.Len(); n > 0 && out.Bytes()[n-1] == '\t'; n = out.Len() {
					out.Truncate(n - 1)
				}
				out.WriteByte('\n')
			}
		case xml.CharData:
			if skip == 0 {
				out.Write(t)
			}
		}
	})
	title := ""
	if m, _ := a.read("meta.xml"); m != nil {
		in := false
		walkXML(m, func(tok xml.Token) {
			switch t := tok.(type) {
			case xml.StartElement:
				in = t.Name.Local == "title"
			case xml.EndElement:
				in = false
			case xml.CharData:
				if in {
					title += string(t)
				}
			}
		})
	}
	return Doc{Title: strings.TrimSpace(title), Text: tidy(out.String())}, nil
}
