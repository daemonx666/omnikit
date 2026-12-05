// Package capturetools holds utilities.screenshot and design.color-picker (docs/specs/mvp.md, M4): screen capture, region selection and picking colors from the screen.
package capturetools

import (
	"errors"
	"sync"

	"github.com/daemonx666/omnikit/internal/desktop"
	"github.com/daemonx666/omnikit/internal/jobs"
	"github.com/daemonx666/omnikit/internal/securestore"
	"github.com/daemonx666/omnikit/internal/settings"
)

// Deps are what the app passes in.
type Deps struct {
	// DataDir is OmniKit's app data folder. Captures and the color history live in <DataDir>/capture/.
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

// Register adds the screenshot and color picker desktop actions. Called once before the app runs.
func Register(reg *jobs.Registry, d Deps) {
	_ = reg
	if d.Desktop == nil {
		return
	}
	s := shared(d)
	d.Desktop.Handle(desktop.Action{
		ID:    settings.ShortcutScreenshot,
		Label: map[string]string{"zh-CN": "截图", "en": "Screenshot"},
		Run:   func() { s.runScreenshotShortcut() },
	})
	d.Desktop.Handle(desktop.Action{
		ID:    settings.ShortcutColorPicker,
		Label: map[string]string{"zh-CN": "屏幕取色", "en": "Pick Color"},
		Run:   func() { s.runColorShortcut() },
	})
}

var (
	sharedMu   sync.Mutex
	sharedInst *Service
)

// shared returns the one Service of the app: Register (shortcut actions) and
// New (the bound front-end service) must see the same state.
func shared(d Deps) *Service {
	sharedMu.Lock()
	defer sharedMu.Unlock()
	if sharedInst == nil {
		sharedInst = newService(d, newSystem(), defaultHooks(d))
	}
	return sharedInst
}

// New returns the service.
func New(d Deps) *Service { return shared(d) }

// CaptureRegion lets the user drag a region on screen and returns the PNG capture
// (stored in <DataDir>/capture/, status "cancelled" if the user pressed Esc). Other tools use it
// for their own shortcuts; it behaves exactly like ScreenshotCapture(ModeRegion, 0) and does not
// touch the screenshot tool's pending result. It needs Register or New to have run first.
func CaptureRegion() CaptureResult {
	sharedMu.Lock()
	s := sharedInst
	sharedMu.Unlock()
	if s == nil {
		return fail(errors.New("screen capture is not available yet"))
	}
	return s.capture(ModeRegion, 0)
}
