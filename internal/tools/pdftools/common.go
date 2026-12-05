package pdftools

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

// Errors the front end recognises by prefix (it shows a password field).
var (
	ErrPasswordRequired = errors.New("PASSWORD_REQUIRED: this PDF is protected, enter its password")
	ErrPasswordWrong    = errors.New("PASSWORD_WRONG: the password is wrong")
)

// maxPDFBytes bounds what a tool reads into memory.
const maxPDFBytes = 1 << 30

// newConf returns a pdfcpu configuration that touches no files outside the job
// (no config folder in the user's home) and uses password for encrypted input.
func newConf(password string, cmd model.CommandMode) *model.Configuration {
	c := model.NewStatelessConfiguration()
	c.UserPW = password
	c.OwnerPW = password
	c.Cmd = cmd
	return c
}

// mapPDFErr turns library errors into readable ones.
func mapPDFErr(err error, password string) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	if errors.Is(err, pdfcpu.ErrPermissionDenied) {
		return fmt.Errorf("the PDF's permissions do not allow this (%w)", err)
	}
	s := strings.ToLower(err.Error())
	if strings.Contains(s, "password") || strings.Contains(s, "is encrypted") || strings.Contains(s, "pw") && strings.Contains(s, "encrypt") {
		if password == "" {
			return ErrPasswordRequired
		}
		return ErrPasswordWrong
	}
	return err
}

func readPDFFile(path string) ([]byte, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if fi.IsDir() {
		return nil, errors.New("is a folder")
	}
	if fi.Size() > maxPDFBytes {
		return nil, errors.New("file is too large")
	}
	return os.ReadFile(path)
}

// readContext reads, validates and optimizes a PDF held in memory.
func readContext(ctx context.Context, data []byte, password string, cmd model.CommandMode) (*model.Context, error) {
	conf := newConf(password, cmd)
	c, err := api.ReadValidateAndOptimize(ctx, bytes.NewReader(data), conf, nil)
	if err != nil {
		return nil, mapPDFErr(err, password)
	}
	return c, nil
}

// cleanName makes a user-typed output file name safe: no folders, has the extension.
func cleanName(name, def, ext string) string {
	name = strings.TrimSpace(name)
	name = strings.ReplaceAll(name, "\\", "/")
	name = filepath.Base(name)
	if name == "" || name == "." || name == "/" {
		name = def
	}
	name = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`<>:"|?*`, r) {
			return '_'
		}
		return r
	}, name)
	if !strings.EqualFold(filepath.Ext(name), ext) {
		name += ext
	}
	return name
}

func stemOf(path string) string {
	b := filepath.Base(path)
	return strings.TrimSuffix(b, filepath.Ext(b))
}

// writeAtomic writes data to path through a temporary file. Used for save paths
// the user picked in a native dialog (which already asked about replacing).
func writeAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".omnikit-*.part")
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(f.Name())
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(f.Name())
		return err
	}
	if err := os.Rename(f.Name(), path); err != nil {
		os.Remove(f.Name())
		return err
	}
	return nil
}

// bufferSeeker is a bytes.Reader that is also an io.ReadSeeker (alias for clarity).
func rs(b []byte) io.ReadSeeker { return bytes.NewReader(b) }

func encodePNG(w io.Writer, img image.Image) error { return png.Encode(w, img) }

// imageSize returns the pixel size of encoded image data.
func imageSize(raw []byte) (w, h int, err error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return 0, 0, fmt.Errorf("unsupported image: %w", err)
	}
	return cfg.Width, cfg.Height, nil
}
