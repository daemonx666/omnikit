package speechtools

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Segment is one recognised phrase. Times are milliseconds from the start of the media.
type Segment struct {
	Start int64  `json:"start"`
	End   int64  `json:"end"`
	Text  string `json:"text"`
}

// Transcript is the result of one recognition run.
type Transcript struct {
	// Language is the code whisper used or detected ("zh", "en"…); may be empty.
	Language string    `json:"language"`
	Segments []Segment `json:"segments"`
}

// whisperJSON is the part of `whisper-cli -oj` output that OmniKit reads.
type whisperJSON struct {
	Result struct {
		Language string `json:"language"`
	} `json:"result"`
	Transcription []struct {
		Timestamps struct {
			From string `json:"from"`
			To   string `json:"to"`
		} `json:"timestamps"`
		Offsets struct {
			From *int64 `json:"from"`
			To   *int64 `json:"to"`
		} `json:"offsets"`
		Text string `json:"text"`
	} `json:"transcription"`
}

// ParseWhisperJSON reads whisper-cli's JSON output. Empty segments and the
// "[BLANK_AUDIO]" marker are dropped; invalid UTF-8 is removed.
func ParseWhisperJSON(data []byte) (*Transcript, error) {
	var w whisperJSON
	if err := json.Unmarshal(data, &w); err != nil {
		return nil, fmt.Errorf("cannot read whisper output: %w", err)
	}
	tr := &Transcript{Language: w.Result.Language, Segments: []Segment{}}
	for _, s := range w.Transcription {
		text := strings.TrimSpace(strings.ToValidUTF8(s.Text, ""))
		if text == "" || text == "[BLANK_AUDIO]" {
			continue
		}
		var from, to int64
		if s.Offsets.From != nil && s.Offsets.To != nil {
			from, to = *s.Offsets.From, *s.Offsets.To
		} else {
			var err1, err2 error
			from, err1 = parseClock(s.Timestamps.From)
			to, err2 = parseClock(s.Timestamps.To)
			if err1 != nil || err2 != nil {
				return nil, fmt.Errorf("cannot read whisper timestamps %q", s.Timestamps.From)
			}
		}
		tr.Segments = append(tr.Segments, Segment{Start: max(from, 0), End: max(to, 0), Text: text})
	}
	return tr, nil
}

// parseClock reads "HH:MM:SS,mmm" (or with a dot).
func parseClock(s string) (int64, error) {
	s = strings.ReplaceAll(strings.TrimSpace(s), ",", ".")
	parts := strings.Split(s, ":")
	if len(parts) != 3 {
		return 0, fmt.Errorf("bad timestamp %q", s)
	}
	h, e1 := strconv.ParseInt(parts[0], 10, 64)
	m, e2 := strconv.ParseInt(parts[1], 10, 64)
	sec, e3 := strconv.ParseFloat(parts[2], 64)
	if e1 != nil || e2 != nil || e3 != nil {
		return 0, fmt.Errorf("bad timestamp %q", s)
	}
	return (h*3600+m*60)*1000 + int64(sec*1000+0.5), nil
}

// FormatTimestamp renders ms as HH:MM:SS<sep>mmm (sep "," for SRT, "." for VTT).
func FormatTimestamp(ms int64, sep string) string {
	if ms < 0 {
		ms = 0
	}
	return fmt.Sprintf("%02d:%02d:%02d%s%03d", ms/3600000, ms/60000%60, ms/1000%60, sep, ms%1000)
}

// FormatClock renders ms as HH:MM:SS (Markdown timestamps).
func FormatClock(ms int64) string {
	if ms < 0 {
		ms = 0
	}
	return fmt.Sprintf("%02d:%02d:%02d", ms/3600000, ms/60000%60, ms/1000%60)
}

// SRT renders cues as a SubRip file. Cue text may contain "\n".
func SRT(cues []Segment) string {
	var b strings.Builder
	for i, c := range cues {
		fmt.Fprintf(&b, "%d\n%s --> %s\n%s\n\n", i+1, FormatTimestamp(c.Start, ","), FormatTimestamp(c.End, ","), c.Text)
	}
	return b.String()
}

// VTT renders cues as WebVTT.
func VTT(cues []Segment) string {
	var b strings.Builder
	b.WriteString("WEBVTT\n\n")
	for _, c := range cues {
		fmt.Fprintf(&b, "%s --> %s\n%s\n\n", FormatTimestamp(c.Start, "."), FormatTimestamp(c.End, "."), strings.ReplaceAll(c.Text, "-->", "->"))
	}
	return b.String()
}

// TXT is the plain transcript, one segment per line.
func TXT(segs []Segment) string {
	var b strings.Builder
	for _, s := range segs {
		b.WriteString(collapseSpaces(s.Text))
		b.WriteByte('\n')
	}
	return b.String()
}

// Markdown renders a list with a timestamp before each segment.
func Markdown(title string, segs []Segment) string {
	var b strings.Builder
	if title != "" {
		b.WriteString("# " + strings.ReplaceAll(title, "\n", " ") + "\n\n")
	}
	for _, s := range segs {
		fmt.Fprintf(&b, "- **[%s]** %s\n", FormatClock(s.Start), collapseSpaces(s.Text))
	}
	return b.String()
}

// JSONOut renders the transcript as indented JSON (language and segments with ms times).
func JSONOut(tr *Transcript) []byte {
	segs := tr.Segments
	if segs == nil {
		segs = []Segment{}
	}
	out, _ := json.MarshalIndent(Transcript{Language: tr.Language, Segments: segs}, "", "  ")
	return append(out, '\n')
}

func collapseSpaces(s string) string { return strings.Join(strings.Fields(s), " ") }

// isCJK reports characters written without spaces between words.
func isCJK(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul, unicode.Thai) ||
		(r >= 0x3000 && r <= 0x303F) || (r >= 0xFF00 && r <= 0xFFEF)
}

// noLineStart are closing marks that must not begin a line.
const noLineStart = "，。！？、；：）】》」』”’…,.!?;:)]}%"

// Default line lengths in runes, used when the user leaves the setting on automatic.
const (
	defaultLatinChars = 42
	defaultCJKChars   = 20
)

// DefaultLineChars picks a line length from the script of text.
func DefaultLineChars(text string) int {
	cjk, all := 0, 0
	for _, r := range text {
		if unicode.IsSpace(r) {
			continue
		}
		all++
		if isCJK(r) {
			cjk++
		}
	}
	if all > 0 && cjk*10 >= all*3 {
		return defaultCJKChars
	}
	return defaultLatinChars
}

// tokens splits text into units a line may break between: whole words for
// space-separated scripts (with their trailing space) and single characters for CJK.
func tokens(text string) []string {
	var out []string
	var word strings.Builder
	flush := func() {
		if word.Len() > 0 {
			out = append(out, word.String())
			word.Reset()
		}
	}
	for _, r := range collapseSpaces(text) {
		switch {
		case isCJK(r):
			flush()
			out = append(out, string(r))
		case r == ' ':
			word.WriteRune(r)
			flush()
		default:
			word.WriteRune(r)
		}
	}
	flush()
	return out
}

// WrapLines breaks text into lines of at most max runes (trailing spaces
// excluded). CJK text breaks between any two characters, other text between
// words; a closing punctuation mark never starts a line; a word longer than a
// line is cut. max <= 0 returns the text as one line.
func WrapLines(text string, max int) []string {
	text = collapseSpaces(text)
	if text == "" {
		return nil
	}
	if max <= 0 || utf8.RuneCountInString(text) <= max {
		return []string{text}
	}
	var lines []string
	var cur []rune
	push := func() {
		if l := strings.TrimRight(string(cur), " "); l != "" {
			lines = append(lines, l)
		}
		cur = cur[:0]
	}
	for _, tok := range tokens(text) {
		rs := []rune(tok)
		tokLen := utf8.RuneCountInString(strings.TrimRight(tok, " "))
		curLen := len(cur) // includes a trailing space: the token would follow it
		if curLen > 0 && curLen+tokLen > max {
			// Closing punctuation sticks to the previous line even if it overflows by one.
			if tokLen == 1 && strings.ContainsRune(noLineStart, rs[0]) {
				cur = append(cur, rs...)
				continue
			}
			push()
		}
		for tokLen > max { // a single word longer than a line
			cur = append(cur, rs[:max]...)
			push()
			rs = rs[max:]
			tokLen -= max
		}
		cur = append(cur, rs...)
	}
	push()
	return lines
}

// Cues turns recognised segments into subtitle cues: text is wrapped into
// lines of at most maxChars runes (0 = automatic by script, <0 = no wrapping),
// at most maxLines lines per cue; longer segments are split into several cues
// with the time shared in proportion to text length. Bad times are repaired
// (end after start, no overlap with the next cue).
func Cues(segs []Segment, maxChars, maxLines int) []Segment {
	if maxLines < 1 {
		maxLines = 2
	}
	var out []Segment
	for _, s := range segs {
		text := collapseSpaces(s.Text)
		if text == "" {
			continue
		}
		limit := maxChars
		if limit == 0 {
			limit = DefaultLineChars(text)
		}
		lines := WrapLines(text, limit)
		start, end := s.Start, s.End
		if end <= start {
			end = start + 500
		}
		if len(lines) <= maxLines {
			out = append(out, Segment{Start: start, End: end, Text: strings.Join(lines, "\n")})
			continue
		}
		var groups []string
		var sizes []int
		total := 0
		for i := 0; i < len(lines); i += maxLines {
			g := lines[i:min(i+maxLines, len(lines))]
			n := 0
			for _, l := range g {
				n += utf8.RuneCountInString(l)
			}
			groups = append(groups, strings.Join(g, "\n"))
			sizes = append(sizes, n)
			total += n
		}
		pos, done := start, 0
		for i, g := range groups {
			done += sizes[i]
			next := start + (end-start)*int64(done)/int64(total)
			if i == len(groups)-1 {
				next = end
			}
			out = append(out, Segment{Start: pos, End: next, Text: g})
			pos = next
		}
	}
	for i := 0; i+1 < len(out); i++ {
		if out[i].End > out[i+1].Start && out[i+1].Start > out[i].Start {
			out[i].End = out[i+1].Start
		}
	}
	return out
}
