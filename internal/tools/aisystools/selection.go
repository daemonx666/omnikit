package aisystools

import (
	"context"
	"errors"
	"strings"
	"time"
)

// Where a selection came from.
const (
	SourceAccessibility = "accessibility" // read from the focused control (macOS)
	SourceCopy          = "copy"          // simulated Copy, clipboard restored afterwards
	SourceClipboard     = "clipboard"     // no permission to read the selection: the clipboard text as it was
	SourceNone          = "none"          // nothing selected
)

// Selection is what the translate float window receives.
type Selection struct {
	Text   string `json:"text"`
	Source string `json:"source"`
	// NeedsPermission is true when the selection could not be read because OmniKit lacks the
	// macOS Accessibility permission (Text is then the clipboard text, if any).
	NeedsPermission bool   `json:"needsPermission"`
	Error           string `json:"error,omitempty"`
}

// The three operating-system layers the selection reader needs. Tests replace them.

// accessibility reads the selected text of the focused control without touching the clipboard.
type accessibility interface {
	// Trusted reports whether OmniKit may use the accessibility / input APIs. It never prompts.
	Trusted() bool
	SelectedText() (string, error)
}

// pasteboard is the system clipboard.
type pasteboard interface {
	// ChangeCount increases whenever the clipboard content changes.
	ChangeCount() int
	Text() string
	// Snapshot captures everything on the clipboard; Restore puts it back; Release frees a snapshot that is not restored.
	Snapshot() any
	Restore(snap any)
	Release(snap any)
}

// keyboard simulates the Copy shortcut in the frontmost app.
type keyboard interface {
	// ModifiersHeld is true while the user still holds Shift, Alt/Option, Control, Command or Windows
	// (the global shortcut that started us), which would turn the simulated Copy into another shortcut.
	ModifiersHeld() bool
	Copy() error
}

var errNoAccessibility = errors.New("accessibility text is not available on this system")

// grabber reads the selected text of the frontmost app.
type grabber struct {
	ax accessibility
	pb pasteboard
	kb keyboard

	sleep          func(time.Duration)
	poll           time.Duration
	copyTimeout    time.Duration // how long to wait for the clipboard to change after the simulated Copy
	releaseTimeout time.Duration // how long to wait for the user to let go of the shortcut keys
}

func newGrabber(ax accessibility, pb pasteboard, kb keyboard) *grabber {
	return &grabber{ax: ax, pb: pb, kb: kb, sleep: time.Sleep, poll: 15 * time.Millisecond, copyTimeout: 400 * time.Millisecond, releaseTimeout: 600 * time.Millisecond}
}

func blank(s string) bool { return strings.TrimSpace(s) == "" }

// waitFor polls cond until it is true, the timeout passes (counted in poll steps) or ctx ends.
func (g *grabber) waitFor(ctx context.Context, timeout time.Duration, cond func() bool) bool {
	for waited := time.Duration(0); ; waited += g.poll {
		if cond() {
			return true
		}
		if waited >= timeout || ctx.Err() != nil {
			return false
		}
		g.sleep(g.poll)
	}
}

// Grab returns the current selection. Order: accessibility, then a simulated Copy with the clipboard
// saved and restored. Without permission it returns the clipboard text and says so.
func (g *grabber) Grab(ctx context.Context) Selection {
	if !g.ax.Trusted() {
		return Selection{Text: g.pb.Text(), Source: SourceClipboard, NeedsPermission: true}
	}
	if text, err := g.ax.SelectedText(); err == nil && !blank(text) {
		return Selection{Text: text, Source: SourceAccessibility}
	}
	text, err := g.viaCopy(ctx)
	if err != nil {
		return Selection{Source: SourceNone, Error: err.Error()}
	}
	if blank(text) {
		return Selection{Source: SourceNone}
	}
	return Selection{Text: text, Source: SourceCopy}
}

// viaCopy presses Copy in the frontmost app and reads what arrives on the clipboard.
// The previous clipboard content is always put back afterwards.
func (g *grabber) viaCopy(ctx context.Context) (string, error) {
	// Let go of the shortcut keys first; if the user keeps holding them, Copy() clears them itself.
	g.waitFor(ctx, g.releaseTimeout, func() bool { return !g.kb.ModifiersHeld() })
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	snap := g.pb.Snapshot()
	before := g.pb.ChangeCount()
	if err := g.kb.Copy(); err != nil {
		g.pb.Release(snap)
		return "", err
	}
	changed := g.waitFor(ctx, g.copyTimeout, func() bool { return g.pb.ChangeCount() != before })
	if !changed {
		// Nothing was copied (no selection, or the app ignored the key): the clipboard is untouched.
		g.pb.Release(snap)
		return "", nil
	}
	text := g.pb.Text()
	g.pb.Restore(snap)
	return text, nil
}
