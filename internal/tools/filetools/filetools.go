// Package filetools holds the Go side of the filetools tools (see docs/specs/mvp.md, M2).
package filetools

import (
	"context"
	"sync"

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
type Service struct {
	deps Deps

	mu   sync.Mutex // rename undo stack
	undo []*renameLog

	scanMu     sync.Mutex // duplicate scan in progress
	scanCancel context.CancelFunc

	lanMu sync.Mutex // LAN transfer server
	lan   *lanServer
}

// New returns the service.
func New(d Deps) *Service { return &Service{deps: d} }

// Register adds this package's file-batch processors to the queue registry.
func Register(reg *jobs.Registry, d Deps) {
	reg.Add(checksumTool())
	reg.Add(archiveTool())
	reg.Add(extractTool())
	reg.Add(encodingTool())
	reg.Add(cryptTool())
}
