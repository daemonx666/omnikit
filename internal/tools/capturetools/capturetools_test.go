package capturetools

import (
	"context"
	"encoding/base64"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/daemonx666/omnikit/internal/desktop"
)

func TestScreencaptureArgs(t *testing.T) {
	cases := map[string][]string{
		ModeRegion: {"-i", "-s", "-x", "-t", "png", "/o.png"},
		ModeWindow: {"-i", "-w", "-o", "-x", "-t", "png", "/o.png"},
		ModeFull:   {"-x", "-t", "png", "/o.png"},
	}
	for mode, want := range cases {
		got, err := screencaptureArgs(mode, "/o.png")
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %v %v", mode, got, err)
		}
	}
	if _, err := screencaptureArgs("bogus", "/o.png"); err == nil {
		t.Error("bogus mode accepted")
	}
	if _, err := screencaptureArgs(ModeFull, ""); err == nil {
		t.Error("empty path accepted")
	}
}

func TestClampDelayAndHex(t *testing.T) {
	if clampDelay(-5) != 0 || clampDelay(3) != 3 || clampDelay(999) != MaxDelaySeconds {
		t.Error("clampDelay")
	}
	if formatHex(0, 15, 255) != "#000FFF" || formatHex(171, 205, 239) != "#ABCDEF" {
		t.Error("formatHex")
	}
	for in, want := range map[string]bool{"#a1B2c3": true, "#12345": false, "123456": false, "#12345g": false, "": false} {
		if validHex(in) != want {
			t.Errorf("validHex(%q) != %v", in, want)
		}
	}
}

func TestSelectionToPixels(t *testing.T) {
	r, ok := selectionToPixels(0.25, 0.5, 0.75, 1, 200, 100)
	if !ok || r != image.Rect(50, 50, 150, 100) {
		t.Fatalf("basic: %v", r)
	}
	// corners in the wrong order and out of range
	r, _ = selectionToPixels(1.5, -1, 0, 0.5, 200, 100)
	if r != image.Rect(0, 0, 200, 50) {
		t.Fatalf("reversed: %v", r)
	}
	// a click without dragging is still one pixel
	r, _ = selectionToPixels(1, 1, 1, 1, 200, 100)
	if r != image.Rect(199, 99, 200, 100) {
		t.Fatalf("point at the edge: %v", r)
	}
	r, _ = selectionToPixels(0.5, 0.5, 0.5, 0.5, 200, 100)
	if r.Dx() != 1 || r.Dy() != 1 {
		t.Fatalf("point: %v", r)
	}
	if _, ok := selectionToPixels(0, 0, 1, 1, 0, 10); ok {
		t.Fatal("empty image")
	}
}

func TestPixelAtFractionAndPinSize(t *testing.T) {
	if p := pixelAtFraction(1, 1, 10, 20); p != image.Pt(9, 19) {
		t.Fatalf("%v", p)
	}
	if p := pixelAtFraction(-3, 0.5, 10, 20); p != image.Pt(0, 10) {
		t.Fatalf("%v", p)
	}
	if w, h := pinSize(800, 400, 2, 900, 700); w != 400 || h != 200 {
		t.Fatalf("retina: %d×%d", w, h)
	}
	if w, h := pinSize(4000, 2000, 1, 900, 700); w != 900 || h != 450 {
		t.Fatalf("shrunk: %d×%d", w, h)
	}
	if w, h := pinSize(10, 10, 0, 900, 700); w != 10 || h != 10 {
		t.Fatalf("zero scale: %d×%d", w, h)
	}
}

func TestBGRAAndCrop(t *testing.T) {
	dst := make([]byte, 8)
	bgraToRGBA(dst, []byte{3, 2, 1, 0, 30, 20, 10, 0})
	if !reflect.DeepEqual(dst, []byte{1, 2, 3, 255, 10, 20, 30, 255}) {
		t.Fatalf("%v", dst)
	}
	img := image.NewRGBA(image.Rect(0, 0, 4, 3))
	img.SetRGBA(2, 1, color.RGBA{9, 8, 7, 255})
	c := cropRGBA(img, image.Rect(2, 1, 4, 3))
	if c.Bounds() != image.Rect(0, 0, 2, 2) || c.RGBAAt(0, 0) != (color.RGBA{9, 8, 7, 255}) {
		t.Fatalf("crop: %v", c.Bounds())
	}
}

func TestColorHistory(t *testing.T) {
	h := newColorHistory(t.TempDir())
	base := time.Unix(1000, 0)
	for i := 0; i < MaxColorHistory+5; i++ {
		hex := formatHex(uint8(i), 0, 0)
		if _, err := h.Add(hex, base.Add(time.Duration(i)*time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	list := h.List()
	if len(list) != MaxColorHistory || list[0].Hex != formatHex(uint8(MaxColorHistory+4), 0, 0) {
		t.Fatalf("len %d first %v", len(list), list[0])
	}
	// the same color moves to the front instead of duplicating
	list, _ = h.Add("#050000", base.Add(time.Hour))
	if list[0].Hex != "#050000" || len(list) != MaxColorHistory {
		t.Fatalf("dup: %v", list[:2])
	}
	// lower case input is normalized; garbage on disk is dropped
	list, _ = h.Add("#abcdef", base)
	if list[0].Hex != "#ABCDEF" {
		t.Fatal(list[0])
	}
	if err := os.WriteFile(h.path, []byte(`[{"hex":"nope","at":1},{"hex":"#00ff00","at":2}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if l := h.List(); len(l) != 1 || l[0].Hex != "#00FF00" {
		t.Fatalf("sanitize: %v", l)
	}
	if err := h.Clear(); err != nil || len(h.List()) != 0 {
		t.Fatal("clear")
	}
	if err := os.WriteFile(h.path, []byte("not json"), 0o644); err != nil || len(h.List()) != 0 {
		t.Fatal("corrupt file")
	}
}

// ---- service flows with fakes -----------------------------------------------------------

type fakeDesk struct {
	mu        sync.Mutex
	visible   bool
	events    []string
	routes    []string
	floats    []string
	clipboard string
	service   *Service
}

func (f *fakeDesk) hooks() hooks {
	return hooks{
		mainVisible: func() bool { return f.visible },
		hideMain: func() {
			f.mu.Lock()
			f.visible = false
			f.events = append(f.events, "hide")
			f.mu.Unlock()
		},
		showMain: func(route string) {
			f.mu.Lock()
			f.visible = true
			f.routes = append(f.routes, route)
			f.events = append(f.events, "show")
			f.mu.Unlock()
		},
		float: func(name string, o desktop.FloatOptions) {
			f.mu.Lock()
			f.floats = append(f.floats, name)
			f.mu.Unlock()
			if name == overlayName {
				go f.overlayAnswer(o.Data.(OverlayData))
			}
		},
		hideFloat:     func(name string) { f.mu.Lock(); f.events = append(f.events, "hidefloat:"+name); f.mu.Unlock() },
		emit:          func(e string, _ any) { f.mu.Lock(); f.events = append(f.events, "emit:"+e); f.mu.Unlock() },
		setClipboard:  func(s string) bool { f.clipboard = s; return true },
		scale:         func() float64 { return 2 },
		overlayBounds: func(r image.Rectangle) *application.Rect { return &application.Rect{Width: r.Dx(), Height: r.Dy()} },
		sleep:         func(time.Duration) {},
		now:           func() time.Time { return time.Unix(1700000000, 0) },
	}
}

var overlayAnswer func(s *Service, d OverlayData)

func (f *fakeDesk) overlayAnswer(d OverlayData) {
	if overlayAnswer != nil {
		overlayAnswer(f.service, d)
	}
}

func testPNG(t *testing.T, path string, w, h int) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	if err := writePNG(path, img); err != nil {
		t.Fatal(err)
	}
}

func newTestService(t *testing.T, sys system) (*Service, *fakeDesk) {
	t.Helper()
	fd := &fakeDesk{visible: true}
	s := newService(Deps{DataDir: t.TempDir()}, sys, fd.hooks())
	fd.service = s
	return s, fd
}

func macSystem(t *testing.T, allowed bool, run func(args []string) error) system {
	return system{
		goos: "darwin", supported: true, canWindow: true,
		hasPermission: func() bool { return allowed },
		screencapture: func(_ context.Context, args []string) error { return run(args) },
		sampleColor:   func(context.Context) (uint8, uint8, uint8, bool, error) { return 0x2F, 0x6B, 0xFF, true, nil },
	}
}

func TestCaptureNativeOK(t *testing.T) {
	var gotArgs []string
	s, fd := newTestService(t, macSystem(t, true, nil))
	s.sys.screencapture = func(_ context.Context, args []string) error {
		gotArgs = args
		testPNG(t, args[len(args)-1], 30, 20)
		return nil
	}
	res := s.ScreenshotCapture(ModeFull, 2)
	if res.Status != StatusOK || res.Capture == nil || res.Capture.Width != 30 || res.Capture.Height != 20 {
		t.Fatalf("%+v", res)
	}
	if !strings.HasPrefix(res.Capture.Path, filepath.Join(s.deps.DataDir, "capture")) || gotArgs[0] != "-x" {
		t.Fatalf("%v %v", res.Capture.Path, gotArgs)
	}
	if !reflect.DeepEqual(fd.events, []string{"hide", "show"}) {
		t.Fatalf("window should be hidden then restored: %v", fd.events)
	}
}

func TestCaptureNativeCancelAndPermission(t *testing.T) {
	s, fd := newTestService(t, macSystem(t, true, func([]string) error { return os.ErrInvalid }))
	if res := s.ScreenshotCapture(ModeRegion, 0); res.Status != StatusCancelled {
		t.Fatalf("no file means cancelled: %+v", res)
	}
	if !reflect.DeepEqual(fd.events, []string{"hide", "show"}) {
		t.Fatalf("window restored after cancel: %v", fd.events)
	}
	called := false
	s2, _ := newTestService(t, macSystem(t, false, func([]string) error { called = true; return nil }))
	if res := s2.ScreenshotCapture(ModeFull, 0); res.Status != StatusPermission || called {
		t.Fatalf("permission must stop before capturing: %+v called=%v", res, called)
	}
	if info := s2.ScreenshotInfo(); !info.NeedsPermission || !info.CanWindow || !info.Supported {
		t.Fatalf("%+v", info)
	}
	if res := s.ScreenshotCapture("bogus", 0); res.Status != StatusError {
		t.Fatal("bad mode")
	}
}

func TestShortcutDeliversPending(t *testing.T) {
	s, fd := newTestService(t, macSystem(t, true, nil))
	s.sys.screencapture = func(_ context.Context, args []string) error {
		testPNG(t, args[len(args)-1], 5, 5)
		return nil
	}
	s.runScreenshotShortcut()
	p := s.ScreenshotTakePending()
	if p == nil || p.Status != StatusOK || s.ScreenshotTakePending() != nil {
		t.Fatalf("pending: %+v", p)
	}
	if fd.routes[len(fd.routes)-1] != routeScreenshot || fd.events[len(fd.events)-1] != "emit:"+EventCapture {
		t.Fatalf("%v %v", fd.routes, fd.events)
	}
}

func TestSaveTempAndPin(t *testing.T) {
	s, fd := newTestService(t, macSystem(t, true, nil))
	src := filepath.Join(t.TempDir(), "x.png")
	testPNG(t, src, 40, 10)
	raw, _ := os.ReadFile(src)
	c, err := s.ScreenshotSaveTemp(base64Std(raw))
	if err != nil || c.Width != 40 || c.Height != 10 {
		t.Fatalf("%+v %v", c, err)
	}
	if err := s.ScreenshotPin(c.Path, c.Width, c.Height); err != nil || fd.floats[len(fd.floats)-1] != pinName {
		t.Fatalf("pin: %v %v", err, fd.floats)
	}
	if err := s.ScreenshotPin(src, 40, 10); err == nil {
		t.Fatal("pinning a file outside the capture folder must fail")
	}
	if err := s.ScreenshotPin(filepath.Join(s.dir(), "..", "x.png"), 1, 1); err == nil {
		t.Fatal("path traversal")
	}
	if _, err := s.ScreenshotSaveTemp("!!"); err == nil {
		t.Fatal("bad base64")
	}
}

func TestPruneCaptures(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 5; i++ {
		p := filepath.Join(dir, "capture-"+string(rune('a'+i))+".png")
		testPNG(t, p, 1, 1)
		_ = os.Chtimes(p, time.Unix(int64(1000+i), 0), time.Unix(int64(1000+i), 0))
	}
	other := filepath.Join(dir, "colors.json")
	_ = os.WriteFile(other, []byte("[]"), 0o644)
	pruneCaptures(dir, 2)
	entries, _ := os.ReadDir(dir)
	if len(entries) != 3 {
		t.Fatalf("want 2 captures + colors.json, got %d", len(entries))
	}
	if _, err := os.Stat(filepath.Join(dir, "capture-e.png")); err != nil {
		t.Fatal("newest must stay")
	}
}

func TestPickNativeAndShortcut(t *testing.T) {
	s, fd := newTestService(t, macSystem(t, true, nil))
	res := s.ColorPickerPick()
	if res.Status != StatusOK || res.Hex != "#2F6BFF" || fd.clipboard != "" {
		t.Fatalf("%+v clip=%q", res, fd.clipboard)
	}
	s.runColorShortcut()
	if fd.clipboard != "#2F6BFF" {
		t.Fatalf("shortcut copies HEX: %q", fd.clipboard)
	}
	if h := s.ColorPickerHistory(); len(h) != 1 || h[0].Hex != "#2F6BFF" {
		t.Fatalf("history %v", h)
	}
	s.sys.sampleColor = func(context.Context) (uint8, uint8, uint8, bool, error) { return 0, 0, 0, false, nil }
	if res := s.ColorPickerPick(); res.Status != StatusCancelled {
		t.Fatalf("%+v", res)
	}
	if len(s.ColorPickerHistory()) != 1 {
		t.Fatal("cancel must not record")
	}
	if err := s.ColorPickerClear(); err != nil || len(s.ColorPickerHistory()) != 0 {
		t.Fatal("clear")
	}
}

func overlaySystem(img *image.RGBA) system {
	return system{
		goos: "windows", supported: true, overlay: true,
		grabScreen: func() (*image.RGBA, image.Rectangle, error) {
			return img, image.Rect(-100, 0, -100+img.Bounds().Dx(), img.Bounds().Dy()), nil
		},
	}
}

func TestOverlayRegionAndPick(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 100, 50))
	for y := 0; y < 50; y++ {
		for x := 0; x < 100; x++ {
			img.SetRGBA(x, y, color.RGBA{uint8(x), uint8(y), 7, 255})
		}
	}
	s, fd := newTestService(t, overlaySystem(img))
	overlayAnswer = func(s *Service, d OverlayData) {
		if _, err := os.Stat(d.Path); err != nil {
			t.Errorf("frozen image missing: %v", err)
		}
		if d.Mode == "region" {
			_ = s.ScreenshotOverlayRegion(d.ID, 0.1, 0.2, 0.5, 0.6)
		} else {
			_ = s.ScreenshotOverlayPick(d.ID, 0.5, 0.5)
		}
	}
	defer func() { overlayAnswer = nil }()

	res := s.ScreenshotCapture(ModeRegion, 0)
	if res.Status != StatusOK || res.Capture.Width != 40 || res.Capture.Height != 20 {
		t.Fatalf("%+v", res)
	}
	if fd.floats[0] != overlayName {
		t.Fatalf("overlay not shown: %v", fd.floats)
	}
	if res := s.ScreenshotCapture(ModeWindow, 0); res.Status != StatusError {
		t.Fatalf("window mode is macOS only: %+v", res)
	}
	p := s.ColorPickerPick()
	if p.Status != StatusOK || p.Hex != formatHex(50, 25, 7) {
		t.Fatalf("%+v", p)
	}
	if s.session != nil {
		t.Fatal("session should be cleared")
	}
	// the answer of a finished session is rejected
	if err := s.ScreenshotOverlayRegion("old", 0, 0, 1, 1); err == nil {
		t.Fatal("stale id accepted")
	}
}

func TestOverlayCancel(t *testing.T) {
	s, _ := newTestService(t, overlaySystem(image.NewRGBA(image.Rect(0, 0, 10, 10))))
	overlayAnswer = func(s *Service, d OverlayData) { s.ScreenshotOverlayCancel(d.ID) }
	defer func() { overlayAnswer = nil }()
	if res := s.ScreenshotCapture(ModeRegion, 0); res.Status != StatusCancelled {
		t.Fatalf("%+v", res)
	}
	if res := s.ColorPickerPick(); res.Status != StatusCancelled {
		t.Fatalf("%+v", res)
	}
}

func TestBusy(t *testing.T) {
	s, _ := newTestService(t, macSystem(t, true, nil))
	if !s.begin() {
		t.Fatal()
	}
	if s.ScreenshotCapture(ModeFull, 0).Status != StatusBusy || s.ColorPickerPick().Status != StatusBusy {
		t.Fatal("second capture while one runs must be refused")
	}
	s.end()
}

func base64Std(b []byte) string { return base64.StdEncoding.EncodeToString(b) }

func TestCaptureRegionExported(t *testing.T) {
	sharedMu.Lock()
	old := sharedInst
	sharedInst = nil
	sharedMu.Unlock()
	t.Cleanup(func() { sharedMu.Lock(); sharedInst = old; sharedMu.Unlock() })
	if res := CaptureRegion(); res.Status != StatusError {
		t.Fatalf("without a service it must fail cleanly: %+v", res)
	}
	var gotArgs []string
	s, _ := newTestService(t, macSystem(t, true, nil))
	s.sys.screencapture = func(_ context.Context, args []string) error {
		gotArgs = args
		testPNG(t, args[len(args)-1], 12, 8)
		return nil
	}
	sharedMu.Lock()
	sharedInst = s
	sharedMu.Unlock()
	res := CaptureRegion()
	if res.Status != StatusOK || res.Capture == nil || res.Capture.Width != 12 || res.Capture.Height != 8 {
		t.Fatalf("%+v", res)
	}
	if !reflect.DeepEqual(gotArgs[:5], []string{"-i", "-s", "-x", "-t", "png"}) {
		t.Fatalf("region args: %v", gotArgs)
	}
	if s.ScreenshotTakePending() != nil {
		t.Fatal("must not set the screenshot tool's pending result")
	}
}
