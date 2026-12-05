// Package aitools holds the Go side of the AI text tools (docs/specs/mvp.md, M5): ai.chat, ai.translate, ai.polish, ai.summarize and ai.extract-json — mainly reading text out of files the user drops in.
package aitools

import (
	"sync"

	"github.com/daemonx666/omnikit/internal/ai"
	"github.com/daemonx666/omnikit/internal/desktop"
	"github.com/daemonx666/omnikit/internal/jobs"
	"github.com/daemonx666/omnikit/internal/securestore"
	"github.com/daemonx666/omnikit/internal/settings"
)

// Deps are what the app passes in.
type Deps struct {
	// DataDir is OmniKit's app data folder. Use a subfolder for your files.
	DataDir string
	// NetworkAllowed reports whether the user allowed a tool to go online (Settings → Privacy).
	NetworkAllowed func(toolID string) bool
	// Desktop registers global-shortcut/tray actions, floating windows and the main window.
	Desktop *desktop.Desktop
	// Settings returns the current saved settings.
	Settings func() settings.Settings
	// Secure derives encryption keys kept in the system keychain.
	Secure *securestore.Store
	// AI sends requests to the user's AI providers (Stream, Complete, Embed).
	AI *ai.Gateway
}

// Service holds methods the front end calls directly.
type Service struct {
	deps      Deps
	chatOnce  sync.Once
	chatStore *chatStore
}

// New returns the service.
func New(d Deps) *Service { return &Service{deps: d} }

// Register adds job processors and desktop actions. Called once before the app runs.
func Register(reg *jobs.Registry, d Deps) {
	_, _ = reg, d
}
