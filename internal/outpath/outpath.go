// Package outpath decides where a tool writes its output and writes it safely.
//
// Rules shared by every file tool:
//   - Output goes beside the source file, or into the folder chosen in Settings
//     (or for this run in the tool's panel).
//   - An existing file is never overwritten: "photo.jpg" becomes "photo (2).jpg".
//   - Files are written to a temporary name in the target folder and renamed when
//     complete, so a failed or cancelled job never leaves a half-written file.
package outpath

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Policy says where outputs go.
type Policy struct {
	// Folder is the output folder. Empty means "beside the source file".
	Folder string
}

// reserved tracks names handed out but not yet written, so two jobs running at
// the same time never pick the same free name.
var (
	mu       sync.Mutex
	reserved = map[string]bool{}
)

// Dir returns the folder an output for input should go into.
func (p Policy) Dir(input string) string {
	if p.Folder != "" {
		return p.Folder
	}
	return filepath.Dir(input)
}

// For returns a free output path for input.
// suffix is added to the base name ("-compressed"); ext replaces the extension
// when not empty (".webp"). Example: For("/a/b.png", "-small", ".webp") → "/a/b-small.webp".
func (p Policy) For(input, suffix, ext string) string {
	base := filepath.Base(input)
	oldExt := filepath.Ext(base)
	stem := strings.TrimSuffix(base, oldExt)
	if ext == "" {
		ext = oldExt
	}
	return p.Named(input, stem+suffix+ext)
}

// Named returns a free path for a file called name in the output folder for input.
func (p Policy) Named(input, name string) string {
	return Free(filepath.Join(p.Dir(input), name))
}

// Free returns path, or "path (2)", "path (3)"… if it already exists or is reserved.
// The returned name is reserved until Release is called (Write and Commit do that).
func Free(path string) string {
	mu.Lock()
	defer mu.Unlock()
	ext := filepath.Ext(path)
	stem := strings.TrimSuffix(path, ext)
	// Keep ".tar.gz" together.
	if strings.HasSuffix(strings.ToLower(stem), ".tar") {
		ext = stem[len(stem)-4:] + ext
		stem = stem[:len(stem)-4]
	}
	candidate := path
	for i := 2; ; i++ {
		if !reserved[candidate] {
			if _, err := os.Lstat(candidate); errors.Is(err, os.ErrNotExist) {
				reserved[candidate] = true
				return candidate
			}
		}
		candidate = fmt.Sprintf("%s (%d)%s", stem, i, ext)
	}
}

// Release frees a name reserved by Free without writing it.
func Release(path string) {
	mu.Lock()
	delete(reserved, path)
	mu.Unlock()
}

// Write writes data to path atomically (temp file + rename) and releases the reservation.
func Write(path string, data []byte) error {
	f, err := Create(path)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Abort()
		return err
	}
	return f.Commit()
}

// File is an output being written. Call Commit when done or Abort on failure.
type File struct {
	*os.File
	final string
	done  bool
}

// Create opens a temporary file next to path. Commit renames it to path.
func Create(path string) (*File, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		Release(path)
		return nil, err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".omnikit-*.part")
	if err != nil {
		Release(path)
		return nil, err
	}
	return &File{File: f, final: path}, nil
}

// Path is the final path the file will have after Commit.
func (f *File) Path() string { return f.final }

// Commit closes the file and moves it into place. It refuses to replace an
// existing file (another program may have created one since Free).
func (f *File) Commit() error {
	if f.done {
		return nil
	}
	f.done = true
	defer Release(f.final)
	if err := f.File.Close(); err != nil {
		os.Remove(f.File.Name())
		return err
	}
	if _, err := os.Lstat(f.final); err == nil {
		os.Remove(f.File.Name())
		return fmt.Errorf("%s already exists", filepath.Base(f.final))
	}
	if err := os.Rename(f.File.Name(), f.final); err != nil {
		os.Remove(f.File.Name())
		return err
	}
	return nil
}

// Abort closes and deletes the temporary file. Safe to call after Commit (no-op).
func (f *File) Abort() {
	if f.done {
		return
	}
	f.done = true
	f.File.Close()
	os.Remove(f.File.Name())
	Release(f.final)
}
