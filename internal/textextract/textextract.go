// Package textextract reads plain text out of documents for the AI tools
// (summarize, chat with files). Supported formats are listed by Exts.
//
// The API here is stable; formats are added behind it.
package textextract

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
)

// Doc is the text of one file.
type Doc struct {
	Path  string `json:"path"`
	Title string `json:"title"`
	// Text is the whole document. For paged formats it is the pages joined by "\n\n".
	Text string `json:"text"`
	// Pages holds per-page text for paged formats (PDF), nil otherwise.
	Pages []string `json:"pages,omitempty"`
	// Truncated is true when the file was longer than MaxChars and was cut.
	Truncated bool `json:"truncated"`
}

// MaxFileBytes caps the size of a file that is read.
const MaxFileBytes = 200 << 20

// MaxChars caps the extracted text (runes).
const MaxChars = 5_000_000

// ErrUnsupported is returned for file types that cannot be read.
var ErrUnsupported = errors.New("TEXT_UNSUPPORTED")

// ErrNoText is returned when a document has no extractable text (e.g. a scanned PDF).
var ErrNoText = errors.New("TEXT_EMPTY")

// plainExts are read as text files.
var plainExts = []string{".txt", ".md", ".markdown", ".csv", ".tsv", ".json", ".log", ".xml", ".yaml", ".yml", ".ini", ".srt", ".vtt"}

// extractors maps an extension to a reader for richer formats.
var extractors = map[string]func(ctx context.Context, path string) (Doc, error){}

// Exts lists the supported extensions (lower case, with the dot).
func Exts() []string {
	out := slices.Clone(plainExts)
	for e := range extractors {
		out = append(out, e)
	}
	slices.Sort(out)
	return out
}

// Supported reports whether path has a supported extension.
func Supported(path string) bool {
	return slices.Contains(Exts(), strings.ToLower(filepath.Ext(path)))
}

// File extracts the text of path.
func File(ctx context.Context, path string) (Doc, error) {
	st, err := os.Stat(path)
	if err != nil {
		return Doc{}, err
	}
	if st.IsDir() {
		return Doc{}, fmt.Errorf("%s is a folder", path)
	}
	if st.Size() > MaxFileBytes {
		return Doc{}, fmt.Errorf("%s is larger than %d MB", filepath.Base(path), MaxFileBytes>>20)
	}
	ext := strings.ToLower(filepath.Ext(path))
	var d Doc
	switch {
	case extractors[ext] != nil:
		d, err = extractors[ext](ctx, path)
	case slices.Contains(plainExts, ext):
		d, err = plain(path)
	default:
		return Doc{}, ErrUnsupported
	}
	if err != nil {
		return Doc{}, err
	}
	d.Path = path
	if d.Title == "" {
		d.Title = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	d.Text, d.Truncated = clip(d.Text)
	if strings.TrimSpace(d.Text) == "" {
		return d, ErrNoText
	}
	return d, nil
}

func plain(path string) (Doc, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Doc{}, err
	}
	return Doc{Text: decode(b)}, nil
}

func clip(s string) (string, bool) {
	if utf8.RuneCountInString(s) <= MaxChars {
		return s, false
	}
	n := 0
	for i := range s {
		if n == MaxChars {
			return s[:i], true
		}
		n++
	}
	return s, false
}
