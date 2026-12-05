package imageio

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/gen2brain/avif"
)

func init() {
	RegisterDecoder(avifDecoder)
	RegisterDecoder(heicDecoder)
}

// ftypBrands returns the major brand and the full head for an ISO-BMFF file ("" if not one).
func ftypBrand(head []byte) string {
	if len(head) >= 12 && string(head[4:8]) == "ftyp" {
		return string(head[8:12])
	}
	return ""
}

func isAVIF(head []byte) bool {
	switch ftypBrand(head) {
	case "avif", "avis":
		return true
	case "mif1", "msf1":
		return bytes.Contains(head, []byte("avif"))
	}
	return false
}

func isHEIC(head []byte) bool {
	switch ftypBrand(head) {
	case "heic", "heix", "hevc", "hevx", "heim", "heis", "hevm", "hevs":
		return true
	case "mif1", "msf1":
		return !bytes.Contains(head, []byte("avif"))
	}
	return false
}

func avifDecoder(path string, head []byte) (image.Image, string, bool, error) {
	if !isAVIF(head) {
		return nil, "", false, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, "avif", true, err
	}
	if cfg, err := avif.DecodeConfig(bytes.NewReader(data)); err == nil && cfg.Width*cfg.Height > MaxPixels {
		return nil, "avif", true, errors.New("image too large")
	}
	img, err := avif.Decode(bytes.NewReader(data), avif.Options{AutoRotate: true})
	if err != nil {
		return nil, "avif", true, err
	}
	return img, "avif", true, nil
}

// ErrHEICUnsupported is returned where HEIC cannot be decoded (anything but macOS for now).
var ErrHEICUnsupported = errors.New("HEIC is not supported on this system yet")

func heicDecoder(path string, head []byte) (image.Image, string, bool, error) {
	if !isHEIC(head) {
		return nil, "", false, nil
	}
	if runtime.GOOS != "darwin" {
		return nil, "heic", true, ErrHEICUnsupported
	}
	img, err := sipsToImage(path)
	return img, "heic", true, err
}

// sipsToImage converts a file to PNG with macOS sips in a private temp folder and decodes it.
func sipsToImage(path string) (image.Image, error) {
	dir, err := os.MkdirTemp("", "omnikit-heic-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	out := filepath.Join(dir, "out.png")
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "sips", "-s", "format", "png", path, "--out", out)
	if b, err := cmd.CombinedOutput(); err != nil {
		return nil, errors.New("could not decode HEIC: " + string(bytes.TrimSpace(b)))
	}
	f, err := os.Open(out)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return png.Decode(f)
}
