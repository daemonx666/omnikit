// Package models downloads and manages local model files (Whisper, background
// removal…). Models are never bundled: each is downloaded on first use after
// the user has seen its size and license, verified with SHA-256, and stored in
// <DataDir>/models.
//
// Tool packages declare their models with Register in their own Register function.
package models

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/daemonx666/omnikit/internal/logx"
)

// Model is one downloadable file.
type Model struct {
	ID          string            `json:"id"`          // "whisper-base", unique
	Group       string            `json:"group"`       // "whisper", "remove-bg" — tools list models by group
	Tools       []string          `json:"tools"`       // tool ids that use it (network permission is checked against these)
	Name        map[string]string `json:"name"`        // {"zh-CN": "…", "en": "…"}
	Description map[string]string `json:"description"` // speed/quality trade-off, languages
	URL         string            `json:"url"`
	SHA256      string            `json:"sha256"`  // lowercase hex; required
	Size        int64             `json:"size"`    // bytes; required (checked)
	File        string            `json:"file"`    // file name under <DataDir>/models
	License     string            `json:"license"` // SPDX id, e.g. "MIT"
	LicenseURL  string            `json:"licenseUrl"`
	Source      string            `json:"source"`      // project page
	Recommended bool              `json:"recommended"` // default choice in its group
}

var (
	regMu    sync.RWMutex
	registry = map[string]Model{}
	validID  = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
	validSHA = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// Register declares a model. It panics on invalid or duplicate entries (programming errors).
func Register(m Model) {
	if !validID.MatchString(m.ID) || !validSHA.MatchString(m.SHA256) || m.Size <= 0 || m.URL == "" || m.License == "" ||
		filepath.Base(m.File) != m.File || m.File == "" {
		panic("models: invalid model " + m.ID)
	}
	regMu.Lock()
	defer regMu.Unlock()
	if _, dup := registry[m.ID]; dup {
		panic("models: duplicate model " + m.ID)
	}
	registry[m.ID] = m
}

// Get returns a registered model.
func Get(id string) (Model, bool) {
	regMu.RLock()
	defer regMu.RUnlock()
	m, ok := registry[id]
	return m, ok
}

// Status is a model plus its local state.
type Status struct {
	Model
	Installed   bool    `json:"installed"`
	Downloading bool    `json:"downloading"`
	Progress    float64 `json:"progress"` // 0..1 while downloading
	Path        string  `json:"path,omitempty"`
}

// ProgressEvent is emitted as "models:progress".
type ProgressEvent struct {
	ID       string  `json:"id"`
	Done     int64   `json:"done"`
	Total    int64   `json:"total"`
	Progress float64 `json:"progress"`
	State    string  `json:"state"` // "downloading", "verifying", "done", "failed", "cancelled"
	Error    string  `json:"error,omitempty"`
}

// EventName carries ProgressEvent to the front end.
const EventName = "models:progress"

// Manager downloads and stores models.
type Manager struct {
	Dir            string // <DataDir>/models
	Client         *http.Client
	Emit           func(ProgressEvent)
	NetworkAllowed func(toolID string) bool

	mu      sync.Mutex
	running map[string]*download
	lastErr map[string]error // result of the last finished download, for Wait
}

type download struct {
	cancel   context.CancelFunc
	progress float64
	done     chan struct{}
	err      error
}

// ErrNetworkDisabled: none of the model's tools may go online (Settings → Privacy).
var ErrNetworkDisabled = errors.New("NETWORK_DISABLED")

// ErrNotInstalled: the model has not been downloaded.
var ErrNotInstalled = errors.New("MODEL_NOT_INSTALLED")

// Path returns the installed file path, or ErrNotInstalled.
func (m *Manager) Path(id string) (string, error) {
	md, ok := Get(id)
	if !ok {
		return "", fmt.Errorf("unknown model %q", id)
	}
	p := filepath.Join(m.Dir, md.File)
	fi, err := os.Stat(p)
	if err != nil || fi.Size() != md.Size {
		return "", ErrNotInstalled
	}
	return p, nil
}

// List returns models of a group ("" = all), recommended first then by size.
func (m *Manager) List(group string) []Status {
	regMu.RLock()
	var ms []Model
	for _, md := range registry {
		if group == "" || md.Group == group {
			ms = append(ms, md)
		}
	}
	regMu.RUnlock()
	sort.Slice(ms, func(i, j int) bool {
		if ms[i].Group != ms[j].Group {
			return ms[i].Group < ms[j].Group
		}
		return ms[i].Size < ms[j].Size
	})
	out := make([]Status, 0, len(ms))
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, md := range ms {
		s := Status{Model: md}
		if p, err := m.Path(md.ID); err == nil {
			s.Installed, s.Path = true, p
		}
		if d := m.running[md.ID]; d != nil {
			s.Downloading, s.Progress = true, d.progress
		}
		out = append(out, s)
	}
	return out
}

func (m *Manager) emit(e ProgressEvent) {
	if m.Emit != nil {
		m.Emit(e)
	}
}

// Download starts downloading a model in the background (no-op if installed or running).
// Progress and the result arrive as events. Wait blocks until it ends.
func (m *Manager) Download(id string) error {
	md, ok := Get(id)
	if !ok {
		return fmt.Errorf("unknown model %q", id)
	}
	if m.NetworkAllowed != nil && !slices.ContainsFunc(md.Tools, m.NetworkAllowed) {
		return ErrNetworkDisabled
	}
	if _, err := m.Path(id); err == nil {
		return nil
	}
	m.mu.Lock()
	if m.running == nil {
		m.running = map[string]*download{}
	}
	if m.running[id] != nil {
		m.mu.Unlock()
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	d := &download{cancel: cancel, done: make(chan struct{})}
	m.running[id] = d
	m.mu.Unlock()

	go func() {
		err := m.fetch(ctx, md, d)
		d.err = err
		m.mu.Lock()
		delete(m.running, id)
		if m.lastErr == nil {
			m.lastErr = map[string]error{}
		}
		m.lastErr[id] = err
		m.mu.Unlock()
		switch {
		case err == nil:
			m.emit(ProgressEvent{ID: id, Done: md.Size, Total: md.Size, Progress: 1, State: "done"})
		case ctx.Err() != nil:
			m.emit(ProgressEvent{ID: id, State: "cancelled"})
		default:
			m.emit(ProgressEvent{ID: id, State: "failed", Error: err.Error()})
		}
		cancel()
		close(d.done)
	}()
	return nil
}

// Wait blocks until a running download of id finishes and returns its error (nil if none running).
func (m *Manager) Wait(ctx context.Context, id string) error {
	m.mu.Lock()
	d := m.running[id]
	last, finished := m.lastErr[id]
	m.mu.Unlock()
	if d == nil {
		if finished && last != nil {
			return last
		}
		_, err := m.Path(id)
		return err
	}
	select {
	case <-d.done:
		return d.err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Cancel stops a running download. The partial file is kept for resuming.
func (m *Manager) Cancel(id string) {
	m.mu.Lock()
	if d := m.running[id]; d != nil {
		d.cancel()
	}
	m.mu.Unlock()
}

// Delete removes an installed model (and any partial download).
func (m *Manager) Delete(id string) error {
	md, ok := Get(id)
	if !ok {
		return fmt.Errorf("unknown model %q", id)
	}
	m.Cancel(id)
	p := filepath.Join(m.Dir, md.File)
	err1 := os.Remove(p)
	os.Remove(p + ".part")
	if err1 != nil && !errors.Is(err1, os.ErrNotExist) {
		return err1
	}
	return nil
}

func (m *Manager) client() *http.Client {
	if m.Client != nil {
		return m.Client
	}
	return &http.Client{Timeout: 0, Transport: logx.Transport(&http.Transport{Proxy: http.ProxyFromEnvironment, ResponseHeaderTimeout: 30 * time.Second}, "")}
}

// fetch downloads to <file>.part (resuming when possible), verifies size and SHA-256, then renames.
func (m *Manager) fetch(ctx context.Context, md Model, d *download) error {
	if err := os.MkdirAll(m.Dir, 0o755); err != nil {
		return err
	}
	final := filepath.Join(m.Dir, md.File)
	part := final + ".part"
	var have int64
	if fi, err := os.Stat(part); err == nil && fi.Size() < md.Size {
		have = fi.Size()
	} else {
		os.Remove(part)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, md.URL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "OmniKit")
	if have > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", have))
	}
	resp, err := m.client().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	flags := os.O_CREATE | os.O_WRONLY
	switch {
	case resp.StatusCode == http.StatusPartialContent && have > 0:
		flags |= os.O_APPEND
	case resp.StatusCode == http.StatusOK:
		have = 0
		flags |= os.O_TRUNC
	default:
		return fmt.Errorf("download failed: HTTP %d", resp.StatusCode)
	}
	f, err := os.OpenFile(part, flags, 0o644)
	if err != nil {
		return err
	}
	buf := make([]byte, 256<<10)
	done := have
	last := time.Time{}
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if done+int64(n) > md.Size {
				f.Close()
				os.Remove(part)
				return errors.New("download is larger than expected")
			}
			if _, err := f.Write(buf[:n]); err != nil {
				f.Close()
				return err
			}
			done += int64(n)
			if time.Since(last) > 200*time.Millisecond {
				last = time.Now()
				p := float64(done) / float64(md.Size)
				m.mu.Lock()
				d.progress = p
				m.mu.Unlock()
				m.emit(ProgressEvent{ID: md.ID, Done: done, Total: md.Size, Progress: p, State: "downloading"})
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			return rerr
		}
	}
	if err := f.Close(); err != nil {
		return err
	}
	if done != md.Size {
		return fmt.Errorf("download incomplete (%d of %d bytes)", done, md.Size)
	}
	m.emit(ProgressEvent{ID: md.ID, Done: done, Total: md.Size, Progress: 1, State: "verifying"})
	sum, err := fileSHA256(ctx, part)
	if err != nil {
		return err
	}
	if sum != md.SHA256 {
		os.Remove(part)
		return errors.New("checksum mismatch: the downloaded file is not the expected model")
	}
	return os.Rename(part, final)
}

func fileSHA256(ctx context.Context, path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	buf := make([]byte, 1<<20)
	for {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		n, err := f.Read(buf)
		h.Write(buf[:n])
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
