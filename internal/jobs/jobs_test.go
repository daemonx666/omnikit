package jobs

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/daemonx666/omnikit/internal/outpath"
)

type recorder struct {
	mu  sync.Mutex
	ups []Update
	ch  chan Update
}

func newRecorder() *recorder { return &recorder{ch: make(chan Update, 100)} }

func (r *recorder) emit(u Update) {
	r.mu.Lock()
	r.ups = append(r.ups, u)
	r.mu.Unlock()
	r.ch <- u
}

// waitFinal waits until n tasks reached a final status.
func (r *recorder) waitFinal(t *testing.T, n int) map[int]Update {
	t.Helper()
	got := map[int]Update{}
	timeout := time.After(5 * time.Second)
	for len(got) < n {
		select {
		case u := <-r.ch:
			if u.Status == Done || u.Status == Failed || u.Status == Cancelled {
				got[u.Index] = u
			}
		case <-timeout:
			t.Fatalf("timeout, got %v", got)
		}
	}
	return got
}

func files(t *testing.T, n int) []string {
	dir := t.TempDir()
	var out []string
	for i := range n {
		p := filepath.Join(dir, "f"+string(rune('a'+i))+".txt")
		os.WriteFile(p, []byte("hello"), 0o644)
		out = append(out, p)
	}
	return out
}

func TestEachRunsEveryFileAndReportsSizes(t *testing.T) {
	reg := NewRegistry()
	reg.Add(Tool{ID: "t.upper", Mode: Each, Run: func(ctx context.Context, tk *Task) (Result, error) {
		var o struct{ Suffix string }
		if err := tk.Decode(&o); err != nil {
			return Result{}, err
		}
		out := tk.Out.For(tk.Input, o.Suffix, "")
		tk.Progress(0.5)
		return Result{Outputs: []string{out}}, outpath.Write(out, []byte("HELLO!"))
	}})
	rec := newRecorder()
	q := NewQueue(reg, rec.emit, func() outpath.Policy { return outpath.Policy{} })
	in := files(t, 3)
	if _, err := q.Start(Request{ToolID: "t.upper", Files: in, Options: []byte(`{"Suffix":"-up"}`)}); err != nil {
		t.Fatal(err)
	}
	got := rec.waitFinal(t, 3)
	for i, u := range got {
		if u.Status != Done || u.InSize != 5 || u.Result.OutSize != 6 {
			t.Fatalf("task %d: %+v", i, u)
		}
		if filepath.Base(u.Result.Outputs[0]) != "f"+string(rune('a'+i))+"-up.txt" {
			t.Fatalf("output name %s", u.Result.Outputs[0])
		}
	}
}

func TestFailureAndPanicAreReported(t *testing.T) {
	reg := NewRegistry()
	reg.Add(Tool{ID: "t.bad", Run: func(ctx context.Context, tk *Task) (Result, error) {
		if filepath.Base(tk.Input) == "fa.txt" {
			return Result{}, errors.New("broken file")
		}
		panic("boom")
	}})
	rec := newRecorder()
	q := NewQueue(reg, rec.emit, func() outpath.Policy { return outpath.Policy{} })
	q.Start(Request{ToolID: "t.bad", Files: files(t, 2)})
	got := rec.waitFinal(t, 2)
	if got[0].Status != Failed || got[0].Error != "broken file" {
		t.Fatalf("%+v", got[0])
	}
	if got[1].Status != Failed || got[1].Error == "" {
		t.Fatalf("%+v", got[1])
	}
}

func TestCombineRunsOnceWithAllInputs(t *testing.T) {
	reg := NewRegistry()
	var seen []string
	reg.Add(Tool{ID: "t.merge", Mode: Combine, Run: func(ctx context.Context, tk *Task) (Result, error) {
		seen = tk.Inputs
		return Result{Note: "ok"}, nil
	}})
	rec := newRecorder()
	q := NewQueue(reg, rec.emit, func() outpath.Policy { return outpath.Policy{} })
	in := files(t, 3)
	q.Start(Request{ToolID: "t.merge", Files: in})
	got := rec.waitFinal(t, 1)
	if got[0].Status != Done || len(seen) != 3 || got[0].InSize != 15 {
		t.Fatalf("%+v %v", got[0], seen)
	}
}

func TestCancelStopsRunningTask(t *testing.T) {
	reg := NewRegistry()
	started := make(chan struct{}, 1)
	reg.Add(Tool{ID: "t.slow", Heavy: true, Run: func(ctx context.Context, tk *Task) (Result, error) {
		started <- struct{}{}
		<-ctx.Done()
		return Result{}, ctx.Err()
	}})
	rec := newRecorder()
	q := NewQueue(reg, rec.emit, func() outpath.Policy { return outpath.Policy{} })
	id, _ := q.Start(Request{ToolID: "t.slow", Files: files(t, 2)})
	<-started
	q.Cancel(id)
	got := rec.waitFinal(t, 2)
	for i, u := range got {
		if u.Status != Cancelled {
			t.Fatalf("task %d: %+v", i, u)
		}
	}
	// Retry after cancel runs again.
	if err := q.Retry(id, 1); err != nil {
		t.Fatal(err)
	}
	<-started
	q.Cancel(id)
	rec.waitFinal(t, 1)
}

func TestUnknownToolAndEmpty(t *testing.T) {
	q := NewQueue(NewRegistry(), func(Update) {}, func() outpath.Policy { return outpath.Policy{} })
	if _, err := q.Start(Request{ToolID: "nope", Files: []string{"x"}}); !errors.Is(err, ErrUnknownTool) {
		t.Fatal(err)
	}
}
