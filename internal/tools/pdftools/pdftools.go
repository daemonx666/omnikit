// Package pdftools holds the Go side of the PDF tools (see docs/specs/mvp.md, M2):
// merge, split, compress, to/from images (jobs), sign and redact (Service methods),
// and the invoice print layout.
package pdftools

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

// Register adds this package's file-batch processors to the queue registry.
func Register(reg *jobs.Registry, d Deps) {
	reg.Add(mergeTool())
	reg.Add(splitTool())
	reg.Add(compressTool())
	reg.Add(toImagesTool())
	reg.Add(fromImagesTool())
	reg.Add(invoiceTool())
}
