// Package imagetools holds the Go side of the image tools (see docs/specs/mvp.md, M2).
//
// Batch tools: image.compress, image.compress-target, image.convert, image.resize,
// image.watermark-text, image.strip-exif, image.app-icon. image.crop and image.annotate
// are web-only editors and need nothing here.
package imagetools

import (
	"github.com/daemonx666/omnikit/internal/jobs"
)

// Deps are what the app passes in.
type Deps struct {
	// DataDir is OmniKit's app data folder (settings.json lives here). Use a subfolder for caches.
	DataDir string
	// NetworkAllowed reports whether the user allowed a tool to go online (Settings → Privacy).
	NetworkAllowed func(toolID string) bool
}

// Service holds methods the front end calls directly (editor-type tools).
type Service struct{ deps Deps }

// New returns the service.
func New(d Deps) *Service { return &Service{deps: d} }

// Register adds this package's file-batch processors to the queue registry.
func Register(reg *jobs.Registry, d Deps) {
	reg.Add(compressTool())
	reg.Add(compressTargetTool())
	reg.Add(convertTool())
	reg.Add(resizeTool())
	reg.Add(watermarkTool())
	reg.Add(stripExifTool())
	reg.Add(appIconTool())
}
