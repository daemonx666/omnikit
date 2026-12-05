package aisystools

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeAX struct {
	trusted bool
	text    string
	err     error
	calls   int
}

func (f *fakeAX) Trusted() bool { return f.trusted }
func (f *fakeAX) SelectedText() (string, error) {
	f.calls++
	return f.text, f.err
}

// fakePB behaves like a clipboard; copyInto is what the frontmost app puts there when Copy is pressed.
type fakePB struct {
	text      string
	other     string // non-text content, to prove the snapshot keeps it
	count     int
	snapshots int
	released  int
	restored  int
}
type pbSnap struct{ text, other string }

func (p *fakePB) ChangeCount() int { return p.count }
func (p *fakePB) Text() string     { return p.text }
func (p *fakePB) Snapshot() any    { p.snapshots++; return pbSnap{p.text, p.other} }
func (p *fakePB) Restore(s any) {
	v := s.(pbSnap)
	p.text, p.other = v.text, v.other
	p.count++
	p.restored++
}
func (p *fakePB) Release(any) { p.released++ }

type fakeKB struct {
	pb        *fakePB
	copyInto  *string // nil: the app ignores Copy
	err       error
	copies    int
	heldPolls int // ModifiersHeld stays true for this many calls
	polls     int
}

func (k *fakeKB) ModifiersHeld() bool {
	k.polls++
	return k.polls <= k.heldPolls
}
func (k *fakeKB) Copy() error {
	k.copies++
	if k.err != nil {
		return k.err
	}
	if k.copyInto != nil {
		k.pb.text, k.pb.other = *k.copyInto, ""
		k.pb.count++
	}
	return nil
}

func newTestGrabber(ax *fakeAX, pb *fakePB, kb *fakeKB) (*grabber, *time.Duration) {
	g := newGrabber(ax, pb, kb)
	var slept time.Duration
	g.sleep = func(d time.Duration) { slept += d }
	return g, &slept
}

func str(s string) *string { return &s }

func TestAccessibilityWins(t *testing.T) {
	pb := &fakePB{text: "old"}
	kb := &fakeKB{pb: pb}
	g, _ := newTestGrabber(&fakeAX{trusted: true, text: "hello"}, pb, kb)
	sel := g.Grab(context.Background())
	if sel.Text != "hello" || sel.Source != SourceAccessibility || kb.copies != 0 || pb.snapshots != 0 {
		t.Fatalf("%+v copies=%d", sel, kb.copies)
	}
}

func TestCopyFallbackRestoresClipboard(t *testing.T) {
	pb := &fakePB{text: "my old clipboard", other: "image-bytes"}
	kb := &fakeKB{pb: pb, copyInto: str("selected words")}
	g, _ := newTestGrabber(&fakeAX{trusted: true, err: errors.New("no AX")}, pb, kb)
	sel := g.Grab(context.Background())
	if sel.Text != "selected words" || sel.Source != SourceCopy {
		t.Fatalf("%+v", sel)
	}
	if pb.text != "my old clipboard" || pb.other != "image-bytes" {
		t.Fatalf("clipboard must be restored completely: %q %q", pb.text, pb.other)
	}
	if pb.restored != 1 || pb.released != 0 {
		t.Fatalf("restored=%d released=%d", pb.restored, pb.released)
	}
}

func TestCopyRestoresEmptyClipboard(t *testing.T) {
	pb := &fakePB{}
	kb := &fakeKB{pb: pb, copyInto: str("x")}
	g, _ := newTestGrabber(&fakeAX{trusted: true, err: errNoAccessibility}, pb, kb)
	if sel := g.Grab(context.Background()); sel.Text != "x" || pb.text != "" {
		t.Fatalf("%+v clipboard=%q", sel, pb.text)
	}
}

func TestCopyTimeoutLeavesClipboardAlone(t *testing.T) {
	pb := &fakePB{text: "keep"}
	kb := &fakeKB{pb: pb} // the app ignores Copy
	g, slept := newTestGrabber(&fakeAX{trusted: true, text: "  "}, pb, kb)
	sel := g.Grab(context.Background())
	if sel.Source != SourceNone || sel.Text != "" || sel.NeedsPermission {
		t.Fatalf("%+v", sel)
	}
	if pb.text != "keep" || pb.restored != 0 || pb.released != 1 {
		t.Fatalf("untouched clipboard must not be rewritten: %+v", pb)
	}
	if *slept < g.copyTimeout || *slept > g.copyTimeout+g.poll {
		t.Fatalf("should wait about the timeout, waited %v", *slept)
	}
}

func TestCopyOfNonTextRestores(t *testing.T) {
	pb := &fakePB{text: "t"}
	kb := &fakeKB{pb: pb, copyInto: str("")} // the app copied something without text
	g, _ := newTestGrabber(&fakeAX{trusted: true, err: errNoAccessibility}, pb, kb)
	if sel := g.Grab(context.Background()); sel.Source != SourceNone || pb.text != "t" {
		t.Fatalf("%+v %q", sel, pb.text)
	}
}

func TestNotTrustedUsesClipboardAndNeverPressesKeys(t *testing.T) {
	pb := &fakePB{text: "from clipboard"}
	kb := &fakeKB{pb: pb, copyInto: str("zzz")}
	ax := &fakeAX{trusted: false, text: "should not be read"}
	g, _ := newTestGrabber(ax, pb, kb)
	sel := g.Grab(context.Background())
	if sel.Source != SourceClipboard || sel.Text != "from clipboard" || !sel.NeedsPermission {
		t.Fatalf("%+v", sel)
	}
	if kb.copies != 0 || ax.calls != 0 || pb.snapshots != 0 || pb.text != "from clipboard" {
		t.Fatalf("no input simulation without permission: copies=%d ax=%d", kb.copies, ax.calls)
	}
}

func TestWaitsForShortcutKeysToBeReleased(t *testing.T) {
	pb := &fakePB{}
	kb := &fakeKB{pb: pb, copyInto: str("w"), heldPolls: 5}
	g, slept := newTestGrabber(&fakeAX{trusted: true, err: errNoAccessibility}, pb, kb)
	sel := g.Grab(context.Background())
	if sel.Text != "w" || kb.copies != 1 || *slept != 5*g.poll {
		t.Fatalf("%+v copies=%d slept=%v", sel, kb.copies, *slept)
	}
}

func TestKeysNeverReleasedStillCopiesAfterTimeout(t *testing.T) {
	pb := &fakePB{}
	kb := &fakeKB{pb: pb, copyInto: str("w"), heldPolls: 1 << 30}
	g, slept := newTestGrabber(&fakeAX{trusted: true, err: errNoAccessibility}, pb, kb)
	sel := g.Grab(context.Background())
	if sel.Text != "w" || kb.copies != 1 {
		t.Fatalf("%+v", sel)
	}
	if *slept < g.releaseTimeout || *slept > g.releaseTimeout+g.poll {
		t.Fatalf("release wait must be bounded: %v", *slept)
	}
}

func TestCopyErrorAndCancel(t *testing.T) {
	pb := &fakePB{text: "k"}
	kb := &fakeKB{pb: pb, err: errors.New("denied")}
	g, _ := newTestGrabber(&fakeAX{trusted: true, err: errNoAccessibility}, pb, kb)
	sel := g.Grab(context.Background())
	if sel.Error != "denied" || sel.Source != SourceNone || pb.text != "k" || pb.released != 1 {
		t.Fatalf("%+v %+v", sel, pb)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	kb2 := &fakeKB{pb: pb, heldPolls: 3}
	g2, _ := newTestGrabber(&fakeAX{trusted: true, err: errNoAccessibility}, pb, kb2)
	if sel := g2.Grab(ctx); sel.Error == "" || kb2.copies != 0 {
		t.Fatalf("cancelled grab must not press keys: %+v", sel)
	}
}
