package textextract

import (
	"bytes"
	"context"
	"os"
	"strings"

	"golang.org/x/net/html"
)

func init() {
	extractors[".html"] = readHTML
	extractors[".htm"] = readHTML
	extractors[".xhtml"] = readHTML
}

func readHTML(ctx context.Context, path string) (Doc, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Doc{}, err
	}
	text, title := htmlToText(decode(b))
	return Doc{Title: title, Text: text}, nil
}

var blockTags = map[string]bool{
	"p": true, "div": true, "section": true, "article": true, "header": true, "footer": true, "main": true, "nav": true, "aside": true,
	"h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true, "ul": true, "ol": true, "li": true, "table": true, "tr": true,
	"blockquote": true, "pre": true, "figure": true, "figcaption": true, "dl": true, "dt": true, "dd": true, "hr": true, "br": true, "form": true,
}

var skipTags = map[string]bool{"script": true, "style": true, "noscript": true, "template": true, "svg": true, "iframe": true, "object": true}

// htmlToText strips tags, scripts and styles and keeps paragraph breaks.
func htmlToText(src string) (text, title string) {
	z := html.NewTokenizer(strings.NewReader(src))
	var b bytes.Buffer
	skip := 0
	inTitle := false
	inPre := 0
	var skipName []string
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			break
		}
		switch tt {
		case html.StartTagToken, html.SelfClosingTagToken:
			name, _ := z.TagName()
			n := string(name)
			if n == "title" && title == "" {
				inTitle = true
			}
			if skipTags[n] && tt == html.StartTagToken {
				skip++
				skipName = append(skipName, n)
				continue
			}
			if skip > 0 {
				continue
			}
			if n == "pre" {
				inPre++
			}
			switch n {
			case "td", "th":
				b.WriteByte('\t')
			case "li":
				b.WriteString("\n- ")
			default:
				if blockTags[n] {
					b.WriteByte('\n')
				}
			}
			if n == "br" || n == "hr" {
				continue
			}
		case html.EndTagToken:
			name, _ := z.TagName()
			n := string(name)
			if n == "title" {
				inTitle = false
			}
			if len(skipName) > 0 && skipName[len(skipName)-1] == n {
				skip--
				skipName = skipName[:len(skipName)-1]
				continue
			}
			if skip > 0 {
				continue
			}
			if n == "pre" && inPre > 0 {
				inPre--
			}
			if blockTags[n] && n != "li" {
				b.WriteByte('\n')
			}
		case html.TextToken:
			s := string(z.Text())
			if inTitle {
				title += s
				continue
			}
			if skip > 0 {
				continue
			}
			if inPre > 0 {
				b.WriteString(s)
			} else {
				s = collapseSpace(s)
				if bs := b.Bytes(); len(bs) == 0 || bs[len(bs)-1] == '\n' || bs[len(bs)-1] == '\t' {
					s = strings.TrimLeft(s, " ")
				}
				b.WriteString(s)
			}
		}
		if b.Len() > MaxChars*4 {
			break
		}
	}
	return tidyHTML(b.String()), strings.TrimSpace(collapseSpace(title))
}

func collapseSpace(s string) string {
	var b strings.Builder
	prev := false
	for _, r := range s {
		if r == ' ' || r == '\n' || r == '\t' || r == '\r' || r == ' ' || r == '\f' {
			if !prev {
				b.WriteByte(' ')
			}
			prev = true
			continue
		}
		prev = false
		b.WriteRune(r)
	}
	return b.String()
}

// tidyHTML trims the spaces that tag boundaries leave at line starts.
func tidyHTML(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.ReplaceAll(l, "\t ", "\t")
	}
	return tidy(strings.Join(lines, "\n"))
}
