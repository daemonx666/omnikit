package cliptools

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/daemonx666/omnikit/internal/settings"
)

type fakeClip struct {
	mu      sync.Mutex
	seq     int64
	cur     *Content // nil = empty or private
	err     error
	reads   int
	imgSeen bool
}

func (f *fakeClip) set(c *Content) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seq++
	f.cur = c
}
func (f *fakeClip) Seq() int64 { f.mu.Lock(); defer f.mu.Unlock(); return f.seq }
func (f *fakeClip) Read(images bool) (*Content, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reads++
	f.imgSeen = images
	if f.err != nil {
		return nil, f.err
	}
	if f.cur != nil && f.cur.Kind == KindImage && !images {
		return nil, nil
	}
	return f.cur, nil
}
func (f *fakeClip) WriteText(s string) error  { f.set(&Content{Kind: KindText, Text: s}); return nil }
func (f *fakeClip) WriteImage(b []byte) error { f.set(&Content{Kind: KindImage, Image: b}); return nil }
func (f *fakeClip) WriteFiles(p []string) error {
	f.set(&Content{Kind: KindFiles, Files: p})
	return nil
}

func newWatcher(t *testing.T) (*Watcher, *fakeClip, *Store, *settings.ClipboardHistory, *time.Time) {
	t.Helper()
	s, _ := newTestStore(t, false)
	fc := &fakeClip{}
	cfg := &settings.ClipboardHistory{Enabled: true, MaxItems: 100, KeepDays: 30, Images: true}
	w := NewWatcher(fc, s, func() settings.ClipboardHistory { return *cfg })
	now := t0
	w.now = func() time.Time { return now }
	w.lastSeq = fc.Seq()
	return w, fc, s, cfg, &now
}

func listAll(t *testing.T, s *Store) []Item {
	t.Helper()
	items, _, err := s.List(Query{})
	if err != nil {
		t.Fatal(err)
	}
	return items
}

func TestWatcherRecordsChangesOnly(t *testing.T) {
	w, fc, s, _, now := newWatcher(t)
	fc.set(text("before start")) // already there when the watcher starts: not recorded
	w.lastSeq = fc.Seq()
	w.Tick()
	if len(listAll(t, s)) != 0 {
		t.Fatal("recorded the pre-existing clipboard")
	}
	reads := fc.reads
	w.Tick()
	if fc.reads != reads {
		t.Fatal("read the clipboard although the counter did not change")
	}
	fc.set(text("one"))
	w.Tick()
	*now = now.Add(time.Second)
	fc.set(text("two"))
	w.Tick()
	*now = now.Add(time.Second)
	fc.set(text("one")) // dedupe: moves to the top
	w.Tick()
	items := listAll(t, s)
	if len(items) != 2 || items[0].Preview != "one" || items[1].Preview != "two" {
		t.Fatalf("%+v", items)
	}
}

func TestWatcherSkipsPrivateEmptyAndLarge(t *testing.T) {
	w, fc, s, cfg, _ := newWatcher(t)
	fc.set(nil) // private or empty content reads as nil
	w.Tick()
	fc.set(text(strings.Repeat("a", MaxTextBytes+1)))
	w.Tick()
	fc.set(&Content{Kind: KindImage, Image: make([]byte, MaxImageBytes+1)})
	w.Tick()
	cfg.Images = false
	fc.set(&Content{Kind: KindImage, Image: testPNG(t, 4, 4)})
	w.Tick()
	if fc.imgSeen {
		t.Fatal("asked for images although they are off")
	}
	if n := len(listAll(t, s)); n != 0 {
		t.Fatalf("%d items recorded", n)
	}
	cfg.Images = true
	fc.set(&Content{Kind: KindImage, Image: testPNG(t, 4, 4)})
	w.Tick()
	if items := listAll(t, s); len(items) != 1 || items[0].Kind != KindImage {
		t.Fatalf("%+v", items)
	}
}

func TestWatcherErrorsAndRecovery(t *testing.T) {
	w, fc, s, _, _ := newWatcher(t)
	fc.err = errors.New("clipboard busy")
	fc.set(text("x"))
	w.Tick()
	if _, e := w.State(); e != "clipboard busy" {
		t.Fatalf("error %q", e)
	}
	fc.err = nil
	fc.set(text("y"))
	w.Tick()
	if _, e := w.State(); e != "" || len(listAll(t, s)) != 1 {
		t.Fatalf("no recovery: %q", e)
	}
}

func TestWatcherPrunesAndIgnoresOwnWrites(t *testing.T) {
	w, fc, s, cfg, now := newWatcher(t)
	cfg.MaxItems = 3
	for i := 0; i < 6; i++ {
		*now = now.Add(time.Second)
		fc.set(text(string(rune('a' + i))))
		w.Tick()
	}
	items := listAll(t, s)
	if len(items) != 3 || items[0].Preview != "f" || items[2].Preview != "d" {
		t.Fatalf("%+v", items)
	}
	if err := w.Write(func() error { return fc.WriteText("written by us") }); err != nil {
		t.Fatal(err)
	}
	w.Tick()
	if items := listAll(t, s); len(items) != 3 || items[0].Preview != "f" {
		t.Fatalf("own write was recorded: %+v", items)
	}
}

func TestWatcherStartStop(t *testing.T) {
	w, fc, s, _, _ := newWatcher(t)
	w.now = time.Now
	w.Start()
	w.Start() // idempotent
	if r, _ := w.State(); !r {
		t.Fatal("not running")
	}
	fc.set(text("live"))
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && len(listAll(t, s)) == 0 {
		time.Sleep(50 * time.Millisecond)
	}
	if len(listAll(t, s)) != 1 {
		t.Fatal("running watcher did not record")
	}
	w.Stop()
	w.Stop()
	if r, _ := w.State(); r {
		t.Fatal("still running")
	}
	fc.set(text("after stop"))
	time.Sleep(3 * PollInterval)
	if len(listAll(t, s)) != 1 {
		t.Fatal("recorded after stop")
	}
}

func TestEngineApplyStartsAndStops(t *testing.T) {
	d := Deps{DataDir: t.TempDir(), Settings: settings.Defaults}
	fc := &fakeClip{}
	e := newEngine(d, fc)
	svc := &Service{deps: d, e: e}
	t.Cleanup(func() {
		e.mu.Lock()
		e.stopLocked()
		e.mu.Unlock()
		if e.store != nil {
			e.store.Close()
		}
	})
	s := settings.Defaults()
	s.ClipboardHistory.Enabled = false
	e.apply(s)
	if st := svc.ClipboardStatus(); st.Running || st.Enabled {
		t.Fatalf("%+v", st)
	}
	// Encrypt off here: no keychain in tests.
	s.ClipboardHistory.Enabled, s.ClipboardHistory.Encrypt = true, false
	e.apply(s)
	if st := svc.ClipboardStatus(); !st.Running || !st.Enabled || st.Error != "" {
		t.Fatalf("%+v", st)
	}
	fc.set(text("hello"))
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if l, _ := svc.ClipboardList(Query{}); l != nil && len(l.Items) > 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	l, err := svc.ClipboardList(Query{})
	if err != nil || len(l.Items) != 1 {
		t.Fatalf("%+v %v", l, err)
	}
	// Copy back: writes the clipboard, bumps the item, and is not recorded again.
	fc.set(text("other"))
	time.Sleep(2 * PollInterval)
	l, _ = svc.ClipboardList(Query{})
	if len(l.Items) != 2 || l.Items[0].Preview != "other" {
		t.Fatalf("%+v", l.Items)
	}
	if err := svc.ClipboardCopy(l.Items[1].ID); err != nil {
		t.Fatal(err)
	}
	if fc.cur.Text != "hello" {
		t.Fatalf("clipboard = %+v", fc.cur)
	}
	time.Sleep(2 * PollInterval)
	l, _ = svc.ClipboardList(Query{})
	if len(l.Items) != 2 || l.Items[0].Preview != "hello" {
		t.Fatalf("after copy: %+v", l.Items)
	}
	// Pin, delete, clear.
	if err := svc.ClipboardPin(l.Items[1].ID, true); err != nil {
		t.Fatal(err)
	}
	if n, _ := svc.ClipboardClear(true); n != 1 {
		t.Fatal(n)
	}
	if err := svc.ClipboardDelete(l.Items[1].ID); err != nil {
		t.Fatal(err)
	}
	s.ClipboardHistory.Enabled = false
	e.apply(s)
	if st := svc.ClipboardStatus(); st.Running || st.Count != 0 {
		t.Fatalf("%+v", st)
	}
}
