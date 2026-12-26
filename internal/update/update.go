// Package update asks GitHub whether a newer OmniKit has been released.
//
// It sends one GET for the list of releases, with no user data, at most once a
// day (and when the user presses "Check for updates"). It never downloads or
// installs anything: the front end shows the release and opens its page.
package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/daemonx666/omnikit/internal/logx"
	"github.com/daemonx666/omnikit/internal/settings"
)

// ReleasesURL lists OmniKit's releases, pre-releases included
// (/releases/latest would skip them).
const ReleasesURL = "https://api.github.com/repos/daemonx666/omnikit/releases?per_page=20"

// EventName is emitted with a Status whenever it changes.
const EventName = "update:status"

// Timing of automatic checks.
const (
	Interval     = 24 * time.Hour
	StartupDelay = 10 * time.Second
	Timeout      = 15 * time.Second
)

// Release is a newer version the user can download.
type Release struct {
	Version     string `json:"version"` // without the "v"
	Prerelease  bool   `json:"prerelease"`
	PublishedAt string `json:"publishedAt"` // RFC 3339
	Notes       string `json:"notes"`       // Markdown
	URL         string `json:"url"`         // release page
}

// Status is what the front end and the tray show.
type Status struct {
	Current string `json:"current"`
	// Latest is a newer release the user has not skipped; nil if none.
	Latest *Release `json:"latest"`
	// Skipped is the newest release when the user chose to skip it.
	Skipped   string `json:"skipped"`
	CheckedAt int64  `json:"checkedAt"` // Unix ms of the last check, 0 = never (this run)
	Checking  bool   `json:"checking"`
	Error     string `json:"error"`
}

// Deps connects the checker to the app.
type Deps struct {
	Version  string
	Settings func() settings.Settings
	// Update changes settings and saves them (so every window sees the change).
	Update func(func(*settings.Settings)) error
	// Emit sends a status to the front end and the tray.
	Emit   func(Status)
	Client *http.Client // nil = a client with the system proxy and Timeout
	URL    string       // "" = ReleasesURL
	Now    func() time.Time
	// Delay before the first automatic check; 0 = StartupDelay.
	Delay time.Duration
}

// Service checks for updates; its exported methods are bound to the front end.
type Service struct {
	d      Deps
	mu     sync.Mutex
	status Status
	newest *Release // newest newer release, skipped or not
	run    sync.Mutex
	kick   chan struct{}
}

// New returns a checker. Call Start to run automatic checks.
func New(d Deps) *Service {
	if d.Client == nil {
		d.Client = &http.Client{Timeout: Timeout, Transport: logx.Transport(&http.Transport{Proxy: http.ProxyFromEnvironment}, "")}
	}
	if d.URL == "" {
		d.URL = ReleasesURL
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Delay == 0 {
		d.Delay = StartupDelay
	}
	return &Service{d: d, status: Status{Current: d.Version}, kick: make(chan struct{}, 1)}
}

// UpdateStatus returns the current status.
func (s *Service) UpdateStatus() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status
}

// UpdateCheckNow checks right away, whatever the settings say (the user asked).
func (s *Service) UpdateCheckNow() Status {
	ctx, cancel := context.WithTimeout(context.Background(), Timeout)
	defer cancel()
	s.check(ctx, false)
	return s.UpdateStatus()
}

// UpdateSkip stops showing version until a newer one appears ("" un-skips).
func (s *Service) UpdateSkip(version string) Status {
	if s.d.Update != nil {
		if err := s.d.Update(func(c *settings.Settings) { c.UpdateSkip = version }); err != nil {
			slog.Warn("save skipped version", "err", err)
		}
	}
	s.mu.Lock()
	s.applyLocked(version)
	st := s.status
	s.mu.Unlock()
	s.emit(st)
	return st
}

// Start runs automatic checks until ctx ends: StartupDelay after launch unless
// the last check was less than Interval ago, then every Interval. Turning the
// setting off stops them; turning it on resumes them (call Poke).
func (s *Service) Start(ctx context.Context) {
	go func() {
		wait := s.d.Delay
		if last := s.d.Settings().UpdateLastCheck; last > 0 {
			since := s.d.Now().Sub(time.UnixMilli(last))
			if since >= 0 && since < Interval {
				wait = max(Interval-since, s.d.Delay)
			}
		}
		t := time.NewTimer(wait)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-s.kick:
				// Settings changed; re-read them below without waiting.
			case <-t.C:
				if s.d.Settings().UpdateCheck {
					c, cancel := context.WithTimeout(ctx, Timeout)
					s.check(c, true)
					cancel()
				}
				t.Reset(Interval)
			}
		}
	}()
}

// Poke wakes the scheduler after a settings change.
func (s *Service) Poke() {
	select {
	case s.kick <- struct{}{}:
	default:
	}
}

func (s *Service) check(ctx context.Context, automatic bool) {
	if !s.run.TryLock() {
		return // a check is already running
	}
	defer s.run.Unlock()
	s.mu.Lock()
	s.status.Checking, s.status.Error = true, ""
	st := s.status
	s.mu.Unlock()
	s.emit(st)

	rel, err := s.fetch(ctx)
	now := s.d.Now()
	s.mu.Lock()
	s.status.Checking = false
	s.status.CheckedAt = now.UnixMilli()
	if err != nil {
		s.status.Error = err.Error()
		slog.Warn("update check failed", "err", logx.Scrub(err.Error()), "automatic", automatic)
	} else {
		s.newest = rel
		s.applyLocked(s.d.Settings().UpdateSkip)
		latest := "none"
		if rel != nil {
			latest = rel.Version
		}
		slog.Info("update check", "current", s.d.Version, "newest", latest, "automatic", automatic)
	}
	st = s.status
	s.mu.Unlock()
	if err == nil && automatic && s.d.Update != nil {
		if e := s.d.Update(func(c *settings.Settings) { c.UpdateLastCheck = now.UnixMilli() }); e != nil {
			slog.Warn("save last update check", "err", e)
		}
	}
	s.emit(st)
}

// applyLocked fills Latest/Skipped from newest and the skipped version.
func (s *Service) applyLocked(skip string) {
	s.status.Latest, s.status.Skipped = nil, ""
	if s.newest == nil {
		return
	}
	if skip != "" && s.newest.Version == skip {
		s.status.Skipped = skip
		return
	}
	r := *s.newest
	s.status.Latest = &r
}

func (s *Service) emit(st Status) {
	if s.d.Emit != nil {
		s.d.Emit(st)
	}
}

type ghRelease struct {
	TagName     string `json:"tag_name"`
	Draft       bool   `json:"draft"`
	Prerelease  bool   `json:"prerelease"`
	Body        string `json:"body"`
	HTMLURL     string `json:"html_url"`
	PublishedAt string `json:"published_at"`
}

// ErrRateLimited means GitHub refused the request for now.
var ErrRateLimited = errors.New("GitHub rate limit reached, try again later")

func (s *Service) fetch(ctx context.Context) (*Release, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.d.URL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "OmniKit/"+s.d.Version)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := s.d.Client.Do(req)
	if err != nil {
		var ue interface{ Unwrap() error }
		if errors.As(err, &ue) {
			err = ue.Unwrap() // drop the URL net/http adds
		}
		return nil, err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests:
		return nil, ErrRateLimited
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("GitHub answered %s", resp.Status)
	}
	var list []ghRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&list); err != nil {
		return nil, fmt.Errorf("unreadable answer from GitHub: %w", err)
	}
	return pick(s.d.Version, list), nil
}

// pick returns the newest release newer than current, or nil. Drafts and
// unparseable tags are ignored; pre-releases count only when current is itself
// a pre-release (any 0.x version, or one with a "-" suffix).
func pick(current string, list []ghRelease) *Release {
	cur, ok := Parse(current)
	if !ok {
		return nil
	}
	allowPre := cur.Major == 0 || cur.Pre != ""
	var best *ghRelease
	var bestV Version
	for i := range list {
		r := &list[i]
		if r.Draft {
			continue
		}
		v, ok := Parse(r.TagName)
		if !ok {
			continue
		}
		if (r.Prerelease || v.Pre != "") && !allowPre {
			continue
		}
		if Compare(v, cur) <= 0 {
			continue
		}
		if best == nil || Compare(v, bestV) > 0 {
			best, bestV = r, v
		}
	}
	if best == nil {
		return nil
	}
	return &Release{
		Version:     strings.TrimPrefix(best.TagName, "v"),
		Prerelease:  best.Prerelease,
		PublishedAt: best.PublishedAt,
		Notes:       best.Body,
		URL:         best.HTMLURL,
	}
}
