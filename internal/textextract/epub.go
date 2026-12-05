package textextract

import (
	"context"
	"encoding/xml"
	"path"
	"strings"
)

func init() { extractors[".epub"] = readEPUB }

func readEPUB(ctx context.Context, p string) (Doc, error) {
	a, err := openArchive(p)
	if err != nil {
		return Doc{}, err
	}
	defer a.Close()
	cont, err := a.read("META-INF/container.xml")
	if err != nil {
		return Doc{}, err
	}
	opfPath := ""
	walkXML(cont, func(tok xml.Token) {
		if s, ok := tok.(xml.StartElement); ok && s.Name.Local == "rootfile" && opfPath == "" {
			for _, at := range s.Attr {
				if at.Name.Local == "full-path" {
					opfPath = at.Value
				}
			}
		}
	})
	opf, err := a.read(opfPath)
	if err != nil {
		return Doc{}, err
	}
	if opf == nil {
		return Doc{}, errString("not a valid EPUB")
	}
	manifest := map[string]string{}
	var spine []string
	title, inTitle := "", false
	walkXML(opf, func(tok xml.Token) {
		switch t := tok.(type) {
		case xml.StartElement:
			attr := func(k string) string {
				for _, at := range t.Attr {
					if at.Name.Local == k {
						return at.Value
					}
				}
				return ""
			}
			switch t.Name.Local {
			case "item":
				manifest[attr("id")] = attr("href")
			case "itemref":
				spine = append(spine, attr("idref"))
			case "title":
				inTitle = title == ""
			}
		case xml.EndElement:
			inTitle = false
		case xml.CharData:
			if inTitle {
				title += string(t)
			}
		}
	})
	dir := path.Dir(opfPath)
	var out strings.Builder
	for _, id := range spine {
		if err := ctx.Err(); err != nil {
			return Doc{}, err
		}
		href := manifest[id]
		if href == "" {
			continue
		}
		b, err := a.read(path.Clean(path.Join(dir, href)))
		if err != nil {
			return Doc{}, err
		}
		if b == nil {
			continue
		}
		txt, _ := htmlToText(decode(b))
		if txt != "" {
			out.WriteString(txt + "\n\n")
		}
		if roomy(&out) {
			break
		}
	}
	return Doc{Title: strings.TrimSpace(title), Text: strings.TrimSpace(out.String())}, nil
}
