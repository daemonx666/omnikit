package filetools

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/daemonx666/omnikit/internal/platform"
)

// DupesEvent carries scan progress to the front end.
const DupesEvent = "filetools:dupes"

// DupeOptions configures a scan.
type DupeOptions struct {
	Dirs          []string `json:"dirs"`
	MinSize       int64    `json:"minSize"`       // bytes; files smaller are ignored (0 = skip empty files only)
	IncludeHidden bool     `json:"includeHidden"` // files and folders starting with "."
	Exts          []string `json:"exts"`          // without dots; empty = every type
}

// DupeFile is one copy.
type DupeFile struct {
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	ModTime int64  `json:"modTime"` // Unix ms
}

// DupeGroup is a set of identical files.
type DupeGroup struct {
	Size  int64      `json:"size"`
	Hash  string     `json:"hash"`
	Files []DupeFile `json:"files"`
}

// DupeResult is the scan outcome.
type DupeResult struct {
	Groups    []DupeGroup `json:"groups"`
	Wasted    int64       `json:"wasted"` // bytes that deleting all but one copy of every group would free
	Scanned   int         `json:"scanned"`
	Cancelled bool        `json:"cancelled"`
}

// DupeProgress is the event payload.
type DupeProgress struct {
	Phase   string `json:"phase"` // walk | size | partial | full
	Done    int    `json:"done"`
	Total   int    `json:"total"`
	Current string `json:"current,omitempty"`
}

type dupeCand struct {
	DupeFile
	fi fs.FileInfo
}

const partialSize = 64 << 10

func hashPrefix(ctx context.Context, path string, n int64) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	var r io.Reader = f
	if n > 0 {
		r = io.LimitReader(f, n)
	}
	if _, err := io.Copy(h, ctxReader{ctx, r}); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// findDuplicates groups files by size, then by a hash of the first 64 KB, then by full SHA-256.
func findDuplicates(ctx context.Context, o DupeOptions, progress func(DupeProgress)) (DupeResult, error) {
	if progress == nil {
		progress = func(DupeProgress) {}
	}
	exts := map[string]bool{}
	for _, e := range o.Exts {
		exts[strings.ToLower(strings.TrimPrefix(e, "."))] = true
	}
	minSize := o.MinSize
	if minSize < 1 {
		minSize = 1
	}
	bySize := map[int64][]dupeCand{}
	scanned := 0
	seenDir := map[string]bool{}
	for _, root := range o.Dirs {
		root = filepath.Clean(root)
		if seenDir[root] {
			continue
		}
		seenDir[root] = true
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if cerr := ctx.Err(); cerr != nil {
				return cerr
			}
			if err != nil {
				if d != nil && d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			name := d.Name()
			if p != root && !o.IncludeHidden && strings.HasPrefix(name, ".") {
				if d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if !d.Type().IsRegular() {
				return nil // folders, symlinks, devices
			}
			if len(exts) > 0 && !exts[strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))] {
				return nil
			}
			fi, err := d.Info()
			if err != nil || fi.Size() < minSize {
				return nil
			}
			scanned++
			if scanned%200 == 0 {
				progress(DupeProgress{Phase: "walk", Done: scanned, Current: p})
			}
			bySize[fi.Size()] = append(bySize[fi.Size()], dupeCand{DupeFile{p, fi.Size(), fi.ModTime().UnixMilli()}, fi})
			return nil
		})
		if err != nil {
			if ctx.Err() != nil {
				return DupeResult{Scanned: scanned, Cancelled: true}, nil
			}
			return DupeResult{}, err
		}
	}

	// Same file reached twice (overlapping folders) or hard links: not duplicates of each other.
	var sized [][]dupeCand
	for _, c := range bySize {
		var uniq []dupeCand
		for _, x := range c {
			if !slices.ContainsFunc(uniq, func(u dupeCand) bool { return os.SameFile(u.fi, x.fi) }) {
				uniq = append(uniq, x)
			}
		}
		if len(uniq) > 1 {
			sized = append(sized, uniq)
		}
	}
	total := 0
	for _, g := range sized {
		total += len(g)
	}
	progress(DupeProgress{Phase: "size", Done: scanned, Total: scanned})

	cancelled := func() DupeResult { return DupeResult{Scanned: scanned, Cancelled: true} }
	done := 0
	step := func(phase, cur string) {
		done++
		if done%20 == 0 || done == total {
			progress(DupeProgress{Phase: phase, Done: done, Total: total, Current: cur})
		}
	}

	// Pass 2: first 64 KB .
	type pkey struct {
		size int64
		hash string
	}
	partial := map[pkey][]dupeCand{}
	for _, g := range sized {
		for _, c := range g {
			if ctx.Err() != nil {
				return cancelled(), nil
			}
			h, err := hashPrefix(ctx, c.Path, partialSize)
			step("partial", c.Path)
			if err != nil {
				if ctx.Err() != nil {
					return cancelled(), nil
				}
				continue // unreadable: leave it out
			}
			partial[pkey{c.Size, h}] = append(partial[pkey{c.Size, h}], c)
		}
	}
	var cands [][]dupeCand
	total = 0
	for _, g := range partial {
		if len(g) > 1 {
			cands = append(cands, g)
			total += len(g)
		}
	}
	done = 0

	// Pass 3: full SHA-256.
	var groups []DupeGroup
	for _, g := range cands {
		full := map[string][]DupeFile{}
		for _, c := range g {
			if ctx.Err() != nil {
				return cancelled(), nil
			}
			h, err := hashPrefix(ctx, c.Path, 0)
			step("full", c.Path)
			if err != nil {
				if ctx.Err() != nil {
					return cancelled(), nil
				}
				continue
			}
			full[h] = append(full[h], c.DupeFile)
		}
		for h, files := range full {
			if len(files) > 1 {
				sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
				groups = append(groups, DupeGroup{Size: files[0].Size, Hash: h, Files: files})
			}
		}
	}
	var wasted int64
	for _, g := range groups {
		wasted += g.Size * int64(len(g.Files)-1)
	}
	sort.Slice(groups, func(i, j int) bool {
		wi, wj := groups[i].Size*int64(len(groups[i].Files)-1), groups[j].Size*int64(len(groups[j].Files)-1)
		if wi != wj {
			return wi > wj
		}
		return groups[i].Hash < groups[j].Hash
	})
	return DupeResult{Groups: groups, Wasted: wasted, Scanned: scanned}, nil
}

// FindDuplicates scans folders for identical files. It blocks until done and emits
// "filetools:dupes" progress events; CancelDuplicates stops it.
func (s *Service) FindDuplicates(o DupeOptions) (DupeResult, error) {
	if len(o.Dirs) == 0 {
		return DupeResult{}, errors.New("no folders")
	}
	s.scanMu.Lock()
	if s.scanCancel != nil {
		s.scanMu.Unlock()
		return DupeResult{}, errors.New("a scan is already running")
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.scanCancel = cancel
	s.scanMu.Unlock()
	defer func() {
		cancel()
		s.scanMu.Lock()
		s.scanCancel = nil
		s.scanMu.Unlock()
	}()
	emit := func(p DupeProgress) {
		if app := application.Get(); app != nil {
			app.Event.Emit(DupesEvent, p)
		}
	}
	return findDuplicates(ctx, o, emit)
}

// CancelDuplicates stops a running scan.
func (s *Service) CancelDuplicates() {
	s.scanMu.Lock()
	if s.scanCancel != nil {
		s.scanCancel()
	}
	s.scanMu.Unlock()
}

// DupeTrash is one group's deletion request: All are the copies the scan found, Delete
// are the ones to move to the Trash. At least one copy of All must stay.
type DupeTrash struct {
	All    []string `json:"all"`
	Delete []string `json:"delete"`
}

// DupeTrashResult says what happened.
type DupeTrashResult struct {
	Trashed int64             `json:"trashed"` // files moved
	Freed   int64             `json:"freed"`   // bytes
	Failed  map[string]string `json:"failed"`
}

// TrashDuplicates moves the chosen copies to the Trash / Recycle Bin (never deletes
// permanently). It refuses a group where every copy would go, or where a kept copy has vanished.
func (s *Service) TrashDuplicates(groups []DupeTrash) (DupeTrashResult, error) {
	for _, g := range groups {
		if err := checkTrashGroup(g); err != nil {
			return DupeTrashResult{}, err
		}
	}
	res := DupeTrashResult{Failed: map[string]string{}}
	for _, g := range groups {
		for _, p := range g.Delete {
			fi, err := os.Lstat(p)
			if err != nil {
				res.Failed[p] = err.Error()
				continue
			}
			if err := platform.Trash(p); err != nil {
				res.Failed[p] = err.Error()
				continue
			}
			res.Trashed++
			res.Freed += fi.Size()
		}
	}
	return res, nil
}

func checkTrashGroup(g DupeTrash) error {
	if len(g.Delete) == 0 {
		return nil
	}
	del := map[string]bool{}
	for _, p := range g.Delete {
		if !slices.Contains(g.All, p) {
			return fmt.Errorf("%s is not part of the group", filepath.Base(p))
		}
		del[p] = true
	}
	kept := 0
	for _, p := range g.All {
		if del[p] {
			continue
		}
		if fi, err := os.Lstat(p); err == nil && fi.Mode().IsRegular() {
			kept++
		}
	}
	if kept == 0 {
		return errors.New("every copy of a group is selected; at least one must stay")
	}
	return nil
}
