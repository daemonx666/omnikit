package update

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/daemonx666/omnikit/internal/settings"
)

func TestCompare(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"0.10.0", "0.9.0", 1},
		{"1.0.0", "1.0.0-rc.1", 1},
		{"1.0.0-rc.2", "1.0.0-rc.10", -1},
		{"1.0.0-alpha", "1.0.0-alpha.1", -1},
		{"1.0.0-1", "1.0.0-alpha", -1},
		{"v2.0.0", "2.0.0", 0},
		{"2.0.0+build", "2.0.0", 0},
	}
	for _, c := range cases {
		a, ok1 := Parse(c.a)
		b, ok2 := Parse(c.b)
		if !ok1 || !ok2 {
			t.Fatalf("parse %q %q", c.a, c.b)
		}
		if got := Compare(a, b); got != c.want {
			t.Errorf("Compare(%s, %s) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
	for _, bad := range []string{"", "1.2", "1.2.x", "01.2.3", "1.2.3-", "latest", "v1"} {
		if _, ok := Parse(bad); ok {
			t.Errorf("Parse(%q) should fail", bad)
		}
	}
}

func TestPick(t *testing.T) {
	list := []ghRelease{
		{TagName: "v0.3.0", Draft: true},
		{TagName: "v0.2.0", Prerelease: true, HTMLURL: "u2", Body: "notes"},
		{TagName: "oops"},
		{TagName: "v0.1.0", Prerelease: true},
	}
	r := pick("0.1.0", list)
	if r == nil || r.Version != "0.2.0" || r.URL != "u2" || r.Notes != "notes" {
		t.Fatalf("%+v", r)
	}
	if r := pick("0.2.0", list); r != nil {
		t.Fatalf("no newer release expected, got %+v", r)
	}
	// A stable version ignores pre-releases.
	stable := []ghRelease{{TagName: "v1.1.0-beta.1", Prerelease: true}, {TagName: "v1.0.1"}}
	if r := pick("1.0.0", stable); r == nil || r.Version != "1.0.1" {
		t.Fatalf("%+v", r)
	}
	if r := pick("1.0.1", stable); r != nil {
		t.Fatalf("pre-release offered to a stable version: %+v", r)
	}
}

type fake struct {
	mu   sync.Mutex
	s    settings.Settings
	hits int
}

func newChecker(t *testing.T, f *fake, tags ...string) (*Service, *httptest.Server) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.hits++
		f.mu.Unlock()
		if r.Header.Get("User-Agent") != "OmniKit/0.1.0" {
			t.Errorf("User-Agent %q", r.Header.Get("User-Agent"))
		}
		var list []ghRelease
		for _, tag := range tags {
			list = append(list, ghRelease{TagName: tag, Prerelease: true, HTMLURL: "https://example/" + tag})
		}
		json.NewEncoder(w).Encode(list)
	}))
	t.Cleanup(srv.Close)
	s := New(Deps{
		Version: "0.1.0",
		Settings: func() settings.Settings {
			f.mu.Lock()
			defer f.mu.Unlock()
			return f.s
		},
		Update: func(fn func(*settings.Settings)) error {
			f.mu.Lock()
			defer f.mu.Unlock()
			fn(&f.s)
			return nil
		},
		URL: srv.URL,
	})
	return s, srv
}

func TestCheckAndSkip(t *testing.T) {
	f := &fake{s: settings.Defaults()}
	s, _ := newChecker(t, f, "v0.2.0")
	st := s.UpdateCheckNow()
	if st.Error != "" || st.Latest == nil || st.Latest.Version != "0.2.0" {
		t.Fatalf("%+v", st)
	}
	st = s.UpdateSkip("0.2.0")
	if st.Latest != nil || st.Skipped != "0.2.0" || f.s.UpdateSkip != "0.2.0" {
		t.Fatalf("%+v", st)
	}
	// Checking again keeps it skipped.
	if st = s.UpdateCheckNow(); st.Latest != nil {
		t.Fatalf("%+v", st)
	}
	// A manual check does not move the automatic schedule.
	if f.s.UpdateLastCheck != 0 {
		t.Fatal("manual check saved UpdateLastCheck")
	}
}

func TestNewerThanSkippedIsShown(t *testing.T) {
	f := &fake{s: settings.Defaults()}
	f.s.UpdateSkip = "0.2.0"
	s, _ := newChecker(t, f, "v0.2.0", "v0.2.1")
	if st := s.UpdateCheckNow(); st.Latest == nil || st.Latest.Version != "0.2.1" {
		t.Fatalf("%+v", st)
	}
}

func TestAutomaticCheck(t *testing.T) {
	for _, on := range []bool{false, true} {
		f := &fake{s: settings.Defaults()}
		f.s.UpdateCheck = on
		s, _ := newChecker(t, f, "v0.2.0")
		s.d.Delay = 10 * time.Millisecond
		ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
		s.Start(ctx)
		<-ctx.Done()
		cancel()
		f.mu.Lock()
		hits, last := f.hits, f.s.UpdateLastCheck
		f.mu.Unlock()
		if !on && hits != 0 {
			t.Fatalf("%d requests while off", hits)
		}
		if on && (hits != 1 || last == 0) {
			t.Fatalf("on: hits=%d last=%d", hits, last)
		}
	}
}

func TestRecentCheckDelaysStartup(t *testing.T) {
	f := &fake{s: settings.Defaults()}
	f.s.UpdateLastCheck = time.Now().Add(-time.Hour).UnixMilli()
	s, _ := newChecker(t, f, "v0.2.0")
	s.d.Delay = 10 * time.Millisecond
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	s.Start(ctx)
	<-ctx.Done()
	if f.hits != 0 {
		t.Fatal("checked again within a day")
	}
}

func TestFailureIsReported(t *testing.T) {
	f := &fake{s: settings.Defaults()}
	s := New(Deps{Version: "0.1.0", Settings: func() settings.Settings { return f.s }, URL: "http://127.0.0.1:1/none"})
	st := s.UpdateCheckNow()
	if st.Error == "" || st.Checking || st.Latest != nil {
		t.Fatalf("%+v", st)
	}
}
