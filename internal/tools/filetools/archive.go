package filetools

import (
	"archive/tar"
	"archive/zip"
	"compress/flate"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/daemonx666/omnikit/internal/jobs"
	"github.com/daemonx666/omnikit/internal/outpath"
)

type archiveOptions struct {
	Format  string   `json:"format"`  // zip | targz
	Level   int      `json:"level"`   // 0 (store) .. 9; default 6
	Exclude []string `json:"exclude"` // glob patterns on names or relative paths
	Name    string   `json:"name"`    // archive base name without extension (optional)
}

// DefaultExcludes are on by default in the UI; the tool itself only skips what it is given.
var DefaultExcludes = []string{".DS_Store", "Thumbs.db", "desktop.ini", "__MACOSX"}

type archEntry struct {
	abs, rel string
	info     fs.FileInfo
}

// excluded reports whether rel (slash path) matches a pattern on its base name or full path.
func excluded(rel string, patterns []string) bool {
	base := path.Base(rel)
	for _, p := range patterns {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if ok, _ := path.Match(p, base); ok {
			return true
		}
		if ok, _ := path.Match(p, rel); ok {
			return true
		}
	}
	return false
}

// collectEntries walks the inputs. Each input becomes a top-level name (the base name,
// made unique), so relative structure below it is preserved. Symlinks are skipped.
func collectEntries(ctx context.Context, inputs []string, exclude []string, skip map[string]bool) ([]archEntry, int64, error) {
	var out []archEntry
	var total int64
	used := map[string]bool{}
	for _, in := range inputs {
		in = filepath.Clean(in)
		top := filepath.Base(in)
		name := top
		for i := 2; used[strings.ToLower(name)]; i++ {
			ext := filepath.Ext(top)
			name = fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(top, ext), i, ext)
		}
		used[strings.ToLower(name)] = true
		if excluded(name, exclude) {
			continue
		}
		err := filepath.WalkDir(in, func(p string, d fs.DirEntry, err error) error {
			if cerr := ctx.Err(); cerr != nil {
				return cerr
			}
			if err != nil {
				return err
			}
			if skip[p] {
				return nil
			}
			rel := name
			if p != in {
				r, _ := filepath.Rel(in, p)
				rel = name + "/" + filepath.ToSlash(r)
			}
			if p != in && excluded(rel, exclude) {
				if d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if d.Type()&fs.ModeSymlink != 0 || (!d.IsDir() && !d.Type().IsRegular()) {
				return nil
			}
			fi, err := d.Info()
			if err != nil {
				return err
			}
			if !fi.IsDir() {
				total += fi.Size()
			}
			out = append(out, archEntry{abs: p, rel: rel, info: fi})
			return nil
		})
		if err != nil {
			return nil, 0, err
		}
	}
	return out, total, nil
}

type countingProgress struct {
	total, done int64
	fn          func(float64)
}

func (c *countingProgress) add(n int) {
	c.done += int64(n)
	if c.fn != nil && c.total > 0 {
		c.fn(float64(c.done) / float64(c.total))
	}
}

type progressWriter struct {
	w io.Writer
	c *countingProgress
}

func (p progressWriter) Write(b []byte) (int, error) {
	n, err := p.w.Write(b)
	p.c.add(n)
	return n, err
}

// writeArchive creates a zip or tar.gz of the inputs into w.
func writeArchive(ctx context.Context, w io.Writer, format string, level int, entries []archEntry, total int64, progress func(float64)) error {
	cp := &countingProgress{total: total, fn: progress}
	copyFile := func(dst io.Writer, e archEntry) error {
		f, err := os.Open(e.abs)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = io.Copy(progressWriter{dst, cp}, ctxReader{ctx, f})
		return err
	}
	switch format {
	case "zip":
		zw := zip.NewWriter(w)
		zw.RegisterCompressor(zip.Deflate, func(out io.Writer) (io.WriteCloser, error) {
			return flate.NewWriter(out, level)
		})
		for _, e := range entries {
			if err := ctx.Err(); err != nil {
				return err
			}
			h, err := zip.FileInfoHeader(e.info)
			if err != nil {
				return err
			}
			h.Name = e.rel // Go sets the UTF-8 flag for non-ASCII names
			if e.info.IsDir() {
				h.Name += "/"
				h.Method = zip.Store
				if _, err := zw.CreateHeader(h); err != nil {
					return err
				}
				continue
			}
			if level == 0 {
				h.Method = zip.Store
			} else {
				h.Method = zip.Deflate
			}
			dst, err := zw.CreateHeader(h)
			if err != nil {
				return err
			}
			if err := copyFile(dst, e); err != nil {
				return err
			}
		}
		return zw.Close()
	case "targz":
		gz, err := gzip.NewWriterLevel(w, level)
		if err != nil {
			return err
		}
		tw := tar.NewWriter(gz)
		for _, e := range entries {
			if err := ctx.Err(); err != nil {
				return err
			}
			h, err := tar.FileInfoHeader(e.info, "")
			if err != nil {
				return err
			}
			h.Name = e.rel
			h.Uid, h.Gid, h.Uname, h.Gname = 0, 0, "", ""
			if e.info.IsDir() {
				h.Name += "/"
			}
			if err := tw.WriteHeader(h); err != nil {
				return err
			}
			if e.info.IsDir() {
				continue
			}
			if err := copyFile(tw, e); err != nil {
				return err
			}
		}
		if err := tw.Close(); err != nil {
			return err
		}
		return gz.Close()
	}
	return fmt.Errorf("unknown format %q", format)
}

func archiveTool() jobs.Tool {
	return jobs.Tool{
		ID:    "file.archive",
		Mode:  jobs.Combine,
		Heavy: true,
		Run: func(ctx context.Context, t *jobs.Task) (jobs.Result, error) {
			var o archiveOptions
			if err := t.Decode(&o); err != nil {
				return jobs.Result{}, err
			}
			if o.Format == "" {
				o.Format = "zip"
			}
			if o.Format != "zip" && o.Format != "targz" {
				return jobs.Result{}, fmt.Errorf("unknown format %q", o.Format)
			}
			if o.Level < 0 || o.Level > 9 {
				o.Level = 6
			}
			ext := ".zip"
			if o.Format == "targz" {
				ext = ".tar.gz"
			}
			inputs := t.Inputs
			if len(inputs) == 0 {
				inputs = []string{t.Input}
			}
			for _, in := range inputs {
				if _, err := os.Lstat(in); err != nil {
					return jobs.Result{}, err
				}
			}
			base := strings.TrimSpace(o.Name)
			if base == "" {
				if len(inputs) == 1 {
					b := filepath.Base(inputs[0])
					if fi, err := os.Stat(inputs[0]); err == nil && !fi.IsDir() {
						b = strings.TrimSuffix(b, filepath.Ext(b))
					}
					base = b
				} else {
					base = "Archive"
				}
			}
			if err := ValidateFileName(base); err != nil {
				return jobs.Result{}, fmt.Errorf("archive name: %w", err)
			}
			out := t.Out.Named(inputs[0], base+ext)
			f, err := outpath.Create(out)
			if err != nil {
				return jobs.Result{}, err
			}
			entries, total, err := collectEntries(ctx, inputs, o.Exclude, map[string]bool{f.File.Name(): true, out: true})
			if err != nil {
				f.Abort()
				return jobs.Result{}, err
			}
			if len(entries) == 0 {
				f.Abort()
				return jobs.Result{}, errors.New("nothing to archive")
			}
			if err := writeArchive(ctx, f, o.Format, o.Level, entries, total, t.Progress); err != nil {
				f.Abort()
				return jobs.Result{}, err
			}
			if err := f.Commit(); err != nil {
				return jobs.Result{}, err
			}
			n := 0
			for _, e := range entries {
				if !e.info.IsDir() {
					n++
				}
			}
			return jobs.Result{Outputs: []string{out}, Note: fmt.Sprintf("×%d", n)}, nil
		},
	}
}
