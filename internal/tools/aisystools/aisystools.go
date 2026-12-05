// Package aisystools holds ai.selection-translate and ai.ask-screen (docs/specs/mvp.md, M5): global shortcuts that read the selected text or capture the screen and ask the AI.
package aisystools

import (
	"context"
	"errors"
	"log/slog"
	"sync"

	"github.com/daemonx666/omnikit/internal/ai"
	"github.com/daemonx666/omnikit/internal/desktop"
	"github.com/daemonx666/omnikit/internal/jobs"
	"github.com/daemonx666/omnikit/internal/securestore"
	"github.com/daemonx666/omnikit/internal/settings"
	"github.com/daemonx666/omnikit/internal/tools/capturetools"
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

// Names of the floating windows and the routes this package opens.
const (
	translateFloat    = "ai-translate"
	translatePinFloat = "ai-translate-pin"
	routeAskScreen    = "/tool/ai.ask-screen"

	// EventAskScreen says a capture finished (started by the shortcut): call AiAskScreenTakePending.
	EventAskScreen = "askscreen:capture"
)

// system is the part that talks to the operating system; tests replace it.
type system struct {
	goos              string
	ax                accessibility
	pb                pasteboard
	kb                keyboard
	openAccessibility func() error
}

// hooks connect the service to the desktop layer and the capture tool; tests replace them.
type hooks struct {
	float     func(name string, o desktop.FloatOptions)
	hideFloat func(name string)
	showMain  func(route string)
	emit      func(event string, data any)
	capture   func() capturetools.CaptureResult
}

func defaultHooks(d Deps) hooks {
	h := hooks{
		float:     func(string, desktop.FloatOptions) {},
		hideFloat: func(string) {},
		showMain:  func(string) {},
		emit:      func(string, any) {},
		capture:   capturetools.CaptureRegion,
	}
	if dk := d.Desktop; dk != nil {
		h.float = dk.Float
		h.hideFloat = dk.HideFloat
		h.showMain = func(route string) { dk.ShowMain(route, nil) }
		h.emit = func(event string, data any) {
			if dk.App != nil {
				dk.App.Event.Emit(event, data)
			}
		}
	}
	return h
}

// Service holds methods the front end calls directly. Every method is prefixed
// with AiSelection or AiAskScreen so names stay unique in the app.
type Service struct {
	deps Deps
	sys  system
	hk   hooks
	grab *grabber

	mu      sync.Mutex
	busySel bool
	busyCap bool
	pending *AskScreenResult
}

func newService(d Deps, sys system, hk hooks) *Service {
	return &Service{deps: d, sys: sys, hk: hk, grab: newGrabber(sys.ax, sys.pb, sys.kb)}
}

var (
	sharedMu   sync.Mutex
	sharedInst *Service
)

// shared returns the one Service of the app: Register (shortcut actions) and New (the bound
// front-end service) must see the same state, such as the pending capture.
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

// Register adds the two desktop actions. Called once before the app runs.
func Register(reg *jobs.Registry, d Deps) {
	_ = reg
	if d.Desktop == nil {
		return
	}
	s := shared(d)
	d.Desktop.Handle(desktop.Action{
		ID:    settings.ShortcutSelection,
		Label: map[string]string{"zh-CN": "划词翻译", "en": "Translate Selection"},
		Run:   s.runSelectionShortcut,
	})
	d.Desktop.Handle(desktop.Action{
		ID:    settings.ShortcutAskScreen,
		Label: map[string]string{"zh-CN": "截图问答", "en": "Ask about Screen"},
		Run:   s.runAskScreenShortcut,
	})
}

// ---- selection translate -------------------------------------------------------------

// SelectionInfo describes how this computer can read a selection.
type SelectionInfo struct {
	Platform string `json:"platform"`
	// Trusted is false on macOS until OmniKit is allowed in Privacy & Security → Accessibility.
	// Without it only the clipboard text can be used.
	Trusted bool `json:"trusted"`
	// CanOpenSettings is true when AiSelectionOpenAccessibilitySettings works (macOS).
	CanOpenSettings bool `json:"canOpenSettings"`
}

// AiSelectionInfo reports the platform and whether the Accessibility permission is granted (it never asks for it).
func (s *Service) AiSelectionInfo() SelectionInfo {
	return SelectionInfo{Platform: s.sys.goos, Trusted: s.sys.ax.Trusted(), CanOpenSettings: s.sys.openAccessibility != nil}
}

// AiSelectionOpenAccessibilitySettings opens System Settings → Privacy & Security → Accessibility.
func (s *Service) AiSelectionOpenAccessibilitySettings() error {
	if s.sys.openAccessibility == nil {
		return errors.New("not supported on this system")
	}
	return s.sys.openAccessibility()
}

func (s *Service) runSelectionShortcut() {
	s.mu.Lock()
	if s.busySel {
		s.mu.Unlock()
		return
	}
	s.busySel = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.busySel = false
		s.mu.Unlock()
	}()
	// Read the selection before any OmniKit window takes the focus.
	sel := s.grab.Grab(context.Background())
	s.hk.float(translateFloat, desktop.FloatOptions{Width: 460, Height: 320, HideOnBlur: true, Data: sel})
}

// PinData is what the pinned translate window receives.
type PinData struct {
	Text string `json:"text"`
	// Translation is the finished translation, or "" when it was still running (the pinned window then translates again).
	Translation string `json:"translation"`
	Target      string `json:"target"`
}

// AiSelectionPin moves the translation into a window that stays open when it loses focus.
func (s *Service) AiSelectionPin(d PinData) {
	s.hk.hideFloat(translateFloat)
	s.hk.float(translatePinFloat, desktop.FloatOptions{Width: 460, Height: 320, HideOnBlur: false, Data: d})
}

// ---- ask about screen ----------------------------------------------------------------

// maxCaptureBytes limits what is read back from a capture file.
const maxCaptureBytes = 64 << 20

// ScreenImage is a capture handed to the page; the page downscales it before sending.
type ScreenImage struct {
	DataURL string `json:"dataUrl"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
	Bytes   int    `json:"bytes"`
}

// AskScreenResult is the outcome of a capture for the ask-screen page.
type AskScreenResult struct {
	// Status is one of capturetools' "ok", "cancelled", "permission", "busy", "error".
	Status string       `json:"status"`
	Image  *ScreenImage `json:"image,omitempty"`
	Error  string       `json:"error,omitempty"`
}

// AiAskScreenCapture lets the user drag a region and returns the image (the page's capture button).
func (s *Service) AiAskScreenCapture() AskScreenResult { return s.captureRegion() }

// AiAskScreenTakePending returns the capture finished by the shortcut that the page has not seen yet (nil if none).
func (s *Service) AiAskScreenTakePending() *AskScreenResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.pending
	s.pending = nil
	return p
}

func (s *Service) captureRegion() AskScreenResult {
	s.mu.Lock()
	if s.busyCap {
		s.mu.Unlock()
		return AskScreenResult{Status: capturetools.StatusBusy}
	}
	s.busyCap = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.busyCap = false
		s.mu.Unlock()
	}()
	return toAskScreen(s.hk.capture())
}

func (s *Service) runAskScreenShortcut() {
	res := s.captureRegion()
	if res.Status == capturetools.StatusBusy || res.Status == capturetools.StatusCancelled {
		return
	}
	if res.Status == capturetools.StatusError {
		slog.Warn("ask-screen capture failed", "error", res.Error)
	}
	s.mu.Lock()
	s.pending = &res
	s.mu.Unlock()
	s.hk.showMain(routeAskScreen)
	s.hk.emit(EventAskScreen, nil)
}
