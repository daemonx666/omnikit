package aitools

import (
	"context"
	"errors"
	"path/filepath"
	"unicode/utf8"

	"github.com/daemonx666/omnikit/internal/textextract"
)

// AiFileText is the text read from one file.
type AiFileText struct {
	Path      string `json:"path"`
	Name      string `json:"name"`
	Title     string `json:"title"`
	Text      string `json:"text"`
	Chars     int    `json:"chars"`
	Truncated bool   `json:"truncated"`
	// Error is a short code or message: TEXT_UNSUPPORTED, TEXT_EMPTY, PDF_PASSWORD_REQUIRED, or the system's message. Empty on success.
	Error string `json:"error"`
}

// AiTextExtract reads the text of each file (a dropped or picked path). Failures are reported per file in Error, never as a call error.
func (s *Service) AiTextExtract(paths []string) []AiFileText {
	return extractFiles(context.Background(), paths, textextract.File)
}

// AiTextExts lists the file extensions AiTextExtract can read (lower case, with the dot).
func (s *Service) AiTextExts() []string { return textextract.Exts() }

type fileReader func(ctx context.Context, path string) (textextract.Doc, error)

func extractFiles(ctx context.Context, paths []string, read fileReader) []AiFileText {
	out := make([]AiFileText, 0, len(paths))
	seen := map[string]bool{}
	for _, p := range paths {
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		item := AiFileText{Path: p, Name: filepath.Base(p)}
		d, err := read(ctx, p)
		switch {
		case err == nil:
		case errors.Is(err, textextract.ErrUnsupported):
			item.Error = "TEXT_UNSUPPORTED"
		case errors.Is(err, textextract.ErrNoText):
			item.Error = "TEXT_EMPTY"
		case errors.Is(err, textextract.ErrPassword):
			item.Error = "PDF_PASSWORD_REQUIRED"
		default:
			item.Error = err.Error()
		}
		if err == nil || errors.Is(err, textextract.ErrNoText) {
			item.Title = d.Title
			item.Text = d.Text
			item.Chars = utf8.RuneCountInString(d.Text)
			item.Truncated = d.Truncated
		}
		out = append(out, item)
	}
	return out
}
