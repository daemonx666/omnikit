// Package wifitools holds utilities.wifi-passwords (docs/specs/mvp.md, M4): saved Wi-Fi networks and their passwords.
//
// Passwords are never listed in bulk, logged, cached or written to disk: WifiReveal fetches exactly one
// password on demand and hands it to the front end, which drops it when the user leaves the page.
package wifitools

import (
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
	// Desktop registers global-shortcut/tray actions (Handle), shows floating windows
	// (Float, HideFloat), brings up the main window (ShowMain) and reports settings changes (Subscribe).
	Desktop *desktop.Desktop
	// Settings returns the current saved settings.
	Settings func() settings.Settings
	// Secure derives encryption keys kept in the system keychain (DeriveKey).
	Secure *securestore.Store
}

// Service holds methods the front end calls directly.
type Service struct{ deps Deps }

// New returns the service.
func New(d Deps) *Service { return &Service{deps: d} }

// Register adds job processors and desktop actions. Called once before the app runs.
func Register(reg *jobs.Registry, d Deps) {
	_, _ = reg, d
}
