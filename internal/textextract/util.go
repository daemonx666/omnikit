package textextract

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
)

// Limits that guard against zip bombs and absurd documents.
const (
	maxEntryBytes = 128 << 20 // one decompressed XML/HTML part
	maxTotalBytes = 512 << 20 // everything read from one archive
	maxZipEntries = 20000
)

var errTooLarge = errors.New("document is too large to read safely")

// archive reads parts of a zip container with a decompressed-size budget.
type archive struct {
	zr     *zip.ReadCloser
	files  map[string]*zip.File
	budget int64
}

func openArchive(path string) (*archive, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, fmt.Errorf("cannot open document: %w", err)
	}
	if len(zr.File) > maxZipEntries {
		zr.Close()
		return nil, errTooLarge
	}
	a := &archive{zr: zr, files: map[string]*zip.File{}, budget: maxTotalBytes}
	for _, f := range zr.File {
		a.files[f.Name] = f
	}
	return a, nil
}

func (a *archive) Close() { a.zr.Close() }

// names returns the part names with the given prefix and suffix.
func (a *archive) names(prefix, suffix string) []string {
	var out []string
	for _, f := range a.zr.File {
		if strings.HasPrefix(f.Name, prefix) && strings.HasSuffix(f.Name, suffix) {
			out = append(out, f.Name)
		}
	}
	return out
}

// read returns a part's bytes; missing parts return nil, nil.
func (a *archive) read(name string) ([]byte, error) {
	f := a.files[name]
	if f == nil {
		return nil, nil
	}
	if f.UncompressedSize64 > maxEntryBytes {
		return nil, errTooLarge
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	limit := int64(maxEntryBytes)
	if a.budget < limit {
		limit = a.budget
	}
	b, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, errTooLarge
	}
	a.budget -= int64(len(b))
	return b, nil
}

var (
	blankLines = regexp.MustCompile(`\n{3,}`)
)

// tidy normalizes line endings and collapses runs of blank lines.
func tidy(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " \t ")
	}
	return strings.TrimSpace(blankLines.ReplaceAllString(strings.Join(lines, "\n"), "\n\n"))
}

// roomy reports whether b already holds more than the text limit allows, so
// loops can stop early on huge documents.
func roomy(b *strings.Builder) bool { return b.Len() > MaxChars*4 }
