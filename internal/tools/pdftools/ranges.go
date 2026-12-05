package pdftools

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

// PageRange is an inclusive 1-based page range.
type PageRange struct{ From, To int }

// Len is the number of pages in the range.
func (r PageRange) Len() int { return r.To - r.From + 1 }

// ParseRanges parses "1-3,5,8-" for a document of total pages.
//
//	"5"    page 5            "3-7"  pages 3 to 7
//	"8-"   page 8 to the end "-4"   pages 1 to 4
//
// Items are separated by commas or semicolons (also the full-width ones).
// Ranges keep the order they were typed in and may overlap.
func ParseRanges(spec string, total int) ([]PageRange, error) {
	if total < 1 {
		return nil, fmt.Errorf("document has no pages")
	}
	items := strings.FieldsFunc(spec, func(r rune) bool {
		return r == ',' || r == ';' || r == '，' || r == '；' || r == '、'
	})
	var out []PageRange
	for _, raw := range items {
		tok := strings.Map(func(r rune) rune {
			if unicode.IsSpace(r) {
				return -1
			}
			switch r {
			case '–', '—', '－', '~', '～':
				return '-'
			}
			return r
		}, raw)
		if tok == "" {
			continue
		}
		var from, to int
		var err error
		if i := strings.Index(tok, "-"); i < 0 {
			if from, err = atoiPage(tok, raw); err != nil {
				return nil, err
			}
			to = from
		} else {
			a, b := tok[:i], tok[i+1:]
			if strings.Contains(b, "-") {
				return nil, fmt.Errorf("invalid range %q", strings.TrimSpace(raw))
			}
			from, to = 1, total
			if a != "" {
				if from, err = atoiPage(a, raw); err != nil {
					return nil, err
				}
			}
			if b != "" {
				if to, err = atoiPage(b, raw); err != nil {
					return nil, err
				}
			}
			if a == "" && b == "" {
				return nil, fmt.Errorf("invalid range %q", strings.TrimSpace(raw))
			}
		}
		if from < 1 || to < 1 {
			return nil, fmt.Errorf("pages start at 1 (%q)", strings.TrimSpace(raw))
		}
		if from > to {
			return nil, fmt.Errorf("range %q goes backwards", strings.TrimSpace(raw))
		}
		if to > total {
			return nil, fmt.Errorf("page %d is beyond the last page (%d)", to, total)
		}
		out = append(out, PageRange{from, to})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no pages selected")
	}
	return out, nil
}

func atoiPage(s, raw string) (int, error) {
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("invalid page %q", strings.TrimSpace(raw))
	}
	return n, nil
}

// ExpandPages lists the pages of ranges in order, each page once.
func ExpandPages(rs []PageRange) []int {
	seen := map[int]bool{}
	var out []int
	for _, r := range rs {
		for p := r.From; p <= r.To; p++ {
			if !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
		}
	}
	return out
}

// pageSpec formats pages for names: (1,3) -> "p1-3", (5,5) -> "p5", zero padded to width.
func pageSpec(from, to, width int) string {
	if from == to {
		return fmt.Sprintf("p%0*d", width, from)
	}
	return fmt.Sprintf("p%0*d-%0*d", width, from, width, to)
}

func digits(n int) int { return len(strconv.Itoa(n)) }
