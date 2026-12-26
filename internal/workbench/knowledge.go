package workbench

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/daemonx666/omnikit/internal/textextract"
	fsrs "github.com/open-spaced-repetition/go-fsrs/v3"
	"path/filepath"
	"time"
)

// Review saves the scheduling state and the history item atomically. Revision
// checks stop an older window from grading the same card twice.
func (s *Service) Review(uid string, version int64, grade int) (Entry, error) {
	if err := s.ready(); err != nil {
		return Entry{}, err
	}
	if grade < 1 || grade > 4 {
		return Entry{}, errors.New("WORKSPACE_INPUT")
	}
	e, err := scan(s.db.QueryRow("SELECT "+fields+" FROM entry WHERE id=? AND kind='note' AND archived=0", uid))
	if err != nil {
		return Entry{}, err
	}
	if e.UpdatedAt != version {
		return Entry{}, conflict
	}
	now := time.Now()
	if text(e.Data, "mode") == "fixed" {
		interval := max(1, min(3650, number(e.Data, "interval")))
		if grade == 1 {
			interval = 1
		}
		e.DueAt = now.AddDate(0, 0, int(interval)).UnixMilli()
	} else {
		card := fsrs.NewCard()
		if v, ok := e.Data["fsrs"]; ok && v != nil {
			raw, er := json.Marshal(v)
			if er != nil || json.Unmarshal(raw, &card) != nil || card.State < fsrs.New || card.State > fsrs.Relearning || card.Difficulty < 0 || card.Difficulty > 10 || card.Stability < 0 || card.Stability > 1e7 || card.LastReview.After(now) {
				return Entry{}, errors.New("WORKSPACE_REVIEW")
			}
		}
		schedule := fsrs.NewFSRS(fsrs.DefaultParam()).Next(card, now, fsrs.Rating(grade))
		e.Data["fsrs"] = schedule.Card
		e.DueAt = schedule.Card.Due.UnixMilli()
	}
	if e.Data["remind"] == true {
		e.NextAt = e.DueAt
	} else {
		e.NextAt = 0
	}
	e.Data["lastReview"] = now.UnixMilli()
	e.Data["reviews"] = number(e.Data, "reviews") + 1
	results, err := s.Save([]Entry{e, {Kind: "log", Title: e.Title, Done: true, Data: map[string]any{"action": "review", "target": e.ID, "grade": grade, "next": e.DueAt}}})
	if err != nil {
		return Entry{}, err
	}
	return results[0], nil
}
func (s *Service) Document(path string) (Entry, error) {
	if !filepath.IsAbs(path) {
		return Entry{}, errors.New("WORKSPACE_INPUT")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	doc, err := textextract.File(ctx, path)
	if err != nil {
		return Entry{}, err
	}
	if doc.Truncated || len(doc.Text) > 8<<20 {
		return Entry{}, errors.New("WORKSPACE_SIZE")
	}
	return Entry{Kind: "note", Title: filepath.Base(path), Body: doc.Text, Data: map[string]any{"source": path, "format": "document"}}, nil
}
