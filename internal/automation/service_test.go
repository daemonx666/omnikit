package automation

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestValidationSafety(t *testing.T) {
	base := Workflow{Name: "test", Trigger: "manual", Steps: []Step{{Type: "ai"}}}
	if validate(base) == nil {
		t.Fatal("AI without network consent accepted")
	}
	base.Steps = []Step{{Type: "file", Tool: "file.encoding", Input: "/tmp/a"}}
	if validate(base) == nil {
		t.Fatal("unrestricted processor accepted")
	}
	base.Steps = []Step{{Type: "saveFile", Input: "relative"}}
	if validate(base) == nil {
		t.Fatal("relative output path accepted")
	}
}
func TestWeeklySchedule(t *testing.T) {
	monday := time.Date(2026, time.December, 14, 10, 0, 0, 0, time.UTC)
	w := Workflow{Trigger: "weekly", At: "09:00", Weekdays: []int{1, 3, 5}}
	got := next(w, monday)
	want := time.Date(2026, time.December, 16, 9, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Fatalf("next=%v want %v", got, want)
	}
}
func TestNoOverwriteAndRetry(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "report.txt")
	if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := New(Deps{DataDir: dir, Brief: func(string) (string, error) { return "generated", nil }})
	if err != nil {
		t.Fatal(err)
	}
	w, err := s.Save(Workflow{Name: "report", Trigger: "manual", Steps: []Step{{Type: "brief", Value: "day"}, {Type: "saveFile", Input: path}}})
	if err != nil {
		t.Fatal(err)
	}
	run, err := s.Run(w.ID)
	if err != nil {
		t.Fatal(err)
	}
	s.wg.Wait()
	if got := s.History(w.ID)[0]; got.Status != "failed" || got.Error == "" {
		t.Fatalf("expected failure: %+v", got)
	}
	b, err := os.ReadFile(path)
	if err != nil || string(b) != "original" {
		t.Fatalf("overwritten: %q %v", b, err)
	}
	if _, err = s.Retry(run); err != nil {
		t.Fatal(err)
	}
	s.wg.Wait()
	if len(s.History(w.ID)) != 2 {
		t.Fatal("retry not recorded")
	}
}
func TestScheduleCompensationAndCompletion(t *testing.T) {
	dir := t.TempDir()
	var count atomic.Int32
	s, err := New(Deps{DataDir: dir, Brief: func(string) (string, error) { count.Add(1); return "brief", nil }})
	if err != nil {
		t.Fatal(err)
	}
	w, err := s.Save(Workflow{Name: "daily", Trigger: "daily", At: "09:00", Enabled: true, Steps: []Step{{Type: "brief", Value: "day"}}})
	if err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	s.data.Workflows[0].NextRun = time.Now().Add(-24 * time.Hour)
	err = s.persist()
	s.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	restarted, err := New(s.d)
	if err != nil {
		t.Fatal(err)
	}
	restarted.tick()
	restarted.wg.Wait()
	restarted.tick()
	restarted.wg.Wait()
	h := restarted.History(w.ID)
	if len(h) != 1 || h[0].Status != "done" || h[0].Output != "brief" || count.Load() != 1 {
		t.Fatalf("compensation=%+v count=%d", h, count.Load())
	}
}
func TestDuplicateRunningAndFailureRetry(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	var attempts atomic.Int32
	s, err := New(Deps{DataDir: t.TempDir(), Brief: func(string) (string, error) {
		if attempts.Add(1) == 1 {
			close(entered)
			<-release
			return "", errors.New("temporary")
		}
		return "ok", nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	w, err := s.Save(Workflow{Name: "test", Trigger: "manual", Steps: []Step{{Type: "brief"}}})
	if err != nil {
		t.Fatal(err)
	}
	run, err := s.Run(w.ID)
	if err != nil {
		t.Fatal(err)
	}
	<-entered
	if _, err = s.Run(w.ID); err == nil {
		t.Fatal("duplicate run accepted")
	}
	close(release)
	s.wg.Wait()
	if _, err = s.Retry(run); err != nil {
		t.Fatal(err)
	}
	s.wg.Wait()
	if h := s.History(w.ID); h[0].Status != "done" || h[0].Output != "ok" {
		t.Fatalf("retry=%+v", h)
	}
}
func TestFolderStampTracksDirectFiles(t *testing.T) {
	dir := t.TempDir()
	before := stamp(dir)
	path := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(path, []byte("a"), 0600); err != nil {
		t.Fatal(err)
	}
	after := stamp(dir)
	if before == after || strings.TrimSpace(after) == "" {
		t.Fatal("folder change missed")
	}
}

func TestShortcutRequiresEnabledShortcut(t *testing.T) {
	s, err := New(Deps{DataDir: t.TempDir(), Brief: func(string) (string, error) { return "ok", nil }})
	if err != nil {
		t.Fatal(err)
	}
	w, err := s.Save(Workflow{Name: "quick", Trigger: "shortcut", Steps: []Step{{Type: "brief"}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.RunShortcut(w.ID); err == nil {
		t.Fatal("disabled shortcut ran")
	}
	if err = s.SetEnabled(w.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err = s.RunShortcut(w.ID); err != nil {
		t.Fatal(err)
	}
	s.wg.Wait()
	w.Trigger = "manual"
	w.Enabled = true
	if _, err = s.Save(w); err != nil {
		t.Fatal(err)
	}
	if _, err = s.RunShortcut(w.ID); err == nil {
		t.Fatal("non-shortcut ran")
	}
}
func TestCloseCancelsBlockedAction(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	s, err := New(Deps{DataDir: t.TempDir(), Brief: func(string) (string, error) { close(entered); <-release; return "late", nil }})
	if err != nil {
		t.Fatal(err)
	}
	w, err := s.Save(Workflow{Name: "blocked", Trigger: "manual", Steps: []Step{{Type: "brief"}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Run(w.ID); err != nil {
		t.Fatal(err)
	}
	<-entered
	start := time.Now()
	s.Close()
	if time.Since(start) > 4*time.Second {
		t.Fatal("close blocked")
	}
	close(release)
	if _, err = s.Run(w.ID); err == nil {
		t.Fatal("run accepted after close")
	}
}
