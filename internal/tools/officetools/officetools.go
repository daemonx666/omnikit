// Package officetools holds the Go side of the office and data tools (see docs/specs/mvp.md, M2).
package officetools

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
// Method names carry the tool as a prefix: Csv* (data.csv-editor), Sql* (data.sql),
// Ofd* (office.ofd), Invoice* (office.invoice-reader), Convert* (data.convert).
type Service struct {
	deps Deps
	sql  sqlState
	csv  csvState
	ofd  ofdState
}

// New returns the service.
func New(d Deps) *Service { return &Service{deps: d} }

// Register adds this package's file-batch processors to the queue registry.
func Register(reg *jobs.Registry, d Deps) {
	reg.Add(mergeSheetsTool())
	reg.Add(convertTool())
	reg.Add(mdToWordTool())
	reg.Add(invoiceReaderTool())
}
