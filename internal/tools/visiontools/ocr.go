package visiontools

import (
	"context"
	"errors"
	"image"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/daemonx666/omnikit/internal/imageio"
	"github.com/daemonx666/omnikit/internal/jobs"
	"github.com/daemonx666/omnikit/internal/outpath"
)

// OcrOptions are the options of image.ocr.
type OcrOptions struct {
	// Level is "accurate" (default) or "fast" (macOS only).
	Level string `json:"level"`
	// Languages are BCP-47 tags ("zh-Hans", "en-US"). Empty = automatic.
	Languages []string `json:"languages"`
	// Correction turns language correction on (macOS).
	Correction bool `json:"correction"`
	// Join is "lines" (keep line breaks) or "paragraphs" (join lines inside a paragraph).
	Join string `json:"join"`
	// SaveTxt writes a .txt next to the image (batch only).
	SaveTxt bool `json:"saveTxt"`
}

// Box is a rectangle in pixels, origin top-left.
type Box struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
}

// Line is one recognized line of text.
type Line struct {
	Text       string  `json:"text"`
	Confidence float64 `json:"confidence"` // 0..1, 0 when the engine gives none
	Box        Box     `json:"box"`
}

// OcrResult is the recognized text of one image.
type OcrResult struct {
	Engine string `json:"engine"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Lines  []Line `json:"lines"`
	// Text has one text line per output line; Paragraphs joins lines of the same paragraph.
	Text       string `json:"text"`
	Paragraphs string `json:"paragraphs"`
}

// OcrEngineInfo describes the OCR engine of this computer.
type OcrEngineInfo struct {
	Engine    string   `json:"engine"` // "Apple Vision", "Windows OCR", ""
	Supported bool     `json:"supported"`
	Languages []string `json:"languages"` // tags the engine can recognize
	// AutoDetect is true when an empty language list means "detect" (macOS 13+); on Windows it means
	// "the user's profile languages".
	AutoDetect bool   `json:"autoDetect"`
	Error      string `json:"error,omitempty"`
}

// rawLine is what the native engines return before pixel conversion.
type rawLine struct {
	Text string
	Conf float64
	// Normalized box, origin bottom-left (Vision).
	X, Y, W, H float64
}

// pixelBox converts a normalized, bottom-left-origin box to pixels, top-left origin, clamped to the image.
func pixelBox(x, y, w, h float64, width, height int) Box {
	fw, fh := float64(width), float64(height)
	x0 := clampF(x*fw, 0, fw)
	x1 := clampF((x+w)*fw, 0, fw)
	top := clampF((1-(y+h))*fh, 0, fh)
	bot := clampF((1-y)*fh, 0, fh)
	return Box{X: int(x0 + 0.5), Y: int(top + 0.5), W: int(x1 - x0 + 0.5), H: int(bot - top + 0.5)}
}

func clampF(v, lo, hi float64) float64 { return max(lo, min(hi, v)) }

// linesFromRaw converts native results to pixel lines, in reading order (top to bottom, then left to right).
func linesFromRaw(raw []rawLine, width, height int) []Line {
	out := make([]Line, 0, len(raw))
	for _, r := range raw {
		if strings.TrimSpace(r.Text) == "" {
			continue
		}
		out = append(out, Line{Text: r.Text, Confidence: r.Conf, Box: pixelBox(r.X, r.Y, r.W, r.H, width, height)})
	}
	sortReading(out)
	return out
}

// sortReading orders lines top to bottom; lines whose vertical centers fall within half a line height
// of each other count as the same row and go left to right.
func sortReading(ls []Line) {
	// insertion sort: stable and fine for a few hundred lines
	for i := 1; i < len(ls); i++ {
		for j := i; j > 0 && readsBefore(ls[j], ls[j-1]); j-- {
			ls[j], ls[j-1] = ls[j-1], ls[j]
		}
	}
}

func readsBefore(a, b Line) bool {
	ca, cb := a.Box.Y+a.Box.H/2, b.Box.Y+b.Box.H/2
	tol := min(a.Box.H, b.Box.H) / 2
	if abs(ca-cb) <= tol {
		return a.Box.X < b.Box.X
	}
	return ca < cb
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// JoinLines puts every line on its own line.
func JoinLines(ls []Line) string {
	parts := make([]string, len(ls))
	for i, l := range ls {
		parts[i] = l.Text
	}
	return strings.Join(parts, "\n")
}

// JoinParagraphs merges lines that belong to one paragraph. A new paragraph starts when the gap
// between two lines is larger than 0.8 of the line height. No space is inserted between CJK characters.
func JoinParagraphs(ls []Line) string {
	if len(ls) == 0 {
		return ""
	}
	var sb strings.Builder
	sb.WriteString(ls[0].Text)
	for i := 1; i < len(ls); i++ {
		prev, cur := ls[i-1], ls[i]
		switch {
		case newParagraph(prev, cur):
			sb.WriteString("\n\n")
		default:
			sb.WriteString(joiner(prev.Text, cur.Text))
		}
		sb.WriteString(cur.Text)
	}
	return sb.String()
}

func newParagraph(prev, cur Line) bool {
	h := max(prev.Box.H, cur.Box.H)
	gap := cur.Box.Y - (prev.Box.Y + prev.Box.H)
	return h > 0 && float64(gap) > 0.8*float64(h)
}

// joiner returns what goes between two joined lines: nothing between CJK characters, a space otherwise.
func joiner(prev, next string) string {
	pr, _ := utf8.DecodeLastRuneInString(prev)
	nr, _ := utf8.DecodeRuneInString(next)
	if pr == utf8.RuneError || nr == utf8.RuneError {
		return ""
	}
	switch {
	case isCJK(pr) || isCJK(nr):
		return ""
	case pr == '-' && unicode.IsLetter(nr) && len(prev) >= 2:
		// hyphenated word break: "inter-" + "national" keeps the hyphen (it may be a real compound)
		r2, _ := utf8.DecodeLastRuneInString(prev[:len(prev)-1])
		if unicode.IsLetter(r2) {
			return ""
		}
	}
	return " "
}

func isCJK(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul) ||
		(r >= 0x3000 && r <= 0x303F) || (r >= 0xFF00 && r <= 0xFFEF)
}

func buildResult(engine string, width, height int, raw []rawLine) *OcrResult {
	ls := linesFromRaw(raw, width, height)
	return &OcrResult{Engine: engine, Width: width, Height: height, Lines: ls, Text: JoinLines(ls), Paragraphs: JoinParagraphs(ls)}
}

func (o *OcrOptions) normalize() {
	if o.Level != "fast" {
		o.Level = "accurate"
	}
	if o.Join != "paragraphs" {
		o.Join = "lines"
	}
	var langs []string
	for _, l := range o.Languages {
		if l = strings.TrimSpace(l); l != "" && len(l) <= 20 && !strings.ContainsAny(l, ",|\"'`$; \n") {
			langs = append(langs, l)
		}
	}
	o.Languages = langs
}

func runOcr(img image.Image, opts OcrOptions) (*OcrResult, error) {
	opts.normalize()
	b := img.Bounds()
	if b.Dx() < 1 || b.Dy() < 1 {
		return nil, errors.New("empty image")
	}
	return recognize(img, opts)
}

func ocrTool() jobs.Tool {
	return jobs.Tool{ID: "image.ocr", Mode: jobs.Each, Heavy: true, Run: func(ctx context.Context, t *jobs.Task) (jobs.Result, error) {
		var o OcrOptions
		if err := t.Decode(&o); err != nil {
			return jobs.Result{}, err
		}
		img, _, err := imageio.Decode(t.Input)
		if err != nil {
			return jobs.Result{}, err
		}
		if err := ctx.Err(); err != nil {
			return jobs.Result{}, err
		}
		t.Progress(0.2)
		res, err := runOcr(img, o)
		if err != nil {
			return jobs.Result{}, err
		}
		out := jobs.Result{Data: res}
		if o.SaveTxt {
			text := res.Text
			if o.Join == "paragraphs" {
				text = res.Paragraphs
			}
			path := t.Out.For(t.Input, "", ".txt")
			if err := outpath.Write(path, []byte(text+"\n")); err != nil {
				return jobs.Result{}, err
			}
			out.Outputs = []string{path}
			out.OutSize = int64(len(text) + 1)
		}
		return out, nil
	}}
}
