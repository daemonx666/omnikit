package workbench

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func fixture(t *testing.T) *Service {
	t.Helper()
	s := New(Deps{DataDir: t.TempDir()})
	if s.openErr != nil {
		t.Fatal(s.openErr)
	}
	t.Cleanup(s.Close)
	return s
}
func add(t *testing.T, s *Service, e Entry) Entry {
	t.Helper()
	saved, err := s.Save([]Entry{e})
	if err != nil {
		t.Fatal(err)
	}
	return saved[0]
}
func TestPersistenceAndSearch(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "资料 #1")
	s := New(Deps{DataDir: dir})
	if s.openErr != nil {
		t.Fatal(s.openErr)
	}
	e := add(t, s, Entry{Kind: "note", Title: "云平台设计", Body: "weekly Review 数据传输 archive"})
	if e.CreatedAt == 0 || e.UpdatedAt != e.CreatedAt || e.ID == "" {
		t.Fatal(e)
	}
	s.Close()
	s = New(Deps{DataDir: dir})
	defer s.Close()
	for _, term := range []string{"weekly", "review", "平台", "云平台", "数据传输"} {
		result, err := s.Search(term)
		if err != nil || len(result) != 1 || result[0].ID != e.ID {
			t.Fatalf("%s %v %v", term, result, err)
		}
	}
	e.Body = "updated"
	saved := add(t, s, e)
	if _, err := s.Save([]Entry{e}); !errors.Is(err, conflict) {
		t.Fatalf("stale write %v", err)
	}
	old, err := s.Search("weekly")
	if err != nil || len(old) != 0 {
		t.Fatalf("stale index %#v %v", old, err)
	}
	saved.Archived = true
	add(t, s, saved)
	if r, err := s.Search("updated"); err != nil || len(r) > 0 {
		t.Fatalf("archive %v %v", r, err)
	}
}
func TestAtomicChangesAndMerge(t *testing.T) {
	s := fixture(t)
	task := add(t, s, Entry{Kind: "task", Title: "first"})
	bad := []Entry{{Kind: "inbox", Title: "lost"}, {Kind: "event", Title: "end before start", DueAt: 100, Data: map[string]any{"endAt": 99}}}
	if _, err := s.Save(bad); err == nil {
		t.Error("invalid event allowed")
	}
	if rows, err := s.List(); err != nil || len(rows) != 1 {
		t.Fatal("partial transaction", rows, err)
	}
	for _, x := range []Entry{{Kind: "x", Title: "bad"}, {Kind: "note", Title: " "}, {Kind: "task", Title: "bad", Data: map[string]any{"subtasks": "bad"}}, {ID: "../escape", Kind: "inbox", Title: "bad"}} {
		if _, err := s.Save([]Entry{x}); err == nil {
			t.Errorf("invalid row accepted %+v", x)
		}
	}
	task.Title = "newer"
	next := add(t, s, task)
	stale, err := s.Merge([]Entry{task})
	if err != nil || len(stale) == 0 || stale[0].UpdatedAt != next.UpdatedAt {
		t.Fatalf("merge stale returned %v %v", stale, err)
	}
	next.UpdatedAt++
	next.Title = "from mobile"
	if result, err := s.Merge([]Entry{next}); err != nil || result[0].Title != "from mobile" {
		t.Fatal(err)
	}
	if _, err := s.Merge([]Entry{{Kind: "plugin", Title: "bad", ID: "plugin", CreatedAt: 1, UpdatedAt: 2}}); err == nil {
		t.Error("unsupported import")
	}
}
func TestConcurrentEditors(t *testing.T) {
	s := fixture(t)
	e := add(t, s, Entry{Kind: "task", Title: "one"})
	var saved, clashes atomic.Int32
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			_, err := s.Save([]Entry{e})
			if errors.Is(err, conflict) {
				clashes.Add(1)
			} else if err == nil {
				saved.Add(1)
			} else {
				t.Errorf("write %v", err)
			}
		})
	}
	wg.Wait()
	if saved.Load() != 1 || clashes.Load() != 5 {
		t.Fatalf("saved %d conflict %d", saved.Load(), clashes.Load())
	}
}
func TestResumeSweepSnoozeAndComplete(t *testing.T) {
	dir := t.TempDir()
	s := New(Deps{DataDir: dir})
	now := time.Now()
	past := now.Add(-time.Hour).UnixMilli()
	task := add(t, s, Entry{Kind: "task", Title: "missed", DueAt: past, NextAt: past})
	add(t, s, Entry{Kind: "task", Title: "closed", DueAt: past, NextAt: past, Done: true})
	add(t, s, Entry{Kind: "focus", Title: "timer", DueAt: past, NextAt: past})
	s.Close()
	var delivered int
	s = New(Deps{DataDir: dir, Notify: func(uid, title, body string) error { delivered++; return os.ErrPermission }})
	defer s.Close()
	for range 2 {
		if err := s.dispatch(now); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	notices := 0
	for _, e := range rows {
		if e.Kind == "notice" {
			notices++
		}
		if e.Kind == "focus" && !e.Done {
			t.Error("timer incomplete")
		}
		if e.ID == task.ID {
			task = e
		}
	}
	if notices != 2 || delivered != 1 || task.NextAt != 0 {
		t.Fatalf("notices=%d,delivered=%d,due=%d", notices, delivered, task.NextAt)
	}
	task.NextAt = now.Add(10 * time.Minute).UnixMilli()
	add(t, s, task)
	if err := s.dispatch(now.Add(time.Minute)); err != nil || delivered != 1 {
		t.Fatal(err)
	}
	if err := s.dispatch(now.Add(11 * time.Minute)); err != nil || delivered != 2 {
		t.Fatal(err)
	}
}
func TestWorkingHours(t *testing.T) {
	e := Entry{Kind: "habit", Data: map[string]any{"interval": 45, "weekdays": true, "start": "09:00", "end": "18:00", "pause": "12:00", "resume": "13:00"}}
	fri := time.Date(2026, 12, 18, 17, 45, 0, 0, time.Local)
	next, active := habitTime(e, fri)
	if !active || next.Weekday() != time.Monday || next.Hour() != 9 || next.Minute() != 0 {
		t.Fatal(next, active)
	}
	noon := fri.Add(-6 * time.Hour)
	next, _ = habitTime(e, noon)
	if next.Hour() != 13 || next.Minute() != 0 {
		t.Fatal(next)
	}
	e.Data["time"] = "15:00"
	next, active = habitTime(e, fri.AddDate(0, 0, 1))
	if active || next.Hour() != 15 || next.Weekday() != time.Monday {
		t.Fatal(next, active)
	}
}
func TestReviewAndDocument(t *testing.T) {
	s := fixture(t)
	path := filepath.Join(t.TempDir(), "note.md")
	if err := os.WriteFile(path, []byte("# local note"), 0600); err != nil {
		t.Fatal(err)
	}
	doc, err := s.Document(path)
	if err != nil || !strings.Contains(doc.Body, "local note") {
		t.Fatal(doc, err)
	}
	doc.Data["remind"] = true
	doc = add(t, s, doc)
	if _, err = s.Review(doc.ID, doc.UpdatedAt, 5); err == nil {
		t.Error("invalid grade")
	}
	graded, err := s.Review(doc.ID, doc.UpdatedAt, 3)
	if err != nil || graded.DueAt <= time.Now().UnixMilli() || graded.DueAt != graded.NextAt || graded.Data["fsrs"] == nil {
		t.Fatal(graded, err)
	}
	if _, err = s.Review(doc.ID, doc.UpdatedAt, 4); !errors.Is(err, conflict) {
		t.Fatalf("review conflict %v", err)
	}
	rows, err := s.List()
	if err != nil || len(rows) != 2 {
		t.Fatal(rows, err)
	}
	graded.Data["mode"] = "fixed"
	graded.Data["interval"] = 5
	graded = add(t, s, graded)
	graded, err = s.Review(graded.ID, graded.UpdatedAt, 4)
	if err != nil || time.Until(time.UnixMilli(graded.DueAt)) < 118*time.Hour {
		t.Fatal(graded, err)
	}
}
