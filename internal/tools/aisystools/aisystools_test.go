package aisystools

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/daemonx666/omnikit/internal/desktop"
	"github.com/daemonx666/omnikit/internal/tools/capturetools"
)

type recorder struct {
	mu     sync.Mutex
	floats []string
	opts   map[string]desktop.FloatOptions
	hidden []string
	routes []string
	events []string
}

func (r *recorder) hooks(capture func() capturetools.CaptureResult) hooks {
	r.opts = map[string]desktop.FloatOptions{}
	return hooks{
		float:     func(n string, o desktop.FloatOptions) { r.floats = append(r.floats, n); r.opts[n] = o },
		hideFloat: func(n string) { r.hidden = append(r.hidden, n) },
		showMain:  func(route string) { r.routes = append(r.routes, route) },
		emit:      func(e string, _ any) { r.events = append(r.events, e) },
		capture:   capture,
	}
}

func testSystem(pb *fakePB, kb *fakeKB, ax *fakeAX) system {
	return system{goos: "test", ax: ax, pb: pb, kb: kb, openAccessibility: func() error { return nil }}
}

func writePNG(t *testing.T, w, h int) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "c.png")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, image.NewRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestSelectionShortcutOpensFloat(t *testing.T) {
	pb := &fakePB{text: "keep"}
	kb := &fakeKB{pb: pb, copyInto: str("你好 world")}
	rec := &recorder{}
	s := newService(Deps{}, testSystem(pb, kb, &fakeAX{trusted: true, err: errNoAccessibility}), rec.hooks(nil))
	s.grab.sleep = func(d time.Duration) {}
	s.runSelectionShortcut()
	if len(rec.floats) != 1 || rec.floats[0] != translateFloat {
		t.Fatalf("%v", rec.floats)
	}
	o := rec.opts[translateFloat]
	sel, ok := o.Data.(Selection)
	if !ok || sel.Text != "你好 world" || sel.Source != SourceCopy || !o.HideOnBlur || o.Width != 460 || o.Height != 320 {
		t.Fatalf("%+v %+v", o, sel)
	}
	if pb.text != "keep" {
		t.Fatal("clipboard must be restored")
	}
}

func TestPinSwitchesWindow(t *testing.T) {
	rec := &recorder{}
	s := newService(Deps{}, testSystem(&fakePB{}, &fakeKB{}, &fakeAX{}), rec.hooks(nil))
	s.AiSelectionPin(PinData{Text: "a", Translation: "b", Target: "zh"})
	if len(rec.hidden) != 1 || rec.hidden[0] != translateFloat || rec.floats[0] != translatePinFloat || rec.opts[translatePinFloat].HideOnBlur {
		t.Fatalf("%+v %+v", rec.hidden, rec.opts)
	}
	if info := s.AiSelectionInfo(); info.Trusted || !info.CanOpenSettings {
		t.Fatalf("%+v", info)
	}
}

func TestAskScreenShortcutHandoff(t *testing.T) {
	path := writePNG(t, 30, 20)
	rec := &recorder{}
	res := capturetools.CaptureResult{Status: capturetools.StatusOK, Capture: &capturetools.Capture{Path: path, Width: 30, Height: 20}}
	s := newService(Deps{}, testSystem(&fakePB{}, &fakeKB{}, &fakeAX{}), rec.hooks(func() capturetools.CaptureResult { return res }))
	s.runAskScreenShortcut()
	if len(rec.routes) != 1 || rec.routes[0] != routeAskScreen || len(rec.events) != 1 || rec.events[0] != EventAskScreen {
		t.Fatalf("%v %v", rec.routes, rec.events)
	}
	p := s.AiAskScreenTakePending()
	if p == nil || p.Status != "ok" || p.Image == nil || p.Image.Width != 30 || p.Image.Height != 20 || !strings.HasPrefix(p.Image.DataURL, "data:image/png;base64,") {
		t.Fatalf("%+v", p)
	}
	if s.AiAskScreenTakePending() != nil {
		t.Fatal("pending is consumed once")
	}
}

func TestAskScreenCancelAndPermission(t *testing.T) {
	rec := &recorder{}
	cur := capturetools.CaptureResult{Status: capturetools.StatusCancelled}
	s := newService(Deps{}, testSystem(&fakePB{}, &fakeKB{}, &fakeAX{}), rec.hooks(func() capturetools.CaptureResult { return cur }))
	s.runAskScreenShortcut()
	if len(rec.routes) != 0 || s.AiAskScreenTakePending() != nil {
		t.Fatal("cancel must do nothing")
	}
	cur = capturetools.CaptureResult{Status: capturetools.StatusPermission}
	s.runAskScreenShortcut()
	if p := s.AiAskScreenTakePending(); p == nil || p.Status != "permission" || len(rec.routes) != 1 {
		t.Fatalf("the page must be told about the missing permission: %+v", p)
	}
	if r := s.AiAskScreenCapture(); r.Status != "permission" {
		t.Fatalf("%+v", r)
	}
}

func TestAskScreenMissingFileAndBusy(t *testing.T) {
	rec := &recorder{}
	var s *Service
	nested := ""
	s = newService(Deps{}, testSystem(&fakePB{}, &fakeKB{}, &fakeAX{}), rec.hooks(func() capturetools.CaptureResult {
		nested = s.AiAskScreenCapture().Status // a second capture while one runs
		return capturetools.CaptureResult{Status: capturetools.StatusOK, Capture: &capturetools.Capture{Path: filepath.Join(t.TempDir(), "gone.png")}}
	}))
	if r := s.AiAskScreenCapture(); r.Status != "error" || r.Error == "" {
		t.Fatalf("%+v", r)
	}
	if nested != "busy" {
		t.Fatalf("nested = %q", nested)
	}
}
