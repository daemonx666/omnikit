package docqa

import (
	"strings"
	"unicode"
)

// Chunk sizes in runes. A chunk ends near TargetChars at a natural break, never
// beyond MaxChars; the next chunk starts OverlapChars before the end.
const (
	MinChars     = 800
	TargetChars  = 1000
	MaxChars     = 1200
	OverlapChars = 150
)

// Chunk is a passage of a document.
type Chunk struct {
	Text string
	// Page is the 1-based page for paged formats, 0 otherwise.
	Page int
	// Offset is the rune offset of the chunk inside its page (or inside the whole text).
	Offset int
}

// ChunkText splits text (a page, or a whole document with page 0) into overlapping chunks.
func ChunkText(text string, page int) []Chunk {
	r := []rune(text)
	// Trim leading/trailing whitespace but keep offsets relative to the original.
	var out []Chunk
	n := len(r)
	start := 0
	for start < n {
		for start < n && unicode.IsSpace(r[start]) {
			start++
		}
		if start >= n {
			break
		}
		end := n
		if n-start > MaxChars {
			end = breakPoint(r, start)
		}
		piece := strings.TrimSpace(string(r[start:end]))
		if piece != "" {
			out = append(out, Chunk{Text: piece, Page: page, Offset: start})
		}
		if end >= n {
			break
		}
		next := end - OverlapChars
		if next <= start {
			next = end
		}
		start = next
	}
	return out
}

// breakPoint picks where a chunk starting at start ends: the best natural break in
// [start+MinChars, start+MaxChars], preferring paragraph, line, sentence, then space.
func breakPoint(r []rune, start int) int {
	lo, hi := start+MinChars, start+MaxChars
	if hi > len(r) {
		hi = len(r)
	}
	best := func(match func(i int) bool) int {
		// Search outward from the target so the chunk stays near TargetChars.
		t := start + TargetChars
		for d := 0; d <= MaxChars; d++ {
			for _, i := range [2]int{t + d, t - d} {
				if i >= lo && i < hi && match(i) {
					return i + 1
				}
			}
		}
		return -1
	}
	if i := best(func(i int) bool { return r[i] == '\n' && i > 0 && r[i-1] == '\n' }); i > 0 {
		return i
	}
	if i := best(func(i int) bool { return r[i] == '\n' }); i > 0 {
		return i
	}
	if i := best(func(i int) bool { return strings.ContainsRune("。！？.!?；;", r[i]) }); i > 0 {
		return i
	}
	if i := best(func(i int) bool { return unicode.IsSpace(r[i]) || r[i] == '，' || r[i] == ',' }); i > 0 {
		return i
	}
	return start + TargetChars
}

// ChunkDoc chunks pages (keeping page numbers) or, when pages is empty, the whole text.
func ChunkDoc(text string, pages []string) []Chunk {
	if len(pages) == 0 {
		return ChunkText(text, 0)
	}
	var out []Chunk
	for i, p := range pages {
		out = append(out, ChunkText(p, i+1)...)
	}
	return out
}
