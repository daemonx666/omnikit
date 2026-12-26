// Package logx writes OmniKit's log to a rotating file in the data folder.
//
// Privacy rule: logs never contain file paths, file names, file contents,
// clipboard contents, AI prompts or replies, or secrets. Log a file with
// File(path), which records only its extension and size, and pass error text
// that may mention paths through Scrub. As a safety net every line is written
// with the user's home folder replaced by "~".
package logx

import (
	"bytes"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
)

// FileName is the current log file; rotated copies get ".1", ".2".
const FileName = "omnikit.log"

// Defaults for the rotating writer.
const (
	MaxSize = 5 << 20 // bytes per file
	Keep    = 2       // rotated files kept besides the current one
)

var (
	mu     sync.Mutex
	logDir string
)

// Dir returns the folder Setup writes to, or "" if file logging is off.
func Dir() string {
	mu.Lock()
	defer mu.Unlock()
	return logDir
}

// Setup makes the default slog logger write Info and above to dir/omnikit.log
// (rotated at MaxSize) and to stderr. If the folder cannot be used it logs to
// stderr only and returns the error. Call the returned function on exit.
func Setup(dir string) (closeFn func() error, err error) {
	var w io.Writer = os.Stderr
	closeFn = func() error { return nil }
	r, err := NewRotator(filepath.Join(dir, FileName), MaxSize, Keep)
	if err == nil {
		w = io.MultiWriter(r, os.Stderr)
		closeFn = r.Close
		mu.Lock()
		logDir = dir
		mu.Unlock()
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(w, &slog.HandlerOptions{Level: slog.LevelInfo})))
	return closeFn, err
}

// File describes a file for the log by extension and size only, never its name.
func File(path string) slog.Attr {
	ext := strings.ToLower(filepath.Ext(path))
	if ext == "" {
		ext = "(none)"
	}
	attrs := []any{slog.String("ext", ext)}
	if fi, err := os.Stat(path); err == nil {
		if fi.IsDir() {
			attrs = []any{slog.String("ext", "(folder)")}
		} else {
			attrs = append(attrs, slog.Int64("size", fi.Size()))
		}
	}
	return slog.Group("file", attrs...)
}

// Scrub replaces each of paths (and its base name) in s with "<file.ext>", and
// the home folder with "~". Use it on error text before logging it.
func Scrub(s string, paths ...string) string {
	for _, p := range paths {
		if p == "" {
			continue
		}
		label := "<file" + strings.ToLower(filepath.Ext(p)) + ">"
		s = strings.ReplaceAll(s, p, label)
		if b := filepath.Base(p); len(b) > 2 {
			s = strings.ReplaceAll(s, b, label)
		}
	}
	return string(scrubHome([]byte(s)))
}

var homeForms = func() [][]byte {
	home, err := os.UserHomeDir()
	if err != nil || len(home) < 3 {
		return nil
	}
	forms := []string{home}
	if runtime.GOOS == "windows" || strings.Contains(home, `\`) {
		forms = append(forms,
			strings.ReplaceAll(home, `\`, `\\`), // quoted by the text handler
			strings.ReplaceAll(home, `\`, `/`),
		)
	}
	out := make([][]byte, len(forms))
	for i, f := range forms {
		out[i] = []byte(f)
	}
	return out
}()

func scrubHome(b []byte) []byte {
	for _, h := range homeForms {
		b = bytes.ReplaceAll(b, h, []byte("~"))
	}
	return b
}

// Rotator is an io.Writer that appends to a file and rotates it by size.
type Rotator struct {
	mu   sync.Mutex
	path string
	max  int64
	keep int
	f    *os.File
	size int64
}

// NewRotator opens (or creates) path for appending.
func NewRotator(path string, max int64, keep int) (*Rotator, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	r := &Rotator{path: path, max: max, keep: keep}
	if err := r.open(); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *Rotator) open() error {
	f, err := os.OpenFile(r.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return err
	}
	r.f, r.size = f, fi.Size()
	return nil
}

// Write writes p (with the home folder scrubbed), rotating first if p would
// push the file past the size limit.
func (r *Rotator) Write(p []byte) (int, error) {
	n := len(p)
	p = scrubHome(p)
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.f == nil {
		return 0, os.ErrClosed
	}
	if r.size > 0 && r.size+int64(len(p)) > r.max {
		if err := r.rotate(); err != nil {
			return 0, err
		}
	}
	m, err := r.f.Write(p)
	r.size += int64(m)
	if err != nil {
		return m, err
	}
	return n, nil
}

func (r *Rotator) rotate() error {
	r.f.Close()
	r.f = nil
	os.Remove(r.path + "." + strconv.Itoa(r.keep))
	for i := r.keep - 1; i >= 1; i-- {
		os.Rename(r.path+"."+strconv.Itoa(i), r.path+"."+strconv.Itoa(i+1))
	}
	if r.keep > 0 {
		os.Rename(r.path, r.path+".1")
	} else {
		os.Remove(r.path)
	}
	return r.open()
}

// Close closes the file.
func (r *Rotator) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.f == nil {
		return nil
	}
	err := r.f.Close()
	r.f = nil
	return err
}
