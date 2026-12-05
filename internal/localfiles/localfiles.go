// Package localfiles lets the WebView load local files (video/audio previews,
// model files) through the app's asset server, without file:// access.
//
// A file must be registered first; it is then served at /_local/<token>/<name>
// with Range support (seeking in <video>). Tokens are random and live until the
// app quits, so pages cannot read arbitrary paths.
package localfiles

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Prefix is the URL path prefix handled by the middleware.
const Prefix = "/_local/"

// Registry maps tokens to file paths.
type Registry struct {
	mu     sync.RWMutex
	byTok  map[string]string
	byPath map[string]string
}

// New returns an empty registry.
func New() *Registry { return &Registry{byTok: map[string]string{}, byPath: map[string]string{}} }

// URL registers path and returns the URL the WebView can load it from.
func (r *Registry) URL(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	fi, err := os.Stat(abs)
	if err != nil {
		return "", err
	}
	if fi.IsDir() {
		return "", os.ErrInvalid
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	tok, ok := r.byPath[abs]
	if !ok {
		b := make([]byte, 16)
		rand.Read(b)
		tok = hex.EncodeToString(b)
		r.byTok[tok] = abs
		r.byPath[abs] = tok
	}
	return Prefix + tok + "/" + url.PathEscape(filepath.Base(abs)), nil
}

// Middleware serves registered files and passes everything else on.
func (r *Registry) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if !strings.HasPrefix(req.URL.Path, Prefix) {
			next.ServeHTTP(w, req)
			return
		}
		rest := strings.TrimPrefix(req.URL.Path, Prefix)
		tok, _, _ := strings.Cut(rest, "/")
		r.mu.RLock()
		path, ok := r.byTok[tok]
		r.mu.RUnlock()
		if !ok || (req.Method != http.MethodGet && req.Method != http.MethodHead) {
			http.NotFound(w, req)
			return
		}
		f, err := os.Open(path)
		if err != nil {
			http.NotFound(w, req)
			return
		}
		defer f.Close()
		fi, err := f.Stat()
		if err != nil {
			http.NotFound(w, req)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		http.ServeContent(w, req, fi.Name(), fi.ModTime(), f)
	})
}

// Service exposes URL to the front end.
type Service struct{ r *Registry }

// NewService wraps a registry.
func NewService(r *Registry) *Service { return &Service{r: r} }

// LocalURL returns a URL the WebView can use for a local file (e.g. <video src>).
func (s *Service) LocalURL(path string) (string, error) { return s.r.URL(path) }
