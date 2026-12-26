package workbench

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"
)

// Start is called once after the desktop loop is ready. A short tick catches
// resumes and clock changes, and writes wake us immediately.
//
//wails:ignore
func (s *Service) Start() {
	if s.ready() != nil || s.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	s.wg.Go(func() {
		tick := time.NewTicker(10 * time.Second)
		defer tick.Stop()
		for {
			if err := s.dispatch(time.Now()); err != nil {
				slog.Warn("workspace reminder sweep failed", "type", fmt.Sprintf("%T", err))
			}
			select {
			case <-ctx.Done():
				return
			case <-s.wake:
			case <-tick.C:
			}
		}
	})
}

//wails:ignore
func (s *Service) Close() {
	if s.cancel != nil {
		s.cancel()
		s.wg.Wait()
	}
	if s.db != nil {
		_ = s.db.Close()
	}
}
func (s *Service) Authorization(request bool) (bool, error) {
	if s.deps.Permission == nil {
		return false, errors.New("WORKSPACE_NOTIFICATIONS")
	}
	return s.deps.Permission(request)
}

// Habit intervals use the device's local clock. Never replay an entire night's
// missed water/break prompts. Pending tasks, events and focus timers are durable.
func habitTime(e Entry, t time.Time) (time.Time, bool) {
	inRange := func(t time.Time) bool {
		hm := t.Format("15:04")
		if e.Data["weekdays"] == true && (t.Weekday() == time.Sunday || t.Weekday() == time.Saturday) {
			return false
		}
		from, to := text(e.Data, "start"), text(e.Data, "end")
		if from != "" && to != "" && (hm < from || hm >= to) {
			return false
		}
		pause, resume := text(e.Data, "pause"), text(e.Data, "resume")
		return pause == "" || resume == "" || hm < pause || hm >= resume
	}
	next := t
	if clock := text(e.Data, "time"); clock != "" {
		parsed, err := time.Parse("15:04", clock)
		if err != nil {
			return time.Time{}, false
		}
		next = time.Date(t.Year(), t.Month(), t.Day(), parsed.Hour(), parsed.Minute(), 0, 0, t.Location())
		for range 9 {
			if next.After(t) && inRange(next) {
				return next, inRange(t)
			}
			next = next.AddDate(0, 0, 1)
		}
		return time.Time{}, false
	}
	next = t.Add(time.Duration(min(1440, max(1, number(e.Data, "interval")))) * time.Minute).Truncate(time.Minute)
	for range 60 * 24 * 8 {
		if inRange(next) {
			return next, inRange(t)
		}
		next = next.Add(time.Minute)
	}
	return time.Time{}, false
}

func (s *Service) dispatch(t time.Time) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := t.UnixMilli()
	list, err := query(tx, "SELECT "+fields+" FROM entry WHERE next_at>0 AND next_at<=? AND archived=0 AND done=0 ORDER BY next_at LIMIT 128", now)
	if err != nil || len(list) == 0 {
		return err
	}
	var notices, changed []Entry
	for _, e := range list {
		when := e.NextAt
		e.NextAt = 0
		send := true
		if e.Kind == "habit" {
			next, active := habitTime(e, t)
			if !next.IsZero() {
				e.NextAt = next.UnixMilli()
			}
			send = active && now-when < 10*60*1000
		}
		if e.Kind == "focus" {
			e.Done = true
			e.Data["completedAt"] = now
		}
		if e, err = save(tx, e, now, false); err != nil {
			return err
		}
		changed = append(changed, e)
		if !send {
			continue
		}
		n := Entry{Kind: "notice", Title: e.Title, DueAt: when, Data: map[string]any{"target": e.ID, "kind": e.Kind}}
		n, err = save(tx, n, now, false)
		if err != nil {
			return err
		}
		notices = append(notices, n)
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	s.changed(append(changed, notices...))
	if len(notices) == 0 {
		return nil
	}
	first := notices[0]
	msg := first.Title
	if len(notices) > 1 {
		msg = fmt.Sprintf("%s +%d", msg, len(notices)-1)
	}
	s.deliver(first.ID, "OmniKit", msg)
	return nil
}
func (s *Service) deliver(uid, title, body string) {
	state := "inApp"
	if s.deps.Notify != nil {
		if err := s.deps.Notify(uid, title, body); err == nil {
			state = "sent"
		} else {
			slog.Info("reminder available in app", "delivery", "inApp")
		}
	}
	if s.deps.Emit != nil {
		s.deps.Emit("workbench:reminder", map[string]string{"id": uid, "title": title, "body": body, "state": state})
	}
}

//wails:ignore
func (s *Service) Notify(title, body string) {
	r, err := s.Save([]Entry{{Kind: "notice", Title: title, Body: body, DueAt: time.Now().UnixMilli()}})
	if err == nil {
		s.deliver(r[0].ID, title, body)
	}
}
func (s *Service) NextHabit(data map[string]any) (int64, error) {
	t, _ := habitTime(Entry{Data: data}, time.Now())
	if t.IsZero() {
		return 0, errors.New("WORKSPACE_DATE")
	}
	return t.UnixMilli(), nil
}
