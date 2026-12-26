// Package workbench owns personal records. It never reads the tool, AI or
// clipboard databases. All timestamps crossing the desktop bridge are Unix ms.
package workbench

import (
	"cmp"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

type Entry struct {
	ID        string         `json:"id"`
	Kind      string         `json:"kind"`
	Title     string         `json:"title"`
	Body      string         `json:"body"`
	Data      map[string]any `json:"data"`
	CreatedAt int64          `json:"createdAt"`
	UpdatedAt int64          `json:"updatedAt"`
	DueAt     int64          `json:"dueAt"`
	NextAt    int64          `json:"nextAt"`
	Done      bool           `json:"done"`
	Archived  bool           `json:"archived"`
}
type Deps struct {
	DataDir    string
	Emit       func(string, any)
	Notify     func(string, string, string) error
	Permission func(bool) (bool, error)
}
type Service struct {
	db      *sql.DB
	deps    Deps
	openErr error
	cancel  context.CancelFunc
	wg      sync.WaitGroup
	wake    chan struct{}
}

const fields = "id,kind,title,body,data,created_at,updated_at,due_at,next_at,done,archived"
const schema = `
CREATE TABLE IF NOT EXISTS entry(
 id TEXT PRIMARY KEY NOT NULL, kind TEXT NOT NULL, title TEXT NOT NULL,
 body TEXT NOT NULL, data TEXT NOT NULL, created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL,
 due_at INTEGER NOT NULL, next_at INTEGER NOT NULL, done INTEGER NOT NULL, archived INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS agenda ON entry(kind,archived,due_at);
CREATE INDEX IF NOT EXISTS queue ON entry(next_at) WHERE next_at>0 AND archived=0 AND done=0;
CREATE INDEX IF NOT EXISTS modified ON entry(updated_at);
CREATE VIRTUAL TABLE IF NOT EXISTS fulltext USING fts5(id UNINDEXED,title,body,tokenize='trigram');
CREATE TRIGGER IF NOT EXISTS index_added AFTER INSERT ON entry BEGIN
 INSERT INTO fulltext(rowid,id,title,body) VALUES(new.rowid,new.id,new.title,new.body);
END;
CREATE TRIGGER IF NOT EXISTS index_updated AFTER UPDATE ON entry WHEN new.title<>old.title OR new.body<>old.body BEGIN
 UPDATE fulltext SET title=new.title,body=new.body WHERE rowid=new.rowid;
END;`

var idPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,96}$`)
var conflict = errors.New("WORKSPACE_CONFLICT")
var kinds = []string{"task", "event", "note", "inbox", "habit", "focus", "notice", "profile", "log", "resume", "plugin"}

func New(d Deps) *Service {
	s := &Service{deps: d, wake: make(chan struct{}, 1)}
	s.openErr = s.open()
	if s.openErr != nil {
		slog.Error("workspace unavailable", "reason", "storage unavailable")
	}
	return s
}
func (s *Service) open() error {
	dir := filepath.Join(s.deps.DataDir, "workbench")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	file := filepath.Join(dir, "workspace.db")
	f, err := os.OpenFile(file, os.O_RDWR|os.O_CREATE, 0600)
	if err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	path := filepath.ToSlash(file)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	uri := (&url.URL{Scheme: "file", Path: path}).String()
	db, err := sql.Open("sqlite", uri+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)")
	if err != nil {
		return err
	}
	db.SetMaxOpenConns(1)
	if _, err = db.Exec(schema); err != nil {
		db.Close()
		return err
	}
	s.db = db
	return nil
}
func (s *Service) ready() error {
	if s.openErr != nil || s.db == nil {
		return errors.New("WORKSPACE_STORAGE")
	}
	return nil
}
func id() string { var b [16]byte; rand.Read(b[:]); return hex.EncodeToString(b[:]) }
func validate(e *Entry) error {
	e.Title = strings.TrimSpace(e.Title)
	if !idPattern.MatchString(e.ID) || !slices.Contains(kinds, e.Kind) || e.Title == "" || len(e.Title) > 2000 || len(e.Body) > 8<<20 {
		return errors.New("WORKSPACE_INPUT")
	}
	if e.Data == nil {
		e.Data = map[string]any{}
	}
	for _, n := range []int64{e.CreatedAt, e.UpdatedAt, e.DueAt, e.NextAt} {
		if n < 0 || n > 253402300799999 {
			return errors.New("WORKSPACE_DATE")
		}
	}
	if err := validateData(e); err != nil {
		return err
	}
	if e.Archived || e.Done {
		e.NextAt = 0
	}
	if e.Kind == "notice" || e.Kind == "profile" || e.Kind == "inbox" || e.Kind == "plugin" || e.Kind == "log" || e.Kind == "resume" {
		e.NextAt = 0
	}
	if e.Kind == "event" {
		end := number(e.Data, "endAt")
		// An imported timed VEVENT without DTEND denotes an instant.
		importedPoint := text(e.Data, "calendarNamespace") != "" && text(e.Data, "calendarUID") != "" && e.Data["allDay"] != true
		if e.DueAt == 0 || end < e.DueAt || (end == e.DueAt && !importedPoint) || end > 253402300799999 {
			return errors.New("WORKSPACE_DATE")
		}
	}
	if e.Kind == "habit" && e.NextAt > 0 && number(e.Data, "interval") < 1 && text(e.Data, "time") == "" {
		return errors.New("WORKSPACE_DATE")
	}
	if rule := text(e.Data, "repeat"); rule != "" && !slices.Contains([]string{"none", "day", "week", "month", "year", "weekday", "custom"}, rule) {
		return errors.New("WORKSPACE_REPEAT")
	}
	return nil
}
func validateData(e *Entry) error {
	bad := errors.New("WORKSPACE_DATA")
	for _, key := range []string{"tags", "days", "files"} {
		if value, ok := e.Data[key]; ok && value != nil {
			raw, err := json.Marshal(value)
			var items []string
			if err != nil || json.Unmarshal(raw, &items) != nil || len(items) > 20000 {
				return bad
			}
			for _, v := range items {
				if len(v) > 8192 {
					return bad
				}
			}
		}
	}
	if raw, ok := e.Data["subtasks"]; ok && raw != nil {
		value, err := json.Marshal(raw)
		var parts []struct {
			Title string
			Done  bool
		}
		if err != nil || json.Unmarshal(value, &parts) != nil || len(parts) > 1000 {
			return bad
		}
		for _, p := range parts {
			if strings.TrimSpace(p.Title) == "" || len(p.Title) > 2048 {
				return bad
			}
		}
	}
	if e.Kind == "habit" {
		for _, k := range []string{"time", "start", "end", "pause", "resume"} {
			if at := text(e.Data, k); at != "" {
				if _, err := time.Parse("15:04", at); err != nil {
					return errors.New("WORKSPACE_DATE")
				}
			}
		}
	}
	return nil
}
func text(d map[string]any, k string) string { v, _ := d[k].(string); return v }
func number(d map[string]any, k string) int64 {
	switch v := d[k].(type) {
	case float64:
		return int64(v)
	case int:
		return int64(v)
	case int64:
		return v
	}
	return 0
}

type scanner interface{ Scan(...any) error }

func scan(row scanner) (Entry, error) {
	var e Entry
	var data string
	if err := row.Scan(&e.ID, &e.Kind, &e.Title, &e.Body, &data, &e.CreatedAt, &e.UpdatedAt, &e.DueAt, &e.NextAt, &e.Done, &e.Archived); err != nil {
		return e, err
	}
	if err := json.Unmarshal([]byte(data), &e.Data); err != nil {
		return e, errors.New("WORKSPACE_CORRUPT")
	}
	if err := validate(&e); err != nil {
		return e, err
	}
	return e, nil
}
func query(q interface {
	Query(string, ...any) (*sql.Rows, error)
}, sqlText string, args ...any) ([]Entry, error) {
	rs, err := q.Query(sqlText, args...)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	entries := []Entry{}
	for rs.Next() {
		e, err := scan(rs)
		if err != nil {
			return nil, err
		}
		entries = append(entries, e)
	}
	return entries, rs.Err()
}
func (s *Service) List() ([]Entry, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	return query(s.db, "SELECT "+fields+" FROM entry ORDER BY updated_at DESC,id")
}
func (s *Service) Search(term string) ([]Entry, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	term = strings.TrimSpace(term)
	if term == "" || len(term) > 1024 {
		return []Entry{}, nil
	}
	if len([]rune(term)) >= 3 {
		return query(s.db, "SELECT "+fields+" FROM entry WHERE archived=0 AND id IN(SELECT id FROM fulltext WHERE fulltext MATCH ?) ORDER BY updated_at DESC LIMIT 60", "\""+strings.ReplaceAll(term, "\"", "\"\"")+"\"")
	}
	return query(s.db, "SELECT "+fields+" FROM entry WHERE archived=0 AND (instr(lower(title),lower(?)) OR instr(lower(body),lower(?))) ORDER BY updated_at DESC LIMIT 60", term, term)
}
func save(tx *sql.Tx, e Entry, now int64, merge bool) (Entry, error) {
	if e.ID == "" {
		e.ID = id()
	}
	if err := validate(&e); err != nil {
		return e, err
	}
	data, err := json.Marshal(e.Data)
	if err != nil || len(data) > 1<<20 {
		return e, errors.New("WORKSPACE_DATA")
	}
	var created, updated int64
	var kind string
	err = tx.QueryRow("SELECT kind,created_at,updated_at FROM entry WHERE id=?", e.ID).Scan(&kind, &created, &updated)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		if !merge && e.UpdatedAt != 0 {
			return e, conflict
		}
		if !merge {
			e.CreatedAt = now
		}
	case err != nil:
		return e, err
	case e.Kind != kind:
		return e, conflict
	case merge && e.UpdatedAt <= updated:
		return scan(tx.QueryRow("SELECT "+fields+" FROM entry WHERE id=?", e.ID))
	case !merge && e.UpdatedAt != updated:
		return e, conflict
	default:
		e.CreatedAt = created
	}
	if !merge {
		e.UpdatedAt = max(updated+1, now)
	}
	if e.CreatedAt <= 0 || e.UpdatedAt < e.CreatedAt || e.UpdatedAt > now+24*3600*1000 {
		return e, errors.New("WORKSPACE_DATE")
	}
	_, err = tx.Exec("INSERT INTO entry("+fields+") VALUES(?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET title=excluded.title,body=excluded.body,data=excluded.data,updated_at=excluded.updated_at,due_at=excluded.due_at,next_at=excluded.next_at,done=excluded.done,archived=excluded.archived", e.ID, e.Kind, e.Title, e.Body, string(data), e.CreatedAt, e.UpdatedAt, e.DueAt, e.NextAt, e.Done, e.Archived)
	return e, err
}
func (s *Service) batch(entries []Entry, merge bool) ([]Entry, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	if len(entries) > 50000 {
		return nil, errors.New("WORKSPACE_SIZE")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	now := time.Now().UnixMilli()
	out := make([]Entry, 0, len(entries))
	for _, e := range entries {
		v, err := save(tx, e, now, merge)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	s.changed(out)
	return out, nil
}
func (s *Service) Save(entries []Entry) ([]Entry, error) { return s.batch(entries, false) }
func (s *Service) Merge(entries []Entry) ([]Entry, error) {
	for _, e := range entries {
		if !slices.Contains([]string{"task", "event", "note", "inbox", "habit", "focus", "notice", "log"}, e.Kind) {
			return nil, errors.New("WORKSPACE_INPUT")
		}
	}
	return s.batch(entries, true)
}

// ByIDs allows another application window to reload only the rows changed in
// a transaction. Large imports use a single full refresh instead.
func (s *Service) ByIDs(ids []string) ([]Entry, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return []Entry{}, nil
	}
	if len(ids) > 256 {
		return nil, errors.New("WORKSPACE_SIZE")
	}
	params := make([]any, len(ids))
	for i, key := range ids {
		if !idPattern.MatchString(key) {
			return nil, errors.New("WORKSPACE_INPUT")
		}
		params[i] = key
	}
	return query(s.db, "SELECT "+fields+" FROM entry WHERE id IN (?"+strings.Repeat(",?", len(ids)-1)+")", params...)
}
func (s *Service) changed(rows []Entry) {
	if s.deps.Emit != nil {
		versions := make(map[string]int64)
		if len(rows) <= 256 {
			for _, row := range rows {
				versions[row.ID] = row.UpdatedAt
			}
		}
		s.deps.Emit("workbench:changed", versions)
	}
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

//wails:ignore
func (s *Service) Capture(kind, title, body string) error {
	if kind != "inbox" && kind != "note" {
		return errors.New("WORKSPACE_INPUT")
	}
	_, err := s.Save([]Entry{{Kind: kind, Title: cmp.Or(strings.TrimSpace(title), "OmniKit"), Body: body}})
	return err
}

//wails:ignore
func (s *Service) Brief(period string) (string, error) {
	if err := s.ready(); err != nil {
		return "", err
	}
	now := time.Now()
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	if period == "week" {
		start = start.AddDate(0, 0, -(int(now.Weekday())+6)%7)
	}
	end := start.AddDate(0, 0, 1)
	if period == "week" {
		end = start.AddDate(0, 0, 7)
	}
	rows, err := query(s.db, "SELECT "+fields+" FROM entry WHERE kind IN ('task','event','focus') AND archived=0 AND ((due_at>=? AND due_at<?) OR (done=1 AND updated_at>=? AND updated_at<?)) ORDER BY due_at", start.UnixMilli(), end.UnixMilli(), start.UnixMilli(), end.UnixMilli())
	if err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s — %s\n", start.Format("2006-01-02"), end.AddDate(0, 0, -1).Format("2006-01-02"))
	for _, e := range rows {
		state := " "
		if e.Done {
			state = "x"
		}
		fmt.Fprintf(&b, "- [%s] %s  %s\n", state, time.UnixMilli(cmp.Or(e.DueAt, e.UpdatedAt)).Format("01-02 15:04"), e.Title)
	}
	if len(rows) == 0 {
		b.WriteString("暂无安排 / No scheduled items")
	}
	return b.String(), nil
}
func (s *Service) Summary(period string) (string, error) { return s.Brief(period) }
