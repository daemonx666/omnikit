package logx

import (
	"log/slog"
	"net/http"
	"strings"
	"time"
)

// Transport wraps base (nil = http.DefaultTransport) so every request logs its
// target, status code and duration; never the path, query or body. target is
// what the log shows: "" logs the host, a label such as "ai" hides it (for
// addresses the user typed, which may be private).
func Transport(base http.RoundTripper, target string) http.RoundTripper {
	if base == nil {
		base = http.DefaultTransport
	}
	return &transport{base: base, target: target}
}

type transport struct {
	base   http.RoundTripper
	target string
}

func (t *transport) RoundTrip(req *http.Request) (*http.Response, error) {
	start := time.Now()
	resp, err := t.base.RoundTrip(req)
	target := t.target
	if target == "" {
		target = req.URL.Hostname()
	}
	attrs := []any{"target", target, "method", req.Method, "ms", time.Since(start).Milliseconds()}
	switch {
	case err != nil:
		slog.Warn("http", append(attrs, "err", Scrub(errString(err, req)))...)
	case resp.StatusCode >= 400:
		slog.Warn("http", append(attrs, "status", resp.StatusCode)...)
	default:
		slog.Info("http", append(attrs, "status", resp.StatusCode)...)
	}
	return resp, err
}

// errString drops the URL that net/http puts in its errors.
func errString(err error, req *http.Request) string {
	s := err.Error()
	if u := req.URL.String(); u != "" {
		s = strings.ReplaceAll(s, u, "<url>")
	}
	return s
}
