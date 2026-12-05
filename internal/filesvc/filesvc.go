package filesvc

import (
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/daemonx666/omnikit/internal/imageio"
	"github.com/daemonx666/omnikit/internal/platform"
)

// FileInfo describes a local file for file lists.
type FileInfo struct {
	Path    string `json:"path"`
	Name    string `json:"name"`
	Ext     string `json:"ext"` // lowercase, without the dot
	Size    int64  `json:"size"`
	ModTime int64  `json:"modTime"` // Unix milliseconds
	IsDir   bool   `json:"isDir"`
}

// Filter is one entry in the open dialog's file type list.
type Filter struct {
	Name string   `json:"name"`
	Exts []string `json:"exts"` // without dots, e.g. ["jpg","png"]
}

// OpenOptions configures OpenFiles.
type OpenOptions struct {
	Title    string   `json:"title"`
	Filters  []Filter `json:"filters"`
	Multiple bool     `json:"multiple"`
}

// MaxExpand caps how many files one drop or folder can add.
const MaxExpand = 10000

func info(path string, fi fs.FileInfo) FileInfo {
	return FileInfo{
		Path:    path,
		Name:    fi.Name(),
		Ext:     strings.ToLower(strings.TrimPrefix(filepath.Ext(fi.Name()), ".")),
		Size:    fi.Size(),
		ModTime: fi.ModTime().UnixMilli(),
		IsDir:   fi.IsDir(),
	}
}

func window() application.Window { return application.Get().Window.Current() }

// OpenFiles shows the native open dialog. Returns nil if cancelled.
func (s *Service) OpenFiles(opts OpenOptions) ([]string, error) {
	dlg := application.Get().Dialog.OpenFile().
		CanChooseFiles(true).
		CanChooseDirectories(false)
	if opts.Title != "" {
		dlg = dlg.SetTitle(opts.Title)
	}
	for _, f := range opts.Filters {
		var pats []string
		for _, e := range f.Exts {
			pats = append(pats, "*."+strings.TrimPrefix(e, "."))
		}
		if len(pats) > 0 {
			dlg = dlg.AddFilter(f.Name, strings.Join(pats, ";"))
		}
	}
	if w := window(); w != nil {
		dlg = dlg.AttachToWindow(w)
	}
	if opts.Multiple {
		return dlg.PromptForMultipleSelection()
	}
	p, err := dlg.PromptForSingleSelection()
	if err != nil || p == "" {
		return nil, err
	}
	return []string{p}, nil
}

// SelectFolder lets the user choose a folder. Returns "" if cancelled.
func (s *Service) SelectFolder(title string) (string, error) {
	dlg := application.Get().Dialog.OpenFile().
		CanChooseFiles(false).
		CanChooseDirectories(true).
		CanCreateDirectories(true)
	if title != "" {
		dlg = dlg.SetTitle(title)
	}
	if w := window(); w != nil {
		dlg = dlg.AttachToWindow(w)
	}
	return dlg.PromptForSingleSelection()
}

// Expand turns dropped or picked paths into a file list: folders are walked
// (recursively when recursive is true), hidden files are skipped, and when exts
// is not empty only those extensions are kept. Duplicates are removed.
// When keepDirs is true, folders themselves are returned instead of being walked
// (for tools that take folders, like Archive or Duplicate Finder).
func (s *Service) Expand(paths []string, exts []string, recursive bool, keepDirs bool) ([]FileInfo, error) {
	return Expand(paths, exts, recursive, keepDirs)
}

// Expand is the logic behind Service.Expand.
func Expand(paths []string, exts []string, recursive bool, keepDirs bool) ([]FileInfo, error) {
	want := map[string]bool{}
	for _, e := range exts {
		want[strings.ToLower(strings.TrimPrefix(e, "."))] = true
	}
	seen := map[string]bool{}
	var out []FileInfo
	add := func(p string, fi fs.FileInfo) bool {
		if seen[p] {
			return true
		}
		it := info(p, fi)
		if !it.IsDir && len(want) > 0 && !want[it.Ext] {
			return true
		}
		seen[p] = true
		out = append(out, it)
		return len(out) < MaxExpand
	}
	for _, p := range paths {
		p = filepath.Clean(p)
		fi, err := os.Stat(p)
		if err != nil {
			continue
		}
		if !fi.IsDir() || keepDirs {
			if !add(p, fi) {
				break
			}
			continue
		}
		stop := errors.New("stop")
		err = filepath.WalkDir(p, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil // unreadable entry: skip
			}
			name := d.Name()
			if path != p && strings.HasPrefix(name, ".") {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if d.IsDir() {
				if path != p && !recursive {
					return filepath.SkipDir
				}
				return nil
			}
			if !d.Type().IsRegular() {
				return nil
			}
			fi, err := d.Info()
			if err != nil {
				return nil
			}
			if !add(path, fi) {
				return stop
			}
			return nil
		})
		if errors.Is(err, stop) {
			break
		}
	}
	return out, nil
}

// Stat returns information about one path.
func (s *Service) Stat(path string) (FileInfo, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return FileInfo{}, err
	}
	return info(path, fi), nil
}

// Thumbnail returns a small JPEG data URL for an image file (size = longest side in px).
func (s *Service) Thumbnail(path string, size int) (string, error) {
	if size <= 0 || size > 1024 {
		size = 96
	}
	return imageio.Thumbnail(path, size)
}

// Reveal shows the file in Finder / Explorer.
func (s *Service) Reveal(path string) error { return platform.Reveal(path) }

// Open opens the file with its default application.
func (s *Service) Open(path string) error { return platform.Open(path) }

// ReadFile returns a file's bytes as Base64 for editor tools that work in the
// WebView (crop, annotate). Refuses files larger than maxBytes (default 200 MB).
func (s *Service) ReadFile(path string, maxBytes int64) (string, error) {
	if maxBytes <= 0 {
		maxBytes = 200 << 20
	}
	fi, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if fi.Size() > maxBytes {
		return "", fmt.Errorf("file is too large (%d MB, limit %d MB)", fi.Size()>>20, maxBytes>>20)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(data), nil
}

// WriteFileTo writes Base64 data to a path the user already chose through a
// dialog in this session, refusing to overwrite unless overwrite is true.
func (s *Service) WriteFileTo(path string, data string, overwrite bool) error {
	raw, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return fmt.Errorf("decode data: %w", err)
	}
	if !filepath.IsAbs(path) {
		return errors.New("path must be absolute")
	}
	if _, err := os.Lstat(path); err == nil && !overwrite {
		return fmt.Errorf("%s already exists", filepath.Base(path))
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".omnikit-*.part")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	tmp.Close()
	return os.Rename(tmp.Name(), path)
}

// Trash moves files to the Trash / Recycle Bin. Returns the paths that failed, with reasons.
func (s *Service) Trash(paths []string) map[string]string {
	failed := map[string]string{}
	for _, p := range slices.Compact(slices.Sorted(slices.Values(paths))) {
		if err := platform.Trash(p); err != nil {
			failed[p] = err.Error()
		}
	}
	return failed
}
