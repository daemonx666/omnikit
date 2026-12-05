// Package cliptools holds utilities.clipboard-history (docs/specs/mvp.md, M4): a clipboard watcher, an SQLite history and the floating picker.
package cliptools

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/daemonx666/omnikit/internal/desktop"
	"github.com/daemonx666/omnikit/internal/jobs"
	"github.com/daemonx666/omnikit/internal/securestore"
	"github.com/daemonx666/omnikit/internal/settings"
)

// KeyPurpose is the keychain-derived key used for encrypted history.
const KeyPurpose = "clipboard-history"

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

// engine is the state shared by Register (watcher, shortcut) and Service (front-end calls).
type engine struct {
	deps Deps
	clip Clipboard
	cfg  atomic.Pointer[settings.ClipboardHistory]

	mu       sync.Mutex
	store    *Store
	watcher  *Watcher
	startErr string
}

var (
	sharedMu sync.Mutex
	shared   *engine
)

// sharedEngine returns the one engine of the app; New and Register both use it.
func sharedEngine(d Deps) *engine {
	sharedMu.Lock()
	defer sharedMu.Unlock()
	if shared == nil {
		shared = newEngine(d, NewNativeClipboard())
	}
	return shared
}

func newEngine(d Deps, c Clipboard) *engine {
	e := &engine{deps: d, clip: c}
	cur := settings.Defaults().ClipboardHistory
	if d.Settings != nil {
		cur = d.Settings().ClipboardHistory
	}
	e.cfg.Store(&cur)
	return e
}

func (e *engine) dbPath() string { return filepath.Join(e.deps.DataDir, "clipboard", "history.db") }

func (e *engine) keyFn() ([]byte, error) {
	if e.deps.Secure == nil {
		return nil, errors.New("keychain is not available")
	}
	return e.deps.Secure.DeriveKey(KeyPurpose)
}

// openStore opens the database on first use. It never touches the keychain.
func (e *engine) openStore() (*Store, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.openStoreLocked()
}

func (e *engine) openStoreLocked() (*Store, error) {
	if e.store != nil {
		return e.store, nil
	}
	if e.deps.DataDir == "" {
		return nil, errors.New("no data folder")
	}
	s, err := OpenStore(e.dbPath(), e.keyFn)
	if err != nil {
		return nil, err
	}
	s.encrypt = e.cfg.Load().Encrypt
	e.store = s
	return s, nil
}

func (e *engine) config() settings.ClipboardHistory { return *e.cfg.Load() }

// apply reacts to saved settings: starts or stops the watcher, re-encodes rows
// when encryption changed and prunes. Safe to call repeatedly.
func (e *engine) apply(s settings.Settings) {
	cfg := s.ClipboardHistory
	e.cfg.Store(&cfg)
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.store == nil {
		if _, err := os.Stat(e.dbPath()); err != nil && !cfg.Enabled {
			e.stopLocked()
			return // nothing recorded yet and nothing to record
		}
		if _, err := e.openStoreLocked(); err != nil {
			e.startErr = err.Error()
			return
		}
	}
	e.startErr = ""
	if err := e.store.SetEncrypt(cfg.Encrypt); err != nil {
		slog.Warn("clipboard history: encryption change", "err", err)
		e.startErr = err.Error()
		e.stopLocked()
		return
	}
	if _, err := e.store.Prune(cfg.MaxItems, cfg.KeepDays, time.Now()); err != nil {
		slog.Warn("clipboard history: prune", "err", err)
	}
	if !cfg.Enabled {
		e.stopLocked()
		return
	}
	if err := e.store.Prepare(); err != nil {
		e.startErr = err.Error()
		e.stopLocked()
		return
	}
	if e.watcher == nil {
		e.watcher = NewWatcher(e.clip, e.store, e.config)
	}
	e.watcher.Start()
}

func (e *engine) stopLocked() {
	if e.watcher != nil {
		e.watcher.Stop()
	}
}

// Service holds methods the front end calls directly.
type Service struct {
	deps Deps
	e    *engine
}

// New returns the service.
func New(d Deps) *Service { return &Service{deps: d, e: sharedEngine(d)} }

// Register adds job processors and desktop actions. Called once before the app runs.
func Register(reg *jobs.Registry, d Deps) {
	_ = reg
	e := sharedEngine(d)
	if d.Desktop == nil {
		return
	}
	d.Desktop.Handle(desktop.Action{
		ID:    settings.ShortcutClipboard,
		Label: map[string]string{"zh-CN": "剪贴板历史", "en": "Clipboard History"},
		Run: func() {
			d.Desktop.Float("clipboard-history", desktop.FloatOptions{Width: 460, Height: 560, HideOnBlur: true})
		},
	})
	d.Desktop.Subscribe(e.apply)
	if d.Settings != nil {
		go e.apply(d.Settings())
	}
}
