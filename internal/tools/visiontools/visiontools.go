// Package visiontools holds the Go side of the vision tools (docs/specs/mvp.md, M3):
// image.ocr (macOS Vision / Windows.Media.Ocr) and image.remove-bg
// (macOS Vision foreground mask; elsewhere an ONNX model runs in the WebView).
package visiontools

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/png"
	"path/filepath"
	"strings"

	"github.com/daemonx666/omnikit/internal/imageio"
	"github.com/daemonx666/omnikit/internal/jobs"
	"github.com/daemonx666/omnikit/internal/localfiles"
	"github.com/daemonx666/omnikit/internal/media"
	"github.com/daemonx666/omnikit/internal/models"
	"github.com/daemonx666/omnikit/internal/outpath"
)

// Deps are what the app passes in.
type Deps struct {
	// DataDir is OmniKit's app data folder. Use a subfolder for caches.
	DataDir string
	// NetworkAllowed reports whether the user allowed a tool to go online (Settings → Privacy).
	NetworkAllowed func(toolID string) bool
	// FF runs FFmpeg; FF.Loc finds other programs (whisper-cli…).
	FF *media.FFmpeg
	// Models downloads and locates model files.
	Models *models.Manager
	// Local makes local files loadable by the WebView (/_local/…).
	Local *localfiles.Registry
}

// Service holds methods the front end calls directly.
type Service struct{ deps Deps }

// New returns the service.
func New(d Deps) *Service { return &Service{deps: d} }

// Register adds file-batch processors and declares models.
func Register(reg *jobs.Registry, d Deps) {
	registerModels()
	reg.Add(ocrTool())
	reg.Add(removeBgTool())
}

// OcrInfo describes the OCR engine of this computer.
func (s *Service) OcrInfo() OcrEngineInfo { return ocrInfo() }

// OcrImageBytes recognizes text in an image given as base64 (pasted screenshot).
func (s *Service) OcrImageBytes(b64 string, opts OcrOptions) (*OcrResult, error) {
	data, err := base64.StdEncoding.DecodeString(stripDataURL(b64))
	if err != nil {
		return nil, errors.New("invalid image data")
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err == nil && cfg.Width*cfg.Height > imageio.MaxPixels {
		return nil, fmt.Errorf("image too large (%d×%d)", cfg.Width, cfg.Height)
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("unsupported or damaged image: %w", err)
	}
	return runOcr(img, opts)
}

// RemoveBgInfo says which background-removal engine is available without a model download.
func (s *Service) RemoveBgInfo() RemoveBgEngineInfo { return removeBgInfo() }

// RemoveBgModelPath returns the installed path of a background-removal model, or MODEL_NOT_INSTALLED.
func (s *Service) RemoveBgModelPath(id string) (string, error) {
	if s.deps.Models == nil {
		return "", errors.New("models are not available")
	}
	md, ok := models.Get(id)
	if !ok || md.Group != modelGroup {
		return "", fmt.Errorf("unknown model %q", id)
	}
	return s.deps.Models.Path(id)
}

// ReadImagePNG decodes any supported image (HEIC, AVIF, EXIF orientation applied), scales it down to
// at most maxDim on the long side (0 = 3072) and returns it as base64 PNG for the WebView.
func (s *Service) ReadImagePNG(path string, maxDim int) (string, error) {
	if maxDim <= 0 {
		maxDim = 3072
	}
	img, _, err := imageio.Decode(path)
	if err != nil {
		return "", err
	}
	img = imageio.Fit(img, maxDim, maxDim)
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, img); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

// WriteOutput writes a finished image from the front end next to input (or into folder), using the
// same naming rules as batch tools: never overwrites, atomic. ext is ".png", ".jpg" or ".webp".
func (s *Service) WriteOutput(input, suffix, ext, b64, folder string) (string, error) {
	switch ext {
	case ".png", ".jpg", ".jpeg", ".webp":
	default:
		return "", errors.New("unsupported output type")
	}
	if strings.ContainsAny(suffix, `/\`) {
		return "", errors.New("invalid suffix")
	}
	data, err := base64.StdEncoding.DecodeString(stripDataURL(b64))
	if err != nil || len(data) == 0 {
		return "", errors.New("invalid image data")
	}
	return writeOutput(outpath.Policy{Folder: folder}, input, suffix, ext, data)
}

func writeOutput(p outpath.Policy, input, suffix, ext string, data []byte) (string, error) {
	path := p.For(filepath.Clean(input), suffix, ext)
	if err := outpath.Write(path, data); err != nil {
		return "", err
	}
	return path, nil
}

func stripDataURL(s string) string {
	if i := strings.Index(s, ","); i >= 0 && strings.HasPrefix(s, "data:") {
		return s[i+1:]
	}
	return s
}
