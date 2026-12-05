package textextract

import (
	"context"
	"os"
	"strconv"
	"strings"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
)

func init() { extractors[".rtf"] = readRTF }

func readRTF(ctx context.Context, path string) (Doc, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Doc{}, err
	}
	if !strings.HasPrefix(string(b[:min(len(b), 6)]), "{\\rtf") {
		return Doc{}, errString("not a valid RTF file")
	}
	return Doc{Text: tidy(rtfText(b))}, nil
}

// destinations whose content is not document text.
var rtfSkip = map[string]bool{
	"fonttbl": true, "colortbl": true, "stylesheet": true, "info": true, "pict": true, "object": true, "header": true, "footer": true,
	"headerl": true, "headerr": true, "footerl": true, "footerr": true, "themedata": true, "colorschememapping": true, "latentstyles": true,
	"datastore": true, "listtable": true, "listoverridetable": true, "rsidtbl": true, "generator": true, "fldinst": true, "xmlnstbl": true,
	"wgrffmtfilter": true, "private": true, "revtbl": true, "mmathPr": true, "nonshppict": true, "shpinst": true,
}

func codepageEncoding(cp int) encoding.Encoding {
	switch cp {
	case 936:
		return simplifiedchinese.GBK
	case 950:
		return traditionalchinese.Big5
	case 932:
		return japanese.ShiftJIS
	case 949:
		return korean.EUCKR
	case 1251:
		return charmap.Windows1251
	}
	return charmap.Windows1252
}

// rtfText is a basic RTF reader: paragraphs, tabs, \'hh bytes in the document
// code page, \uN unicode, and skipping of non-text destinations.
func rtfText(b []byte) string {
	var out strings.Builder
	type state struct {
		skip bool
		uc   int
	}
	stack := []state{{uc: 1}}
	cur := state{uc: 1}
	enc := encoding.Encoding(charmap.Windows1252)
	var pending []byte // bytes from \'hh waiting to be decoded together
	flush := func() {
		if len(pending) > 0 {
			if s, err := enc.NewDecoder().Bytes(pending); err == nil {
				out.Write(s)
			}
			pending = nil
		}
	}
	emit := func(s string) {
		flush()
		if !cur.skip {
			out.WriteString(s)
		}
	}
	skipChars := 0
	i := 0
	for i < len(b) {
		c := b[i]
		if skipChars > 0 && c != '\\' && c != '{' && c != '}' {
			skipChars--
			i++
			continue
		}
		switch c {
		case '{':
			flush()
			stack = append(stack, cur)
			i++
			// {\* ...} or a known destination starts a skipped group
			if i+1 < len(b) && b[i] == '\\' && b[i+1] == '*' {
				cur.skip = true
			}
		case '}':
			flush()
			if len(stack) > 1 {
				cur = stack[len(stack)-1]
				stack = stack[:len(stack)-1]
			}
			i++
		case '\r', '\n':
			i++
		case '\\':
			i++
			if i >= len(b) {
				break
			}
			n := b[i]
			switch {
			case n == '\\' || n == '{' || n == '}':
				emit(string(n))
				i++
			case n == '\'':
				if i+2 < len(b) {
					if v, err := strconv.ParseUint(string(b[i+1:i+3]), 16, 8); err == nil && !cur.skip {
						pending = append(pending, byte(v))
					}
				}
				i += 3
			case n == '~':
				emit(" ")
				i++
			case n == '-' || n == '_' || n == '*' || n == '|' || n == ':':
				i++
			case (n >= 'a' && n <= 'z') || (n >= 'A' && n <= 'Z'):
				j := i
				for j < len(b) && ((b[j] >= 'a' && b[j] <= 'z') || (b[j] >= 'A' && b[j] <= 'Z')) {
					j++
				}
				word := string(b[i:j])
				k := j
				if k < len(b) && b[k] == '-' {
					k++
				}
				for k < len(b) && b[k] >= '0' && b[k] <= '9' {
					k++
				}
				hasNum := k > j
				num := 0
				if hasNum {
					num, _ = strconv.Atoi(string(b[j:k]))
				}
				if k < len(b) && b[k] == ' ' {
					k++
				}
				i = k
				switch word {
				case "par", "line", "sect", "page":
					emit("\n")
				case "tab":
					emit("\t")
				case "cell":
					emit("\t")
				case "row":
					emit("\n")
				case "emdash":
					emit("—")
				case "endash":
					emit("–")
				case "bullet":
					emit("•")
				case "lquote":
					emit("‘")
				case "rquote":
					emit("’")
				case "ldblquote":
					emit("“")
				case "rdblquote":
					emit("”")
				case "ansicpg":
					enc = codepageEncoding(num)
				case "uc":
					cur.uc = num
				case "u":
					flush()
					if num < 0 {
						num += 65536
					}
					if !cur.skip {
						out.WriteRune(rune(num))
					}
					skipChars = cur.uc
				default:
					if rtfSkip[word] {
						cur.skip = true
					}
				}
			default:
				i++
			}
		default:
			// run of literal text
			j := i
			for j < len(b) && b[j] != '\\' && b[j] != '{' && b[j] != '}' && b[j] != '\r' && b[j] != '\n' {
				j++
			}
			if len(pending) > 0 {
				flush()
			}
			if !cur.skip {
				out.Write(b[i:j])
			}
			i = j
		}
		if roomy(&out) {
			break
		}
	}
	flush()
	return out.String()
}
