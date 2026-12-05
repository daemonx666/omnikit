// Package devtools holds the Go side of the devtools tools (see docs/specs/mvp.md, M2).
package devtools

import (
	"github.com/daemonx666/omnikit/internal/jobs"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// Deps are what the app passes in.
type Deps struct {
	// DataDir is OmniKit's app data folder (settings.json lives here). Use a subfolder for caches.
	DataDir string
	// NetworkAllowed reports whether the user allowed a tool to go online (Settings → Privacy).
	NetworkAllowed func(toolID string) bool
}

// Service holds methods the front end calls directly (editor-type tools).
// HTTP client methods are prefixed Http, dictionary methods Dict.
type Service struct {
	deps      Deps
	http      httpState
	dict      dictState
	bodyLimit int64 // tests; 0 = DefaultBodyLimit
	// emit sends an event to the front end; replaced in tests.
	emit func(name string, data any)
	// dictURL is the ECDICT source; replaced in tests.
	dictURL string
}

// New returns the service.
func New(d Deps) *Service {
	return &Service{deps: d, emit: emitEvent, dictURL: DictSourceURL}
}

func emitEvent(name string, data any) {
	if app := application.Get(); app != nil {
		app.Event.Emit(name, data)
	}
}

// Register adds this package's file-batch processors to the queue registry.
func Register(reg *jobs.Registry, d Deps) {}
