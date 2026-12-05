package localfiles

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestServeRegisteredOnlyWithRange(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a b.txt")
	os.WriteFile(p, []byte("0123456789"), 0o644)
	r := New()
	u, err := r.URL(p)
	if err != nil {
		t.Fatal(err)
	}
	h := r.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(299) }))

	req := httptest.NewRequest("GET", u, nil)
	req.Header.Set("Range", "bytes=2-4")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	body, _ := io.ReadAll(rec.Body)
	if rec.Code != 206 || string(body) != "234" {
		t.Fatalf("%d %q", rec.Code, body)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", Prefix+"deadbeef/x", nil))
	if rec.Code != 404 {
		t.Fatalf("unregistered: %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/index.html", nil))
	if rec.Code != 299 {
		t.Fatal("pass-through broken")
	}
	if u2, _ := r.URL(p); u2 != u {
		t.Fatal("token not stable")
	}
}
