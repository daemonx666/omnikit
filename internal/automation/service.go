package automation

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/daemonx666/omnikit/internal/ai"
	"github.com/daemonx666/omnikit/internal/jobs"
	"github.com/daemonx666/omnikit/internal/outpath"
)

type Deps struct {
	DataDir  string
	Registry *jobs.Registry
	AI       *ai.Gateway
	Brief    func(string) (string, error)
	Capture  func(string, string, string) error
	Notify   func(string, string)
	Emit     func(string, any)
}
type Step struct {
	Type         string          `json:"type"`
	Value        string          `json:"value"`
	Title        string          `json:"title"`
	Tool         string          `json:"tool"`
	Input        string          `json:"input"`
	Options      json.RawMessage `json:"options"`
	AllowNetwork bool            `json:"allowNetwork"`
}
type Workflow struct {
	ID              string    `json:"id"`
	Name            string    `json:"name"`
	Enabled         bool      `json:"enabled"`
	Trigger         string    `json:"trigger"`
	IntervalMinutes int       `json:"intervalMinutes"`
	At              string    `json:"at"`
	Weekdays        []int     `json:"weekdays"`
	WatchPath       string    `json:"watchPath"`
	Steps           []Step    `json:"steps"`
	NextRun         time.Time `json:"nextRun"`
	WatchStamp      string    `json:"watchStamp"`
}
type RunRecord struct {
	ID         string    `json:"id"`
	WorkflowID string    `json:"workflowId"`
	Name       string    `json:"name"`
	Status     string    `json:"status"`
	Started    time.Time `json:"started"`
	Ended      time.Time `json:"ended"`
	DurationMS int64     `json:"durationMs"`
	Error      string    `json:"error"`
	Output     string    `json:"output"`
}
type state struct {
	Workflows []Workflow  `json:"workflows"`
	Runs      []RunRecord `json:"runs"`
}
type Service struct {
	d          Deps
	mu         sync.Mutex
	data       state
	active     map[string]bool
	cancel     context.CancelFunc
	ctx        context.Context
	cancelRuns context.CancelFunc
	closed     bool
	wg         sync.WaitGroup
}

func New(d Deps) (*Service, error) {
	if d.DataDir == "" {
		return nil, errors.New("data directory required")
	}
	ctx, cancelRuns := context.WithCancel(context.Background())
	s := &Service{d: d, active: map[string]bool{}, ctx: ctx, cancelRuns: cancelRuns}
	b, err := os.ReadFile(filepath.Join(d.DataDir, "automation.json"))
	if err == nil {
		if err = json.Unmarshal(b, &s.data); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	for i := range s.data.Runs {
		if s.data.Runs[i].Status == "running" {
			s.data.Runs[i].Status = "failed"
			s.data.Runs[i].Error = "Interrupted by application shutdown"
			s.data.Runs[i].Ended = time.Now()
		}
	}
	return s, nil
}
func (s *Service) persist() error {
	if err := os.MkdirAll(s.d.DataDir, 0700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(s.d.DataDir, "automation-*.tmp")
	if err != nil {
		return err
	}
	if err = f.Chmod(0600); err != nil {
		f.Close()
		return err
	}
	if _, err = f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(s.d.DataDir, "automation.json"))
}
func id() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprint(time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}
func (s *Service) List() []Workflow {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, _ := json.Marshal(s.data.Workflows)
	var out []Workflow
	json.Unmarshal(b, &out)
	if out == nil {
		return []Workflow{}
	}
	return out
}
func validate(w Workflow) error {
	if strings.TrimSpace(w.Name) == "" || len(w.Steps) == 0 {
		return errors.New("name and at least one step required")
	}
	if !slices.Contains([]string{"manual", "interval", "daily", "weekly", "file", "shortcut"}, w.Trigger) {
		return errors.New("invalid trigger")
	}
	if w.Trigger == "interval" && w.IntervalMinutes < 1 {
		return errors.New("interval must be at least one minute")
	}
	if w.Trigger == "daily" || w.Trigger == "weekly" {
		if _, err := time.Parse("15:04", w.At); err != nil {
			return errors.New("time must be HH:MM")
		}
	}
	if w.Trigger == "weekly" {
		if len(w.Weekdays) == 0 {
			return errors.New("at least one weekday required")
		}
		for _, d := range w.Weekdays {
			if d < 0 || d > 6 {
				return errors.New("invalid weekday")
			}
		}
	}
	if w.Trigger == "file" && strings.TrimSpace(w.WatchPath) == "" {
		return errors.New("watch path required")
	}
	for _, a := range w.Steps {
		if !slices.Contains([]string{"brief", "ai", "notify", "note", "inbox", "file", "saveFile"}, a.Type) {
			return errors.New("invalid action")
		}
		if a.Type == "ai" && !a.AllowNetwork {
			return errors.New("AI requires explicit network permission")
		}
		if a.Type == "file" && (!slices.Contains([]string{"image.resize", "image.convert", "image.compress", "image.strip-exif", "image.watermark-text", "image.compress-target", "image.app-icon", "pdf.compress", "office.md-to-word", "data.convert"}, a.Tool) || a.Input == "") {
			return errors.New("file action requires an allowed tool and input")
		}
		if a.Type == "saveFile" && (!filepath.IsAbs(a.Input) || a.Input == "") {
			return errors.New("absolute output path required")
		}
	}
	return nil
}
func next(w Workflow, now time.Time) time.Time {
	switch w.Trigger {
	case "interval":
		return now.Add(time.Duration(w.IntervalMinutes) * time.Minute)
	case "weekly":
		t, _ := time.Parse("15:04", w.At)
		for offset := 0; offset <= 7; offset++ {
			d := now.AddDate(0, 0, offset)
			candidate := time.Date(d.Year(), d.Month(), d.Day(), t.Hour(), t.Minute(), 0, 0, now.Location())
			if candidate.After(now) && slices.Contains(w.Weekdays, int(candidate.Weekday())) {
				return candidate
			}
		}
	case "daily":
		t, _ := time.Parse("15:04", w.At)
		n := time.Date(now.Year(), now.Month(), now.Day(), t.Hour(), t.Minute(), 0, 0, now.Location())
		if !n.After(now) {
			n = n.AddDate(0, 0, 1)
		}
		return n
	}
	return time.Time{}
}
func stamp(path string) string {
	f, e := os.Stat(path)
	if e != nil {
		return ""
	}
	if !f.IsDir() {
		return fmt.Sprintf("%d:%d", f.ModTime().UnixNano(), f.Size())
	}
	entries, e := os.ReadDir(path)
	if e != nil {
		return ""
	}
	h := sha256.New()
	for _, entry := range entries {
		if !entry.Type().IsRegular() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return ""
		}
		fmt.Fprintf(h, "%q:%d:%d\n", entry.Name(), info.ModTime().UnixNano(), info.Size())
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}
func (s *Service) Save(w Workflow) (Workflow, error) {
	if err := validate(w); err != nil {
		return w, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if w.ID == "" {
		w.ID = id()
	}
	w.NextRun = next(w, time.Now())
	if w.Trigger == "file" {
		w.WatchStamp = stamp(w.WatchPath)
	}
	i := slices.IndexFunc(s.data.Workflows, func(v Workflow) bool { return v.ID == w.ID })
	if i < 0 {
		s.data.Workflows = append(s.data.Workflows, w)
	} else {
		s.data.Workflows[i] = w
	}
	return w, s.persist()
}
func (s *Service) SetEnabled(id string, on bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.data.Workflows {
		w := &s.data.Workflows[i]
		if w.ID == id {
			if err := validate(*w); err != nil {
				return err
			}
			w.Enabled = on
			if on {
				w.NextRun = next(*w, time.Now())
				w.WatchStamp = stamp(w.WatchPath)
			}
			return s.persist()
		}
	}
	return errors.New("workflow not found")
}
func (s *Service) History(workflowID string) []RunRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []RunRecord{}
	for i := len(s.data.Runs) - 1; i >= 0; i-- {
		r := s.data.Runs[i]
		if workflowID == "" || r.WorkflowID == workflowID {
			out = append(out, r)
		}
	}
	return out
}
func (s *Service) Run(workflowID string) (string, error) { return s.run(workflowID, false) }

// RunShortcut atomically checks that a shortcut workflow is still enabled.
func (s *Service) RunShortcut(workflowID string) (string, error) { return s.run(workflowID, true) }

func (s *Service) run(workflowID string, shortcut bool) (string, error) {
	s.mu.Lock()
	if s.closed || s.ctx.Err() != nil {
		s.mu.Unlock()
		return "", errors.New("automation service is shutting down")
	}
	var w Workflow
	found := false
	for _, x := range s.data.Workflows {
		if x.ID == workflowID {
			w = x
			found = true
			break
		}
	}
	if !found {
		s.mu.Unlock()
		return "", errors.New("workflow not found")
	}
	if shortcut && (!w.Enabled || w.Trigger != "shortcut") {
		s.mu.Unlock()
		return "", errors.New("shortcut workflow is not enabled")
	}
	if s.active[w.ID] {
		s.mu.Unlock()
		return "", errors.New("workflow is already running")
	}
	if err := validate(w); err != nil {
		s.mu.Unlock()
		return "", err
	}
	r := RunRecord{ID: id(), WorkflowID: w.ID, Name: w.Name, Status: "running", Started: time.Now()}
	s.active[w.ID] = true
	s.data.Runs = append(s.data.Runs, r)
	if err := s.persist(); err != nil {
		s.active[w.ID] = false
		s.data.Runs = s.data.Runs[:len(s.data.Runs)-1]
		s.mu.Unlock()
		return "", err
	}
	s.wg.Add(1)
	s.mu.Unlock()
	go s.execute(w, r)
	return r.ID, nil
}
func (s *Service) Retry(runID string) (string, error) {
	s.mu.Lock()
	var wid string
	for _, r := range s.data.Runs {
		if r.ID == runID && r.Status == "failed" {
			wid = r.WorkflowID
			break
		}
	}
	s.mu.Unlock()
	if wid == "" {
		return "", errors.New("failed run not found")
	}
	return s.Run(wid)
}
func (s *Service) execute(w Workflow, r RunRecord) {
	defer s.wg.Done()
	ctx, cancel := context.WithTimeout(s.ctx, 2*time.Minute)
	defer cancel()
	var output string
	var err error
	var late <-chan stepResult
	for _, a := range w.Steps {
		if err = ctx.Err(); err != nil {
			break
		}
		results := make(chan stepResult, 1)
		previous := output
		go func(a Step, output string) {
			var err error
			if err = ctx.Err(); err != nil {
				results <- stepResult{output: output, err: err}
				return
			}
			switch a.Type {
			case "brief":
				if s.d.Brief == nil {
					err = errors.New("brief unavailable")
				} else {
					output, err = s.d.Brief(a.Value)
				}
			case "ai":
				if s.d.AI == nil {
					err = errors.New("AI unavailable")
				} else {
					var result ai.Result
					result, err = s.d.AI.Complete(ctx, ai.Request{ToolID: "automation", Messages: []ai.Message{{Role: "user", Content: []ai.Part{{Type: "text", Text: a.Value + "\n\n" + output}}}}})
					output = result.Text
				}
			case "notify":
				if s.d.Notify == nil {
					err = errors.New("notifications unavailable")
				} else {
					s.d.Notify(a.Title, strings.TrimSpace(a.Value+"\n"+output))
				}
			case "note", "inbox":
				if s.d.Capture == nil {
					err = errors.New("capture unavailable")
				} else {
					err = s.d.Capture(a.Type, a.Title, strings.TrimSpace(a.Value+"\n"+output))
				}
			case "saveFile":
				var f *os.File
				f, err = os.OpenFile(a.Input, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
				if err == nil {
					_, err = f.WriteString(strings.TrimSpace(a.Value + "\n" + output))
					closeErr := f.Close()
					if err == nil {
						err = closeErr
					}
					if err == nil {
						output = a.Input
					}
				}
			case "file":
				if s.d.Registry == nil {
					err = errors.New("file tools unavailable")
					break
				}
				input := a.Input
				if input == "$previous" {
					input = output
				}
				if input == "$watch" {
					input = w.WatchPath
				}
				if input == "" || strings.Contains(input, "\n") {
					err = errors.New("file action requires one input path")
					break
				}
				info, statErr := os.Stat(input)
				if statErr != nil {
					err = statErr
					break
				}
				inputs := []string{input}
				if info.IsDir() {
					if !strings.HasPrefix(a.Tool, "image.") {
						err = errors.New("folder batches require an image tool")
						break
					}
					entries, readErr := os.ReadDir(input)
					if readErr != nil {
						err = readErr
						break
					}
					inputs = nil
					for _, entry := range entries {
						if !entry.Type().IsRegular() {
							continue
						}
						ext := strings.ToLower(filepath.Ext(entry.Name()))
						if slices.Contains([]string{".png", ".jpg", ".jpeg", ".webp", ".gif", ".bmp", ".tif", ".tiff"}, ext) {
							inputs = append(inputs, filepath.Join(input, entry.Name()))
						}
					}
					if len(inputs) == 0 {
						err = errors.New("no images in folder")
						break
					}
				}
				outputDir := filepath.Join(s.d.DataDir, "automation-output", r.ID)
				if err = os.MkdirAll(outputDir, 0700); err != nil {
					break
				}
				var outputs []string
				for _, path := range inputs {
					if err = ctx.Err(); err != nil {
						break
					}
					var result jobs.Result
					result, err = s.d.Registry.AutomationRun(ctx, a.Tool, &jobs.Task{Input: path, Inputs: []string{path}, Options: a.Options, Out: outpath.Policy{Folder: outputDir}, Progress: func(float64) {}})
					outputs = append(outputs, result.Outputs...)
					if err != nil {
						err = fmt.Errorf("%s: %w", filepath.Base(path), err)
						break
					}
				}
				output = strings.Join(outputs, "\n")
			}
			results <- stepResult{output: output, err: err}
		}(a, previous)
		select {
		case result := <-results:
			output, err = result.output, result.err
		case <-ctx.Done():
			err = fmt.Errorf("action cancelled or timed out; its outcome may be unknown: %w", ctx.Err())
			late = results
		}
		if err != nil {
			break
		}
	}
	s.mu.Lock()
	for i := range s.data.Runs {
		p := &s.data.Runs[i]
		if p.ID == r.ID {
			p.Ended = time.Now()
			p.DurationMS = p.Ended.Sub(p.Started).Milliseconds()
			p.Output = output
			p.Status = "done"
			if err != nil {
				p.Status = "failed"
				p.Error = err.Error()
			}
			r = *p
			break
		}
	}
	if late == nil {
		delete(s.active, w.ID)
	}
	saveErr := s.persist()
	s.mu.Unlock()
	if late != nil {
		go func() { <-late; s.mu.Lock(); delete(s.active, w.ID); s.mu.Unlock() }()
	}
	if saveErr != nil {
		r.Status = "failed"
		r.Error = "persist history: " + saveErr.Error()
	}
	if s.d.Emit != nil {
		s.d.Emit("automation:update", r)
	}
}

type stepResult struct {
	output string
	err    error
}

func (s *Service) Start() {
	s.mu.Lock()
	if s.cancel != nil || s.closed {
		s.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	s.wg.Add(1)
	s.mu.Unlock()
	go func() {
		defer s.wg.Done()
		ticker := time.NewTicker(time.Second * 15)
		defer ticker.Stop()
		s.tick()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.tick()
			}
		}
	}()
}
func (s *Service) Close() {
	s.cancelRuns()
	done := make(chan struct{})
	go func() {
		s.mu.Lock()
		c := s.cancel
		s.cancel = nil
		s.closed = true
		s.mu.Unlock()
		if c != nil {
			c()
		}
		s.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
	}
}
func (s *Service) tick() {
	now := time.Now()
	type pending struct {
		w Workflow
		r RunRecord
	}
	var queued []pending
	s.mu.Lock()
	if s.closed || s.ctx.Err() != nil {
		s.mu.Unlock()
		return
	}
	oldWorkflows := slices.Clone(s.data.Workflows)
	oldRunCount := len(s.data.Runs)
	changed := false
	for i := range s.data.Workflows {
		w := &s.data.Workflows[i]
		if !w.Enabled || s.active[w.ID] {
			continue
		}
		due := false
		switch w.Trigger {
		case "interval", "daily", "weekly":
			if !w.NextRun.IsZero() && !w.NextRun.After(now) {
				due = true
			}
		case "file":
			cur := stamp(w.WatchPath)
			if cur != w.WatchStamp {
				due = cur != "" && w.WatchStamp != ""
				w.WatchStamp = cur
				changed = true
			}
		}
		if !due || s.active[w.ID] {
			continue
		}
		if err := validate(*w); err != nil {
			continue
		}
		if w.Trigger == "interval" || w.Trigger == "daily" || w.Trigger == "weekly" {
			w.NextRun = next(*w, now)
		}
		r := RunRecord{ID: id(), WorkflowID: w.ID, Name: w.Name, Status: "running", Started: now}
		s.active[w.ID] = true
		s.data.Runs = append(s.data.Runs, r)
		queued = append(queued, pending{w: *w, r: r})
		changed = true
	}
	if changed {
		if err := s.persist(); err != nil {
			s.data.Workflows = oldWorkflows
			s.data.Runs = s.data.Runs[:oldRunCount]
			for _, p := range queued {
				delete(s.active, p.w.ID)
			}
			s.mu.Unlock()
			if s.d.Emit != nil {
				s.d.Emit("automation:error", err.Error())
			}
			return
		}
	}
	for range queued {
		s.wg.Add(1)
	}
	s.mu.Unlock()
	for _, p := range queued {
		go s.execute(p.w, p.r)
	}
}
