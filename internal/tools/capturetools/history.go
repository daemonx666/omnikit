package capturetools

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// MaxColorHistory is how many picked colors are remembered.
const MaxColorHistory = 50

// ColorEntry is one picked color.
type ColorEntry struct {
	// Hex is "#RRGGBB".
	Hex string `json:"hex"`
	// At is when it was picked, in Unix milliseconds.
	At int64 `json:"at"`
}

// colorHistory is a small JSON file with the most recent picks, newest first.
type colorHistory struct {
	mu   sync.Mutex
	path string
}

func newColorHistory(dir string) *colorHistory {
	return &colorHistory{path: filepath.Join(dir, "colors.json")}
}

func (h *colorHistory) loadLocked() []ColorEntry {
	data, err := os.ReadFile(h.path)
	if err != nil {
		return []ColorEntry{}
	}
	var in []ColorEntry
	if json.Unmarshal(data, &in) != nil {
		return []ColorEntry{}
	}
	return sanitizeColors(in)
}

// sanitizeColors drops invalid entries, normalizes case and caps the length.
func sanitizeColors(in []ColorEntry) []ColorEntry {
	out := make([]ColorEntry, 0, len(in))
	for _, e := range in {
		if !validHex(e.Hex) {
			continue
		}
		e.Hex = upperHex(e.Hex)
		out = append(out, e)
		if len(out) == MaxColorHistory {
			break
		}
	}
	return out
}

func upperHex(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'a' && c <= 'f' {
			b[i] = c - 32
		}
	}
	return string(b)
}

func (h *colorHistory) saveLocked(list []ColorEntry) error {
	if err := os.MkdirAll(filepath.Dir(h.path), 0o755); err != nil {
		return err
	}
	data, err := json.Marshal(list)
	if err != nil {
		return err
	}
	tmp := h.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, h.path)
}

// List returns the history, newest first.
func (h *colorHistory) List() []ColorEntry {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.loadLocked()
}

// Add records hex at the front; an older entry with the same color is replaced.
func (h *colorHistory) Add(hex string, at time.Time) ([]ColorEntry, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	hex = upperHex(hex)
	list := []ColorEntry{{Hex: hex, At: at.UnixMilli()}}
	for _, e := range h.loadLocked() {
		if e.Hex != hex {
			list = append(list, e)
		}
	}
	list = sanitizeColors(list)
	return list, h.saveLocked(list)
}

// Clear forgets every color.
func (h *colorHistory) Clear() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.saveLocked([]ColorEntry{})
}
