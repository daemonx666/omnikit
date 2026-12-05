package capturetools

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/png"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/daemonx666/omnikit/internal/desktop"
	"github.com/daemonx666/omnikit/internal/platform"
)

// Events sent to the main window.
const (
	// EventCapture says a capture finished (started by the shortcut): call ScreenshotTakePending.
	EventCapture = "capture:result"
	// EventColor says the color history changed (a pick by shortcut).
	EventColor = "colorpicker:changed"
)

const (
	routeScreenshot  = "/tool/utilities.screenshot"
	routeColorPicker = "/tool/design.color-picker"

	overlayName = "capture-overlay"
	pinName     = "capture-pin"

	keepCaptures   = 30
	hideSettle     = 350 * time.Millisecond
	overlayTimeout = 5 * time.Minute
)

// Statuses of CaptureResult and PickResult.
const (
	StatusOK         = "ok"
	StatusCancelled  = "cancelled"
	StatusPermission = "permission" // macOS Screen Recording is not allowed
	StatusBusy       = "busy"
	StatusError      = "error"
)

// ScreenshotInfo describes what this computer can do.
type ScreenshotInfo struct {
	// Platform is "darwin", "windows" or another GOOS (unsupported).
	Platform string `json:"platform"`
	// Supported is false on systems without a capture backend.
	Supported bool `json:"supported"`
	// CanWindow is true when single windows can be captured (macOS).
	CanWindow bool `json:"canWindow"`
	// NeedsPermission is true on macOS when Screen Recording is not allowed yet.
	NeedsPermission bool `json:"needsPermission"`
}

// Capture is one finished screenshot on disk.
type Capture struct {
	Path   string `json:"path"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	// At is the capture time in Unix milliseconds.
	At int64 `json:"at"`
}

// CaptureResult is the outcome of a capture.
type CaptureResult struct {
	Status  string   `json:"status"`
	Capture *Capture `json:"capture,omitempty"`
	Error   string   `json:"error,omitempty"`
}

// PickResult is the outcome of picking a color.
type PickResult struct {
	Status string `json:"status"`
	Hex    string `json:"hex,omitempty"`
	Error  string `json:"error,omitempty"`
}

// OverlayData is what the overlay float page receives.
type OverlayData struct {
	ID string `json:"id"`
	// Mode is "region" or "pick".
	Mode string `json:"mode"`
	// Path is the frozen screen image (PNG) the overlay displays.
	Path   string `json:"path"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// PinData is what the pin float page receives.
type PinData struct {
	Path   string `json:"path"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// system is the part that talks to the operating system; tests replace it.
type system struct {
	goos      string
	canWindow bool
	// overlay: regions and colors are picked on a frozen screen image in a float window (Windows).
	overlay bool
	// supported is false when there is no backend at all.
	supported      bool
	hasPermission  func() bool
	openPermission func() error
	screencapture  func(ctx context.Context, args []string) error
	sampleColor    func(ctx context.Context) (r, g, b uint8, ok bool, err error)
	// grabScreen captures the virtual screen; rect is its position in physical pixels.
	grabScreen func() (*image.RGBA, image.Rectangle, error)
}

// hooks connect the service to the desktop layer; tests replace them.
type hooks struct {
	mainVisible  func() bool
	hideMain     func()
	showMain     func(route string)
	float        func(name string, o desktop.FloatOptions)
	hideFloat    func(name string)
	emit         func(event string, data any)
	setClipboard func(text string) bool
	scale        func() float64
	// overlayBounds converts the virtual screen (physical px) to float window bounds (DIPs).
	overlayBounds func(image.Rectangle) *application.Rect
	sleep         func(time.Duration)
	now           func() time.Time
}

func defaultHooks(d Deps) hooks {
	h := hooks{
		mainVisible: func() bool { return false },
		hideMain:    func() {},
		showMain:    func(string) {},
		float:       func(string, desktop.FloatOptions) {},
		hideFloat:   func(string) {},
		emit:        func(string, any) {},
		setClipboard: func(string) bool {
			return false
		},
		scale:         func() float64 { return 1 },
		overlayBounds: physicalToDip,
		sleep:         time.Sleep,
		now:           time.Now,
	}
	dk := d.Desktop
	if dk == nil {
		return h
	}
	mainWin := func() application.Window {
		if dk.App == nil {
			return nil
		}
		w, ok := dk.App.Window.GetByName("main")
		if !ok {
			return nil
		}
		return w
	}
	h.mainVisible = func() bool {
		w := mainWin()
		return w != nil && w.IsVisible()
	}
	h.hideMain = func() {
		if w := mainWin(); w != nil {
			w.Hide()
		}
	}
	h.showMain = func(route string) { dk.ShowMain(route, nil) }
	h.float = dk.Float
	h.hideFloat = dk.HideFloat
	h.emit = func(event string, data any) {
		if dk.App != nil {
			dk.App.Event.Emit(event, data)
		}
	}
	h.setClipboard = func(text string) bool {
		if dk.App == nil {
			return false
		}
		return dk.App.Clipboard.SetText(text)
	}
	h.scale = func() float64 {
		if dk.App != nil {
			if s := dk.App.Screen.GetPrimary(); s != nil && s.ScaleFactor > 0 {
				return float64(s.ScaleFactor)
			}
		}
		return 1
	}
	return h
}

type overlayResult struct {
	cancelled bool
	rect      image.Rectangle // region mode, in image pixels
	pt        image.Point     // pick mode
}

type overlaySession struct {
	id   string
	mode string
	img  *image.RGBA
	done chan overlayResult
}

// Service holds methods the front end calls directly. Every method is
// prefixed with Screenshot or ColorPicker so names stay unique in the app.
type Service struct {
	deps Deps
	sys  system
	hk   hooks
	hist *colorHistory

	mu      sync.Mutex
	busy    bool
	pending *CaptureResult
	session *overlaySession
}

func newService(d Deps, sys system, hk hooks) *Service {
	return &Service{deps: d, sys: sys, hk: hk, hist: newColorHistory(filepath.Join(d.DataDir, "capture"))}
}

func (s *Service) dir() string { return filepath.Join(s.deps.DataDir, "capture") }

// ---- information ---------------------------------------------------------------------

// ScreenshotInfo reports the platform's abilities and, on macOS, whether Screen Recording is allowed.
func (s *Service) ScreenshotInfo() ScreenshotInfo {
	info := ScreenshotInfo{Platform: s.sys.goos, Supported: s.sys.supported, CanWindow: s.sys.canWindow}
	if s.sys.hasPermission != nil {
		info.NeedsPermission = !s.sys.hasPermission()
	}
	return info
}

// ScreenshotOpenPermissionSettings opens System Settings → Privacy & Security → Screen Recording.
func (s *Service) ScreenshotOpenPermissionSettings() error {
	if s.sys.openPermission == nil {
		return errors.New("not supported on this system")
	}
	return s.sys.openPermission()
}

// ScreenshotTakePending returns the capture finished by a shortcut that the page has not seen yet (nil if none).
func (s *Service) ScreenshotTakePending() *CaptureResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.pending
	s.pending = nil
	return p
}

// ---- capture -------------------------------------------------------------------------

// ScreenshotCapture hides OmniKit's window, waits delaySec seconds, captures
// (mode "region", "window" or "full") and brings the window back. It returns when the user is done.
func (s *Service) ScreenshotCapture(mode string, delaySec int) CaptureResult {
	res := s.capture(mode, delaySec)
	return res
}

func (s *Service) runScreenshotShortcut() {
	res := s.capture(ModeRegion, 0)
	if res.Status == StatusBusy {
		return
	}
	if res.Status == StatusCancelled {
		return
	}
	s.mu.Lock()
	s.pending = &res
	s.mu.Unlock()
	s.hk.showMain(routeScreenshot)
	s.hk.emit(EventCapture, nil)
}

func (s *Service) begin() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.busy {
		return false
	}
	s.busy = true
	return true
}

func (s *Service) end() {
	s.mu.Lock()
	s.busy = false
	s.mu.Unlock()
}

func fail(err error) CaptureResult { return CaptureResult{Status: StatusError, Error: err.Error()} }

func (s *Service) capture(mode string, delaySec int) CaptureResult {
	if !s.sys.supported {
		return fail(errors.New("screen capture is not supported on this system"))
	}
	if !validMode(mode) {
		return fail(fmt.Errorf("unknown capture mode %q", mode))
	}
	if mode == ModeWindow && !s.sys.canWindow {
		return fail(errors.New("window capture is not supported on this system"))
	}
	if s.sys.hasPermission != nil && !s.sys.hasPermission() {
		return CaptureResult{Status: StatusPermission}
	}
	if !s.begin() {
		return CaptureResult{Status: StatusBusy}
	}
	defer s.end()

	wasVisible := s.hk.mainVisible()
	if wasVisible {
		s.hk.hideMain()
	}
	wait := time.Duration(clampDelay(delaySec)) * time.Second
	if wasVisible {
		wait += hideSettle
	} else if wait == 0 {
		wait = 50 * time.Millisecond
	}
	s.hk.sleep(wait)

	if err := os.MkdirAll(s.dir(), 0o755); err != nil {
		s.restore(wasVisible, false)
		return fail(err)
	}
	pruneCaptures(s.dir(), keepCaptures)
	out := filepath.Join(s.dir(), "capture-"+s.hk.now().Format("20060102-150405.000")+".png")

	var res CaptureResult
	if s.sys.overlay {
		res = s.captureOverlay(mode, out)
	} else {
		res = s.captureNative(mode, out)
	}
	s.restore(wasVisible, res.Status == StatusOK)
	return res
}

// restore brings OmniKit's window back after a capture (always after a success, otherwise only if it was open).
func (s *Service) restore(wasVisible, ok bool) {
	if wasVisible || ok {
		s.hk.showMain("")
	}
}

func (s *Service) captureNative(mode, out string) CaptureResult {
	args, err := screencaptureArgs(mode, out)
	if err != nil {
		return fail(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), overlayTimeout)
	defer cancel()
	runErr := s.sys.screencapture(ctx, args)
	st, statErr := os.Stat(out)
	if statErr != nil || st.Size() == 0 {
		_ = os.Remove(out)
		if runErr != nil && isNotFound(runErr) {
			return fail(runErr)
		}
		// Esc leaves no file: the user cancelled.
		return CaptureResult{Status: StatusCancelled}
	}
	return s.finish(out)
}

func isNotFound(err error) bool {
	return errors.Is(err, os.ErrNotExist) || strings.Contains(err.Error(), "executable file not found")
}

// finish reads the size of a written PNG.
func (s *Service) finish(path string) CaptureResult {
	f, err := os.Open(path)
	if err != nil {
		return fail(err)
	}
	defer f.Close()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return fail(fmt.Errorf("the capture is not a valid image: %w", err))
	}
	return CaptureResult{Status: StatusOK, Capture: &Capture{Path: path, Width: cfg.Width, Height: cfg.Height, At: s.hk.now().UnixMilli()}}
}

func (s *Service) captureOverlay(mode, out string) CaptureResult {
	r := s.runOverlay("region")
	if r.cancelled {
		return CaptureResult{Status: StatusCancelled}
	}
	if r.err != nil {
		return fail(r.err)
	}
	crop := cropRGBA(r.img, r.rect)
	if err := writePNG(out, crop); err != nil {
		return fail(err)
	}
	return CaptureResult{Status: StatusOK, Capture: &Capture{Path: out, Width: crop.Bounds().Dx(), Height: crop.Bounds().Dy(), At: s.hk.now().UnixMilli()}}
}

type overlayOutcome struct {
	overlayResult
	img *image.RGBA
	err error
}

// runOverlay grabs the screen, shows it frozen in the overlay float window and waits for the page's answer.
func (s *Service) runOverlay(mode string) overlayOutcome {
	if s.sys.grabScreen == nil {
		return overlayOutcome{err: errors.New("screen capture is not supported on this system")}
	}
	img, virt, err := s.sys.grabScreen()
	if err != nil {
		return overlayOutcome{err: err}
	}
	if err := os.MkdirAll(s.dir(), 0o755); err != nil {
		return overlayOutcome{err: err}
	}
	id := fmt.Sprintf("%d", s.hk.now().UnixNano())
	frozen := filepath.Join(s.dir(), "overlay-"+id+".png")
	if err := writePNGFast(frozen, img); err != nil {
		return overlayOutcome{err: err}
	}
	defer os.Remove(frozen)

	sess := &overlaySession{id: id, mode: mode, img: img, done: make(chan overlayResult, 1)}
	s.mu.Lock()
	s.session = sess
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.session = nil
		s.mu.Unlock()
		s.hk.hideFloat(overlayName)
	}()
	s.hk.float(overlayName, desktop.FloatOptions{
		Width: virt.Dx(), Height: virt.Dy(),
		Bounds: s.hk.overlayBounds(virt),
		Data:   OverlayData{ID: id, Mode: mode, Path: frozen, Width: img.Bounds().Dx(), Height: img.Bounds().Dy()},
	})
	select {
	case r := <-sess.done:
		return overlayOutcome{overlayResult: r, img: img}
	case <-time.After(overlayTimeout):
		return overlayOutcome{overlayResult: overlayResult{cancelled: true}, img: img}
	}
}

func (s *Service) answer(id string, r overlayResult) error {
	s.mu.Lock()
	sess := s.session
	s.mu.Unlock()
	if sess == nil || sess.id != id {
		return errors.New("this selection is no longer active")
	}
	select {
	case sess.done <- r:
	default:
	}
	return nil
}

// ScreenshotOverlayRegion is called by the overlay page when the user confirmed a region.
// The corners are fractions (0..1) of the overlay window.
func (s *Service) ScreenshotOverlayRegion(id string, x0, y0, x1, y1 float64) error {
	s.mu.Lock()
	sess := s.session
	s.mu.Unlock()
	if sess == nil || sess.id != id || sess.mode != "region" {
		return errors.New("this selection is no longer active")
	}
	b := sess.img.Bounds()
	r, ok := selectionToPixels(x0, y0, x1, y1, b.Dx(), b.Dy())
	if !ok {
		return errors.New("empty screen image")
	}
	return s.answer(id, overlayResult{rect: r})
}

// ScreenshotOverlayPick is called by the overlay page when the user clicked a pixel (fractions of the overlay).
func (s *Service) ScreenshotOverlayPick(id string, fx, fy float64) error {
	s.mu.Lock()
	sess := s.session
	s.mu.Unlock()
	if sess == nil || sess.id != id || sess.mode != "pick" {
		return errors.New("this selection is no longer active")
	}
	b := sess.img.Bounds()
	return s.answer(id, overlayResult{pt: pixelAtFraction(fx, fy, b.Dx(), b.Dy())})
}

// ScreenshotOverlayCancel is called by the overlay page on Esc.
func (s *Service) ScreenshotOverlayCancel(id string) {
	_ = s.answer(id, overlayResult{cancelled: true})
}

// ---- actions on a finished image ------------------------------------------------------

// ScreenshotSaveTemp stores PNG data (base64) edited in the page, for pinning. It returns the file path.
func (s *Service) ScreenshotSaveTemp(b64 string) (Capture, error) {
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return Capture{}, errors.New("invalid image data")
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return Capture{}, errors.New("not a PNG image")
	}
	if err := os.MkdirAll(s.dir(), 0o755); err != nil {
		return Capture{}, err
	}
	path := filepath.Join(s.dir(), "edit-"+s.hk.now().Format("20060102-150405.000")+".png")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		return Capture{}, err
	}
	return Capture{Path: path, Width: cfg.Width, Height: cfg.Height, At: s.hk.now().UnixMilli()}, nil
}

// ScreenshotPin shows the image as an always-on-top window (one at a time). path must be a file in the capture folder.
func (s *Service) ScreenshotPin(path string, width, height int) error {
	if !s.inCaptureDir(path) {
		return errors.New("only OmniKit's own captures can be pinned")
	}
	if width <= 0 || height <= 0 {
		return errors.New("bad image size")
	}
	w, h := pinSize(width, height, s.hk.scale(), 900, 700)
	s.hk.float(pinName, desktop.FloatOptions{Width: w, Height: h, Data: PinData{Path: path, Width: width, Height: height}})
	return nil
}

// ScreenshotReveal shows a capture in Finder / Explorer.
func (s *Service) ScreenshotReveal(path string) error {
	if !s.inCaptureDir(path) {
		return errors.New("not a capture")
	}
	return platform.Reveal(path)
}

func (s *Service) inCaptureDir(path string) bool {
	abs, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(s.dir(), abs)
	return err == nil && rel != "." && !strings.HasPrefix(rel, "..") && !filepath.IsAbs(rel)
}

// ---- color picker ---------------------------------------------------------------------

// ColorPickerHistory lists the picked colors, newest first.
func (s *Service) ColorPickerHistory() []ColorEntry { return s.hist.List() }

// ColorPickerClear forgets every picked color.
func (s *Service) ColorPickerClear() error {
	err := s.hist.Clear()
	s.hk.emit(EventColor, nil)
	return err
}

// ColorPickerPick hides OmniKit's window, lets the user pick a color on screen,
// records it in the history and brings the window back.
func (s *Service) ColorPickerPick() PickResult { return s.pick(false) }

func (s *Service) runColorShortcut() {
	res := s.pick(true)
	if res.Status != StatusOK {
		return
	}
	s.hk.emit(EventColor, nil)
}

func (s *Service) pick(copyHex bool) PickResult {
	if !s.sys.supported {
		return PickResult{Status: StatusError, Error: "color picking is not supported on this system"}
	}
	if !s.begin() {
		return PickResult{Status: StatusBusy}
	}
	defer s.end()
	wasVisible := s.hk.mainVisible()
	if wasVisible {
		s.hk.hideMain()
		s.hk.sleep(hideSettle)
	}
	var res PickResult
	if s.sys.overlay {
		res = s.pickOverlay()
	} else {
		res = s.pickNative()
	}
	if res.Status == StatusOK {
		if _, err := s.hist.Add(res.Hex, s.hk.now()); err != nil {
			slog.Warn("save color history", "err", err)
		}
		if copyHex {
			s.hk.setClipboard(res.Hex)
		}
	}
	if wasVisible {
		s.hk.showMain("")
	}
	return res
}

func (s *Service) pickNative() PickResult {
	if s.sys.sampleColor == nil {
		return PickResult{Status: StatusError, Error: "color picking is not supported on this system"}
	}
	ctx, cancel := context.WithTimeout(context.Background(), overlayTimeout)
	defer cancel()
	r, g, b, ok, err := s.sys.sampleColor(ctx)
	if err != nil {
		return PickResult{Status: StatusError, Error: err.Error()}
	}
	if !ok {
		return PickResult{Status: StatusCancelled}
	}
	return PickResult{Status: StatusOK, Hex: formatHex(r, g, b)}
}

func (s *Service) pickOverlay() PickResult {
	o := s.runOverlay("pick")
	if o.err != nil {
		return PickResult{Status: StatusError, Error: o.err.Error()}
	}
	if o.cancelled {
		return PickResult{Status: StatusCancelled}
	}
	c := o.img.RGBAAt(o.pt.X+o.img.Rect.Min.X, o.pt.Y+o.img.Rect.Min.Y)
	return PickResult{Status: StatusOK, Hex: formatHex(c.R, c.G, c.B)}
}

// ---- files ----------------------------------------------------------------------------

func cropRGBA(img *image.RGBA, r image.Rectangle) *image.RGBA {
	r = r.Add(img.Rect.Min).Intersect(img.Rect)
	out := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	for y := 0; y < r.Dy(); y++ {
		copy(out.Pix[y*out.Stride:y*out.Stride+r.Dx()*4], img.Pix[img.PixOffset(r.Min.X, r.Min.Y+y):])
	}
	return out
}

func writePNG(path string, img image.Image) error {
	return encodePNG(path, img, png.DefaultCompression)
}

func writePNGFast(path string, img image.Image) error { return encodePNG(path, img, png.BestSpeed) }

func encodePNG(path string, img image.Image, level png.CompressionLevel) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	enc := png.Encoder{CompressionLevel: level}
	if err := enc.Encode(f, img); err != nil {
		f.Close()
		_ = os.Remove(path)
		return err
	}
	return f.Close()
}

// pruneCaptures deletes the oldest capture files so that at most keep remain.
func pruneCaptures(dir string, keep int) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	type file struct {
		path string
		mod  time.Time
	}
	var files []file
	for _, e := range entries {
		n := e.Name()
		if e.IsDir() || !strings.HasSuffix(n, ".png") || !(strings.HasPrefix(n, "capture-") || strings.HasPrefix(n, "edit-") || strings.HasPrefix(n, "overlay-")) {
			continue
		}
		if info, err := e.Info(); err == nil {
			files = append(files, file{filepath.Join(dir, n), info.ModTime()})
		}
	}
	if len(files) <= keep {
		return
	}
	sort.Slice(files, func(i, j int) bool { return files[i].mod.After(files[j].mod) })
	for _, f := range files[keep:] {
		_ = os.Remove(f.path)
	}
}
