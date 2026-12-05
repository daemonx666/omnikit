package cliptools

import (
	"log/slog"
	"sync"
	"time"

	"github.com/daemonx666/omnikit/internal/settings"
)

// PollInterval is how often the watcher checks the clipboard change counter.
const PollInterval = 400 * time.Millisecond

// Watcher records clipboard changes into a Store while it is running.
type Watcher struct {
	clip  Clipboard
	store *Store
	cfg   func() settings.ClipboardHistory
	now   func() time.Time

	mu        sync.Mutex // guards the fields below and serializes clipboard reads/writes
	lastSeq   int64
	lastPrune time.Time
	running   bool
	lastErr   string
	stop      chan struct{}
	done      chan struct{}
}

// NewWatcher returns a stopped watcher. cfg is read on every tick.
func NewWatcher(c Clipboard, s *Store, cfg func() settings.ClipboardHistory) *Watcher {
	return &Watcher{clip: c, store: s, cfg: cfg, now: time.Now}
}

// Start begins polling. What is on the clipboard right now is not recorded; only later copies are.
func (w *Watcher) Start() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.running {
		return
	}
	w.running, w.lastErr = true, ""
	w.lastSeq = w.clip.Seq()
	w.stop, w.done = make(chan struct{}), make(chan struct{})
	go w.loop(w.stop, w.done)
}

// Stop ends polling and waits for the loop to exit.
func (w *Watcher) Stop() {
	w.mu.Lock()
	if !w.running {
		w.mu.Unlock()
		return
	}
	w.running = false
	stop, done := w.stop, w.done
	w.mu.Unlock()
	close(stop)
	<-done
}

// State reports whether the watcher runs and the last error ("" if none).
func (w *Watcher) State() (running bool, lastErr string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.running, w.lastErr
}

func (w *Watcher) loop(stop, done chan struct{}) {
	defer close(done)
	t := time.NewTicker(PollInterval)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			w.Tick()
		}
	}
}

// Tick checks the clipboard once. Exported so tests can drive it.
func (w *Watcher) Tick() {
	w.mu.Lock()
	defer w.mu.Unlock()
	seq := w.clip.Seq()
	now := w.now()
	if seq == w.lastSeq {
		// Age-based pruning also needs to happen when nothing is copied.
		if now.Sub(w.lastPrune) > 10*time.Minute {
			w.prune(now)
		}
		return
	}
	w.lastSeq = seq
	cfg := w.cfg()
	c, err := w.clip.Read(cfg.Images)
	if err != nil {
		w.lastErr = err.Error()
		return
	}
	if c == nil {
		return
	}
	switch {
	case c.Kind == KindText && len(c.Text) > MaxTextBytes,
		c.Kind == KindImage && (!cfg.Images || len(c.Image) > MaxImageBytes):
		return
	case c.Kind == KindText && len(c.Text) == 0:
		return
	}
	if _, _, err := w.store.Add(c, now); err != nil {
		w.lastErr = err.Error()
		slog.Warn("clipboard history: cannot record", "err", err)
		return
	}
	w.lastErr = ""
	w.prune(now)
}

func (w *Watcher) prune(now time.Time) {
	w.lastPrune = now
	cfg := w.cfg()
	if _, err := w.store.Prune(cfg.MaxItems, cfg.KeepDays, now); err != nil {
		slog.Warn("clipboard history: prune", "err", err)
	}
}

// Write runs f (a clipboard write) and remembers the resulting counter so the
// watcher does not record our own write as a new copy.
func (w *Watcher) Write(f func() error) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := f(); err != nil {
		return err
	}
	w.lastSeq = w.clip.Seq()
	return nil
}
