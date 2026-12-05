package filetools

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"compress/bzip2"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/bodgit/sevenzip"
	"github.com/nwaples/rardecode/v2"
	"github.com/ulikunitz/xz"

	"github.com/daemonx666/omnikit/internal/jobs"
	"github.com/daemonx666/omnikit/internal/outpath"
)

type extractOptions struct {
	Password string `json:"password"`
}

// extractLimits protect against archive bombs.
type extractLimits struct {
	MaxBytes   int64 // total extracted bytes
	MaxFiles   int   // entries (files + folders)
	MaxRatio   int64 // extracted / archive size; 0 disables
	RatioFloor int64 // the ratio is only checked once this many bytes were written
}

var defaultLimits = extractLimits{MaxBytes: 20 << 30, MaxFiles: 200000, MaxRatio: 1000, RatioFloor: 256 << 20}

// ErrUnsafePath is returned for entries that would escape the destination.
var ErrUnsafePath = errors.New("unsafe path in archive")

type extractor struct {
	ctx      context.Context
	root     string
	lim      extractLimits
	archSize int64
	bytes    int64
	files    int
	skipped  int // symlinks and hard links, not created on purpose
	declared int64
	single   bool // a compressed single file (gz / bz2 / xz without tar inside)
	progress func(float64)
}

// safeJoin maps an archive entry name to a path inside root, rejecting traversal,
// absolute paths and Windows drive letters. It returns "" for the root itself.
func safeJoin(root, name string) (string, error) {
	n := strings.ReplaceAll(name, "\\", "/")
	if strings.ContainsRune(n, 0) {
		return "", fmt.Errorf("%w: %q", ErrUnsafePath, name)
	}
	if strings.HasPrefix(n, "/") || (len(n) >= 2 && n[1] == ':' && (n[0]|0x20 >= 'a' && n[0]|0x20 <= 'z')) {
		return "", fmt.Errorf("%w: absolute path %q", ErrUnsafePath, name)
	}
	var parts []string
	for _, p := range strings.Split(n, "/") {
		switch p {
		case "", ".":
		case "..":
			return "", fmt.Errorf("%w: %q", ErrUnsafePath, name)
		default:
			parts = append(parts, p)
		}
	}
	if len(parts) == 0 {
		return "", nil
	}
	full := filepath.Join(append([]string{root}, parts...)...)
	rel, err := filepath.Rel(root, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%w: %q", ErrUnsafePath, name)
	}
	return full, nil
}

func (x *extractor) count() error {
	x.files++
	if x.files > x.lim.MaxFiles {
		return fmt.Errorf("archive has too many entries (limit %d)", x.lim.MaxFiles)
	}
	return nil
}

func (x *extractor) addDir(name string) error {
	p, err := safeJoin(x.root, name)
	if err != nil {
		return err
	}
	if p == "" {
		return nil
	}
	if err := x.count(); err != nil {
		return err
	}
	return os.MkdirAll(p, 0o755)
}

// budget checks the total size and ratio after n more bytes are written.
func (x *extractor) budget(n int64) error {
	x.bytes += n
	if x.bytes > x.lim.MaxBytes {
		return fmt.Errorf("archive expands beyond the size limit (%d GB)", x.lim.MaxBytes>>30)
	}
	if x.lim.MaxRatio > 0 && x.archSize > 0 && x.bytes > x.lim.RatioFloor && x.bytes/x.archSize > x.lim.MaxRatio {
		return errors.New("suspicious compression ratio (possible zip bomb)")
	}
	return nil
}

type budgetWriter struct {
	w io.Writer
	x *extractor
}

func (b budgetWriter) Write(p []byte) (int, error) {
	if err := b.x.ctx.Err(); err != nil {
		return 0, err
	}
	if err := b.x.budget(int64(len(p))); err != nil {
		return 0, err
	}
	n, err := b.w.Write(p)
	if b.x.progress != nil && b.x.declared > 0 {
		b.x.progress(float64(b.x.bytes) / float64(b.x.declared))
	}
	return n, err
}

// addFile writes one regular file. declared is the size the header claims (-1 unknown).
func (x *extractor) addFile(name string, mode fs.FileMode, mod time.Time, declared int64, r io.Reader) error {
	p, err := safeJoin(x.root, name)
	if err != nil {
		return err
	}
	if p == "" {
		return nil
	}
	if err := x.count(); err != nil {
		return err
	}
	if declared > 0 && x.bytes+declared > x.lim.MaxBytes {
		return fmt.Errorf("archive expands beyond the size limit (%d GB)", x.lim.MaxBytes>>30)
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	perm := fs.FileMode(0o644)
	if mode&0o111 != 0 {
		perm = 0o755
	}
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	_, err = io.Copy(budgetWriter{f, x}, r)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if !mod.IsZero() {
		os.Chtimes(p, mod, mod)
	}
	return nil
}

func isSymlinkMode(m fs.FileMode) bool { return m&fs.ModeSymlink != 0 }

// ---- formats ----

func (x *extractor) zip(path string) error {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	defer zr.Close()
	var raw []string
	for _, f := range zr.File {
		x.declared += int64(f.UncompressedSize64)
		if f.NonUTF8 {
			raw = append(raw, f.Name)
		}
	}
	if x.declared > x.lim.MaxBytes {
		return fmt.Errorf("archive expands beyond the size limit (%d GB)", x.lim.MaxBytes>>30)
	}
	if len(zr.File) > x.lim.MaxFiles {
		return fmt.Errorf("archive has too many entries (limit %d)", x.lim.MaxFiles)
	}
	var decode func(string) string
	if len(raw) > 0 {
		id := detectEncoding([]byte(strings.Join(raw, "\n")), false)
		if e, err := legacyEncoding(id); err == nil {
			d := e.NewDecoder()
			decode = func(s string) string {
				if out, err := d.String(s); err == nil {
					return out
				}
				return s
			}
		}
	}
	for _, f := range zr.File {
		if err := x.ctx.Err(); err != nil {
			return err
		}
		name := f.Name
		if f.NonUTF8 && decode != nil {
			name = decode(name)
		}
		mode := f.Mode()
		if isSymlinkMode(mode) {
			x.skipped++
			continue
		}
		if f.Flags&1 != 0 {
			return errors.New("password-protected zip files are not supported")
		}
		if mode.IsDir() || strings.HasSuffix(name, "/") {
			if err := x.addDir(name); err != nil {
				return err
			}
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		err = x.addFile(name, mode, f.Modified, int64(f.UncompressedSize64), rc)
		rc.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func (x *extractor) sevenZip(path, password string) error {
	zr, err := sevenzip.OpenReaderWithPassword(path, password)
	if err != nil {
		return pwErr(err, password)
	}
	defer zr.Close()
	for _, f := range zr.File {
		x.declared += int64(f.UncompressedSize)
	}
	if x.declared > x.lim.MaxBytes {
		return fmt.Errorf("archive expands beyond the size limit (%d GB)", x.lim.MaxBytes>>30)
	}
	for _, f := range zr.File {
		if err := x.ctx.Err(); err != nil {
			return err
		}
		mode := f.Mode()
		if isSymlinkMode(mode) {
			x.skipped++
			continue
		}
		if mode.IsDir() {
			if err := x.addDir(f.Name); err != nil {
				return err
			}
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return pwErr(err, password)
		}
		err = x.addFile(f.Name, mode, f.Modified, int64(f.UncompressedSize), rc)
		rc.Close()
		if err != nil {
			return pwErr(err, password)
		}
	}
	return nil
}

func pwErr(err error, password string) error {
	var re *sevenzip.ReadError
	if errors.As(err, &re) && re.Encrypted {
		if password == "" {
			return errors.New("password required")
		}
		return errors.New("wrong password")
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "password") || strings.Contains(msg, "encrypt") || strings.Contains(msg, "checksum") && password != "" {
		if password == "" {
			return errors.New("password required")
		}
		return errors.New("wrong password")
	}
	return err
}

func (x *extractor) rar(path, password string) error {
	opts := []rardecode.Option{rardecode.MaxDictionarySize(1 << 30)}
	if password != "" {
		opts = append(opts, rardecode.Password(password))
	}
	rr, err := rardecode.OpenReader(path, opts...)
	if err != nil {
		return rarErr(err, password)
	}
	defer rr.Close()
	x.archSize = 0 // multi-volume archives: the ratio would be wrong, the absolute caps remain
	for {
		if err := x.ctx.Err(); err != nil {
			return err
		}
		h, err := rr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return rarErr(err, password)
		}
		if h.LinkType != 0 || isSymlinkMode(h.Mode()) {
			x.skipped++
			continue
		}
		if h.IsDir {
			if err := x.addDir(h.Name); err != nil {
				return err
			}
			continue
		}
		if !h.UnKnownSize && h.UnPackedSize > 0 && x.bytes+h.UnPackedSize > x.lim.MaxBytes {
			return fmt.Errorf("archive expands beyond the size limit (%d GB)", x.lim.MaxBytes>>30)
		}
		if err := x.addFile(h.Name, h.Mode(), h.ModificationTime, h.UnPackedSize, rr); err != nil {
			return rarErr(err, password)
		}
	}
}

func rarErr(err error, password string) error {
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "password") || strings.Contains(msg, "encrypted") || strings.Contains(msg, "checksum") && password != "" {
		if password == "" {
			return errors.New("password required")
		}
		return errors.New("wrong password")
	}
	return err
}

func (x *extractor) tar(r io.Reader) error {
	tr := tar.NewReader(r)
	for {
		if err := x.ctx.Err(); err != nil {
			return err
		}
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		switch h.Typeflag {
		case tar.TypeDir:
			if err := x.addDir(h.Name); err != nil {
				return err
			}
		case tar.TypeReg, tar.TypeGNUSparse:
			if err := x.addFile(h.Name, fs.FileMode(h.Mode), h.ModTime, h.Size, tr); err != nil {
				return err
			}
		case tar.TypeSymlink, tar.TypeLink:
			x.skipped++
		default:
			// devices, fifos, pax headers handled by the reader: ignore
		}
	}
}

// ---- detection ----

type archKind int

const (
	kindUnknown archKind = iota
	kindZip
	k7z
	kindRar
	kindTar
	kindGz
	kindBz2
	kindXz
)

func sniff(head []byte, name string) archKind {
	n := strings.ToLower(name)
	switch {
	case len(head) >= 4 && head[0] == 'P' && head[1] == 'K' && (head[2] == 3 || head[2] == 5):
		return kindZip
	case len(head) >= 6 && string(head[:6]) == "7z\xBC\xAF\x27\x1C":
		return k7z
	case len(head) >= 7 && string(head[:7]) == "Rar!\x1A\x07\x00", len(head) >= 8 && string(head[:8]) == "Rar!\x1A\x07\x01\x00":
		return kindRar
	case len(head) >= 2 && head[0] == 0x1f && head[1] == 0x8b:
		return kindGz
	case len(head) >= 3 && string(head[:3]) == "BZh":
		return kindBz2
	case len(head) >= 6 && string(head[:6]) == "\xFD7zXZ\x00":
		return kindXz
	case len(head) >= 262 && string(head[257:262]) == "ustar":
		return kindTar
	}
	switch {
	case strings.HasSuffix(n, ".zip"):
		return kindZip
	case strings.HasSuffix(n, ".7z"):
		return k7z
	case strings.HasSuffix(n, ".rar"):
		return kindRar
	case strings.HasSuffix(n, ".tar"):
		return kindTar
	}
	return kindUnknown
}

var archiveExts = []string{".tar.gz", ".tar.bz2", ".tar.xz", ".tgz", ".tbz2", ".tbz", ".txz", ".zip", ".7z", ".rar", ".tar", ".gz", ".bz2", ".xz"}

// archiveStem strips an archive extension: "a.tar.gz" → "a".
func archiveStem(name string) string {
	l := strings.ToLower(name)
	for _, e := range archiveExts {
		if strings.HasSuffix(l, e) && len(name) > len(e) {
			return name[:len(name)-len(e)]
		}
	}
	return name
}

type extractStats struct {
	Files, Skipped int
	Single         bool
}

// extractArchive unpacks src into the fresh folder root (which must exist and be empty).
func extractArchive(ctx context.Context, src, root, password string, lim extractLimits, progress func(float64)) (res extractStats, err error) {
	f, err := os.Open(src)
	if err != nil {
		return res, err
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return res, err
	}
	head := make([]byte, 512)
	n, _ := io.ReadFull(f, head)
	head = head[:n]
	f.Close()

	x := &extractor{ctx: ctx, root: root, lim: lim, archSize: fi.Size(), progress: progress}
	finish := func(err error) (extractStats, error) {
		return extractStats{Files: x.files, Skipped: x.skipped, Single: x.single}, err
	}
	switch k := sniff(head, filepath.Base(src)); k {
	case kindZip:
		return finish(x.zip(src))
	case k7z:
		return finish(x.sevenZip(src, password))
	case kindRar:
		return finish(x.rar(src, password))
	case kindTar, kindGz, kindBz2, kindXz:
		return finish(x.streamed(src, k, fi.Size()))
	}
	return res, errors.New("unsupported or damaged archive")
}

func (x *extractor) streamed(src string, k archKind, size int64) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	var r io.Reader = &progressReader{r: f, total: size, fn: x.progress}
	switch k {
	case kindGz:
		zr, err := gzip.NewReader(r)
		if err != nil {
			return err
		}
		defer zr.Close()
		r = zr
	case kindBz2:
		r = bzip2.NewReader(r)
	case kindXz:
		xr, err := xz.NewReader(r)
		if err != nil {
			return err
		}
		r = xr
	}
	x.progress = nil // progress comes from the compressed position
	br := bufio.NewReaderSize(r, 1<<16)
	peek, _ := br.Peek(512)
	if k == kindTar || (len(peek) >= 262 && string(peek[257:262]) == "ustar") {
		return x.tar(br)
	}
	// A single compressed file.
	x.single = true
	name := archiveStem(filepath.Base(src))
	if name == filepath.Base(src) {
		name += ".out"
	}
	return x.addFile(name, 0o644, time.Time{}, -1, br)
}

func extractTool() jobs.Tool {
	return jobs.Tool{
		ID:    "file.extract",
		Mode:  jobs.Each,
		Heavy: true,
		Run: func(ctx context.Context, t *jobs.Task) (jobs.Result, error) {
			var o extractOptions
			if err := t.Decode(&o); err != nil {
				return jobs.Result{}, err
			}
			stem := archiveStem(filepath.Base(t.Input))
			final := t.Out.Named(t.Input, stem)
			tmp, err := os.MkdirTemp(filepath.Dir(final), ".omnikit-x-*")
			if err != nil {
				outpath.Release(final)
				return jobs.Result{}, err
			}
			st, err := extractArchive(ctx, t.Input, tmp, o.Password, defaultLimits, t.Progress)
			if err != nil {
				os.RemoveAll(tmp)
				outpath.Release(final)
				return jobs.Result{}, err
			}
			files, skipped := st.Files, st.Skipped
			moveFrom := tmp
			if st.Single {
				if ents, err := os.ReadDir(tmp); err == nil && len(ents) == 1 {
					moveFrom = filepath.Join(tmp, ents[0].Name())
				}
			}
			// One top-level folder: use it directly instead of name/name/.
			if ents, err := os.ReadDir(tmp); err == nil && !st.Single && len(ents) == 1 && ents[0].IsDir() {
				if inner := ents[0].Name(); ValidateFileName(inner) == nil {
					outpath.Release(final)
					final = outpath.Free(filepath.Join(filepath.Dir(final), inner))
					moveFrom = filepath.Join(tmp, inner)
				}
			}
			if err := os.Rename(moveFrom, final); err != nil {
				os.RemoveAll(tmp)
				outpath.Release(final)
				return jobs.Result{}, err
			}
			os.RemoveAll(tmp)
			outpath.Release(final)
			note := fmt.Sprintf("×%d", files)
			if skipped > 0 {
				note += fmt.Sprintf(" (−%d links)", skipped)
			}
			return jobs.Result{Outputs: []string{final}, Note: note}, nil
		},
	}
}
