package filetools

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	"golang.org/x/text/encoding/unicode"
	"golang.org/x/text/transform"

	"github.com/daemonx666/omnikit/internal/jobs"
	"github.com/daemonx666/omnikit/internal/outpath"
)

// Encoding ids used by detection and conversion.
const (
	encASCII   = "ascii"
	encUTF8    = "utf-8"
	encUTF8BOM = "utf-8-bom"
	encUTF16LE = "utf-16le"
	encUTF16BE = "utf-16be"
	encGB18030 = "gb18030"
	encGBK     = "gbk"
	encBig5    = "big5"
	encSJIS    = "shift_jis"
	encEUCKR   = "euc-kr"
	encWin1252 = "windows-1252"
)

// sampleSize is how much of a file detection looks at.
const sampleSize = 1 << 20

var bomUTF8 = []byte{0xEF, 0xBB, 0xBF}

// decoderFor returns the decoder for an encoding id (nil means the bytes are already UTF-8).
func decoderFor(id string) (transform.Transformer, error) {
	switch id {
	case encASCII, encUTF8:
		return nil, nil
	case encUTF8BOM:
		return unicode.UTF8BOM.NewDecoder(), nil
	case encUTF16LE:
		return unicode.UTF16(unicode.LittleEndian, unicode.UseBOM).NewDecoder(), nil
	case encUTF16BE:
		return unicode.UTF16(unicode.BigEndian, unicode.UseBOM).NewDecoder(), nil
	}
	e, err := legacyEncoding(id)
	if err != nil {
		return nil, err
	}
	return e.NewDecoder(), nil
}

func legacyEncoding(id string) (encoding.Encoding, error) {
	switch id {
	case encGB18030:
		return simplifiedchinese.GB18030, nil
	case encGBK:
		return simplifiedchinese.GBK, nil
	case encBig5:
		return traditionalchinese.Big5, nil
	case encSJIS:
		return japanese.ShiftJIS, nil
	case encEUCKR:
		return korean.EUCKR, nil
	case encWin1252:
		return charmap.Windows1252, nil
	}
	return nil, fmt.Errorf("unknown encoding %q", id)
}

// encoderFor returns the encoder for a target id (nil means plain UTF-8).
func encoderFor(id string) (transform.Transformer, error) {
	switch id {
	case encUTF8:
		return nil, nil
	case encUTF8BOM:
		return unicode.UTF8BOM.NewEncoder(), nil
	case encUTF16LE:
		return unicode.UTF16(unicode.LittleEndian, unicode.ExpectBOM).NewEncoder(), nil
	case encUTF16BE:
		return unicode.UTF16(unicode.BigEndian, unicode.ExpectBOM).NewEncoder(), nil
	}
	e, err := legacyEncoding(id)
	if err != nil {
		return nil, err
	}
	return e.NewEncoder(), nil
}

// commonHan holds very frequent Chinese characters (simplified and traditional forms);
// a decoding that produces many of them is probably right.
var commonHan = func() map[rune]bool {
	m := map[rune]bool{}
	for _, r := range "的一是不了人我在有他这中大来上国个到说们为子和你地出道也时年得就那要下以生会自着去之过家学对可她里后小么心多天而能好都然没日于起还发成事只作当想看文无开手十用主行方又如前所本见经头面公同三已老从动两长知民样现分将外但身些与高意进把法此实回二理美点月明其种声全工体间问最话什被做气真等听正水安信息数据文件编码测试转换汉字" +
		"的一是不了人我在有他這中大來上國個到說們為子和你地出道也時年得就那要下以生會自著去之過家學對可她裡後小麼心多天而能好都然沒日於起還發成事只作當想看文無開手十用主行方又如前所本見經頭面公同三已老從動兩長知民樣現分將外但身些與高意進把法此實回二理美點月明其種聲全工體間問最話什被做氣真等聽正水安信息數據文件編碼測試轉換漢字" {
		m[r] = true
	}
	return m
}()

func isASCII(b []byte) bool {
	for _, c := range b {
		if c >= 0x80 {
			return false
		}
	}
	return true
}

// trimIncompleteRune drops a partial UTF-8 sequence at the end of a truncated sample.
func trimIncompleteRune(b []byte) []byte {
	for i := 1; i <= 3 && i <= len(b); i++ {
		c := b[len(b)-i]
		if c&0xC0 == 0x80 {
			continue
		}
		if c >= 0xC0 && !utf8.FullRune(b[len(b)-i:]) {
			return b[:len(b)-i]
		}
		break
	}
	return b
}

func guessUTF16(b []byte) string {
	if len(b) < 4 {
		return ""
	}
	var even, odd int
	pairs := len(b) / 2
	for i := 0; i+1 < len(b); i += 2 {
		if b[i] == 0 {
			even++
		}
		if b[i+1] == 0 {
			odd++
		}
	}
	switch {
	case odd*10 > pairs*3 && even*20 < pairs:
		return encUTF16LE
	case even*10 > pairs*3 && odd*20 < pairs:
		return encUTF16BE
	}
	return ""
}

// detectEncoding guesses the encoding of text bytes. truncated says the sample is a
// prefix of a bigger file (so an incomplete last character is not an error).
func detectEncoding(b []byte, truncated bool) string {
	switch {
	case bytes.HasPrefix(b, bomUTF8):
		return encUTF8BOM
	case bytes.HasPrefix(b, []byte{0xFF, 0xFE}):
		return encUTF16LE
	case bytes.HasPrefix(b, []byte{0xFE, 0xFF}):
		return encUTF16BE
	}
	if isASCII(b) {
		if g := guessUTF16(b); g != "" {
			return g
		}
		return encASCII
	}
	chk := b
	if truncated {
		chk = trimIncompleteRune(b)
	}
	if utf8.Valid(chk) {
		return encUTF8
	}
	if g := guessUTF16(b); g != "" {
		return g
	}
	if truncated {
		b = trimIncompleteRune(b)
	}
	best, bestScore := encWin1252, -1e18
	for _, id := range []string{encGB18030, encBig5, encSJIS, encEUCKR, encWin1252} {
		e, _ := legacyEncoding(id)
		s, _ := e.NewDecoder().String(string(b))
		score := scoreDecoded(id, s)
		if score > bestScore {
			best, bestScore = id, score
		}
	}
	return best
}

func scoreDecoded(id, s string) float64 {
	var score float64
	for _, r := range s {
		switch {
		case r == utf8.RuneError:
			score -= 25
		case r < 0x20 && r != '\t' && r != '\n' && r != '\r':
			score -= 10
		case r < 0x80:
			// plain ASCII: neutral
		case id == encWin1252:
			if (r >= 0xC0 && r <= 0xFF) || r == 0x2019 || r == 0x201C || r == 0x201D || r == 0x2013 || r == 0x2014 || r == 0x20AC {
				score += 1
			}
		case commonHan[r]:
			score += 3
		case r >= 0x3040 && r <= 0x30FF:
			score += 3 // hiragana / katakana
		case r >= 0xAC00 && r <= 0xD7A3:
			score += 2 // hangul
		case r >= 0x4E00 && r <= 0x9FFF:
			score += 0.5
		case r >= 0x3000 && r <= 0x303F, r >= 0xFF00 && r <= 0xFFEF:
			score += 1 // CJK / full-width punctuation
		case r >= 0xE000 && r <= 0xF8FF:
			score -= 5 // private use: usually a wrong guess
		default:
			score -= 1
		}
	}
	return score
}

// eolTransformer rewrites line endings in UTF-8 text.
type eolTransformer struct {
	transform.NopResetter
	eol []byte
}

func (t eolTransformer) Transform(dst, src []byte, atEOF bool) (nDst, nSrc int, err error) {
	for nSrc < len(src) {
		c := src[nSrc]
		if c == '\r' || c == '\n' {
			skip := 1
			if c == '\r' {
				if nSrc+1 >= len(src) && !atEOF {
					return nDst, nSrc, transform.ErrShortSrc
				}
				if nSrc+1 < len(src) && src[nSrc+1] == '\n' {
					skip = 2
				}
			}
			if nDst+len(t.eol) > len(dst) {
				return nDst, nSrc, transform.ErrShortDst
			}
			nDst += copy(dst[nDst:], t.eol)
			nSrc += skip
			continue
		}
		if nDst >= len(dst) {
			return nDst, nSrc, transform.ErrShortDst
		}
		dst[nDst] = c
		nDst++
		nSrc++
	}
	return nDst, nSrc, nil
}

var errBadBytes = errors.New("file contains bytes that are not valid in the source encoding")

// rejectReplacement fails when the decoder had to substitute U+FFFD (data would be lost).
type rejectReplacement struct{ transform.NopResetter }

func (rejectReplacement) Transform(dst, src []byte, atEOF bool) (int, int, error) {
	n := copy(dst, src)
	if bytes.Contains(dst[:n], []byte("�")) {
		return 0, 0, errBadBytes
	}
	if n < len(src) {
		return n, n, transform.ErrShortDst
	}
	return n, n, nil
}

type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

// convertText streams r → w converting from encoding `from` (an id) to `to`.
func convertText(ctx context.Context, r io.Reader, w io.Writer, from, to, eol string) error {
	dec, err := decoderFor(from)
	if err != nil {
		return err
	}
	enc, err := encoderFor(to)
	if err != nil {
		return err
	}
	var chain []transform.Transformer
	if dec != nil {
		chain = append(chain, dec)
		if from != encUTF8BOM && from != encUTF16LE && from != encUTF16BE {
			chain = append(chain, rejectReplacement{})
		}
	}
	switch eol {
	case "lf":
		chain = append(chain, eolTransformer{eol: []byte("\n")})
	case "crlf":
		chain = append(chain, eolTransformer{eol: []byte("\r\n")})
	}
	if enc != nil {
		chain = append(chain, enc)
	}
	var src io.Reader = ctxReader{ctx, r}
	if len(chain) > 0 {
		src = transform.NewReader(src, transform.Chain(chain...))
	}
	if _, err := io.Copy(w, src); err != nil {
		if strings.Contains(err.Error(), "rune not supported") {
			return errors.New("file contains characters the target encoding cannot represent")
		}
		return err
	}
	return nil
}

// EncodingInfo is the detection result for one file.
type EncodingInfo struct {
	Path     string `json:"path"`
	Encoding string `json:"encoding"`
	Error    string `json:"error,omitempty"`
}

func detectFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	buf := make([]byte, sampleSize+1)
	n, err := io.ReadFull(f, buf)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return "", err
	}
	truncated := n > sampleSize
	if truncated {
		n = sampleSize
	}
	return detectEncoding(buf[:n], truncated), nil
}

// DetectEncodings reports the detected encoding of each file (for showing in the list).
func (s *Service) DetectEncodings(paths []string) []EncodingInfo {
	out := make([]EncodingInfo, 0, len(paths))
	for _, p := range paths {
		enc, err := detectFile(p)
		info := EncodingInfo{Path: p, Encoding: enc}
		if err != nil {
			info.Error = err.Error()
		}
		out = append(out, info)
	}
	return out
}

type encodingOptions struct {
	From    string `json:"from"`    // "auto" or an encoding id
	To      string `json:"to"`      // encoding id
	EOL     string `json:"eol"`     // keep | lf | crlf
	Suffix  string `json:"suffix"`  // output suffix, default "-utf8"-style
	Replace bool   `json:"replace"` // overwrite the originals (the UI asks first)
}

func defaultEncSuffix(to string) string {
	switch to {
	case encUTF8:
		return "-utf8"
	case encUTF8BOM:
		return "-utf8bom"
	case encUTF16LE:
		return "-utf16"
	}
	return "-" + to
}

func encodingTool() jobs.Tool {
	return jobs.Tool{
		ID:   "file.encoding",
		Mode: jobs.Each,
		Run: func(ctx context.Context, t *jobs.Task) (jobs.Result, error) {
			var o encodingOptions
			if err := t.Decode(&o); err != nil {
				return jobs.Result{}, err
			}
			if o.To == "" {
				o.To = encUTF8
			}
			if _, err := encoderFor(o.To); err != nil {
				return jobs.Result{}, err
			}
			fi, err := os.Stat(t.Input)
			if err != nil {
				return jobs.Result{}, err
			}
			if fi.IsDir() {
				return jobs.Result{}, errors.New("is a folder")
			}
			from := o.From
			if from == "" || from == "auto" {
				if from, err = detectFile(t.Input); err != nil {
					return jobs.Result{}, err
				}
			}
			if _, err := decoderFor(from); err != nil {
				return jobs.Result{}, err
			}
			note := from + " → " + o.To
			src, err := os.Open(t.Input)
			if err != nil {
				return jobs.Result{}, err
			}
			defer src.Close()
			size := fi.Size()
			var pr io.Reader = &progressReader{r: src, total: size, fn: t.Progress}

			if o.Replace {
				tmpName := outpath.Free(t.Input + ".omnikit-new")
				f, err := outpath.Create(tmpName)
				if err != nil {
					return jobs.Result{}, err
				}
				if err := convertText(ctx, pr, f, from, o.To, o.EOL); err != nil {
					f.Abort()
					return jobs.Result{}, err
				}
				if err := f.File.Sync(); err != nil {
					f.Abort()
					return jobs.Result{}, err
				}
				f.File.Chmod(fi.Mode().Perm())
				f.File.Close()
				src.Close()
				if err := os.Rename(f.File.Name(), t.Input); err != nil {
					f.Abort()
					return jobs.Result{}, err
				}
				f.Abort() // temp name is gone; this only releases the reservation
				return jobs.Result{Outputs: []string{t.Input}, Note: note}, nil
			}

			suffix := o.Suffix
			if suffix == "" {
				suffix = defaultEncSuffix(o.To)
			}
			out := t.Out.For(t.Input, suffix, "")
			f, err := outpath.Create(out)
			if err != nil {
				return jobs.Result{}, err
			}
			if err := convertText(ctx, pr, f, from, o.To, o.EOL); err != nil {
				f.Abort()
				return jobs.Result{}, err
			}
			if err := f.Commit(); err != nil {
				return jobs.Result{}, err
			}
			return jobs.Result{Outputs: []string{out}, Note: note}, nil
		},
	}
}

type progressReader struct {
	r     io.Reader
	total int64
	done  int64
	fn    func(float64)
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	p.done += int64(n)
	if p.fn != nil && p.total > 0 {
		p.fn(float64(p.done) / float64(p.total))
	}
	return n, err
}
