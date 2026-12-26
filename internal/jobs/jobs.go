// Package jobs is the shared task queue for file tools.
//
// A tool registers a processor under its tool id. The front end starts a batch
// with a list of files and the tool's options; the queue runs the files with
// limited concurrency and reports progress through the "jobs:update" event.
//
// Two kinds of tools:
//   - Each:    every input file is processed on its own (compress 200 photos).
//   - Combine: all inputs together make one result (merge PDFs). Runs as one task.
package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"runtime"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	"github.com/daemonx666/omnikit/internal/logx"
	"github.com/daemonx666/omnikit/internal/outpath"
)

// Mode says how inputs are grouped into tasks.
type Mode int

const (
	Each Mode = iota
	Combine
)

// Task is one unit of work handed to a processor.
type Task struct {
	// Input is the file for Each tools. For Combine tools it is the first file.
	Input string
	// Inputs is every file for Combine tools, in the order the user arranged them.
	Inputs []string
	// Options is the tool's options object from the front end, as JSON.
	Options json.RawMessage
	// Out decides output paths: use Out.For / Out.Named, then outpath.Write or outpath.Create.
	Out outpath.Policy
	// Progress reports 0..1 for this task. Optional to call.
	Progress func(float64)
}

// Decode unmarshals the options into v.
func (t *Task) Decode(v any) error {
	if len(t.Options) == 0 || string(t.Options) == "null" {
		return nil
	}
	if err := json.Unmarshal(t.Options, v); err != nil {
		return fmt.Errorf("invalid options: %w", err)
	}
	return nil
}

// Result is what a processor produced.
type Result struct {
	// Outputs are the files written. The first is shown as the result.
	Outputs []string `json:"outputs"`
	// OutSize is the total size of the outputs in bytes (filled in by the queue if 0).
	OutSize int64 `json:"outSize"`
	// Note is a short extra message shown in the row, e.g. "1920×1080" or "12 pages".
	// Keep it language-neutral (numbers, units) or a key the front end translates.
	Note string `json:"note,omitempty"`
	// Data is optional structured output for the front end (e.g. a checksum list).
	Data any `json:"data,omitempty"`
}

// Processor does the work for one task. It must respect ctx cancellation and
// must not leave partial files behind (use outpath.Create + Commit/Abort).
type Processor func(ctx context.Context, t *Task) (Result, error)

// Tool is a registered file tool.
type Tool struct {
	ID   string
	Mode Mode
	Run  Processor
	// Heavy limits the tool to one task at a time (video, big PDFs).
	Heavy bool
}

// Registry holds the processors. Tool packages add theirs in Register functions.
type Registry struct {
	mu    sync.RWMutex
	tools map[string]Tool
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry { return &Registry{tools: map[string]Tool{}} }

// Add registers a tool. It panics on a duplicate id (a programming error).
func (r *Registry) Add(t Tool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, dup := r.tools[t.ID]; dup {
		panic("jobs: duplicate tool " + t.ID)
	}
	r.tools[t.ID] = t
}

func (r *Registry) get(id string) (Tool, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	t, ok := r.tools[id]
	return t, ok
}

// Status values for an Update.
const (
	Queued    = "queued"
	Running   = "running"
	Done      = "done"
	Failed    = "failed"
	Cancelled = "cancelled"
)

// Update is sent to the front end as the "jobs:update" event.
type Update struct {
	BatchID  string   `json:"batchId"`
	Index    int      `json:"index"`
	Status   string   `json:"status"`
	Progress float64  `json:"progress"`
	InSize   int64    `json:"inSize"`
	Result   *Result  `json:"result,omitempty"`
	Error    string   `json:"error,omitempty"`
	Inputs   []string `json:"-"`
}

// Emitter sends updates to the front end. In the app it wraps app.Event.Emit.
type Emitter func(u Update)

// Request starts a batch.
type Request struct {
	ToolID  string          `json:"toolId"`
	Files   []string        `json:"files"`
	Options json.RawMessage `json:"options"`
	// OutputFolder overrides the Settings policy for this run ("" = use Settings).
	OutputFolder string `json:"outputFolder"`
}

type batch struct {
	id      string
	tool    Tool
	req     Request
	policy  outpath.Policy
	ctx     context.Context
	cancel  context.CancelFunc
	cancels []context.CancelFunc
	mu      sync.Mutex
}

// Queue runs batches.
type Queue struct {
	reg     *Registry
	emit    Emitter
	policy  func() outpath.Policy
	slots   chan struct{}
	heavy   chan struct{}
	mu      sync.Mutex
	batches map[string]*batch
	seq     atomic.Uint64
}

// NewQueue creates a queue. policy returns the Settings output policy at the time a batch starts.
func NewQueue(reg *Registry, emit Emitter, policy func() outpath.Policy) *Queue {
	n := runtime.NumCPU() / 2
	if n < 1 {
		n = 1
	}
	return &Queue{
		reg: reg, emit: emit, policy: policy,
		slots:   make(chan struct{}, n),
		heavy:   make(chan struct{}, 1),
		batches: map[string]*batch{},
	}
}

// ErrUnknownTool is returned for a tool id with no processor.
var ErrUnknownTool = errors.New("unknown tool")

// Start queues a batch and returns its id. Updates follow as events.
func (q *Queue) Start(req Request) (string, error) {
	tool, ok := q.reg.get(req.ToolID)
	if !ok {
		return "", fmt.Errorf("%w: %s", ErrUnknownTool, req.ToolID)
	}
	if len(req.Files) == 0 {
		return "", errors.New("no files")
	}
	policy := q.policy()
	if req.OutputFolder != "" {
		policy = outpath.Policy{Folder: req.OutputFolder}
	}
	ctx, cancel := context.WithCancel(context.Background())
	b := &batch{
		id:     fmt.Sprintf("b%d-%d", time.Now().UnixMilli(), q.seq.Add(1)),
		tool:   tool,
		req:    req,
		policy: policy,
		ctx:    ctx,
		cancel: cancel,
	}
	q.mu.Lock()
	q.batches[b.id] = b
	q.mu.Unlock()

	if tool.Mode == Combine {
		q.emit(Update{BatchID: b.id, Index: 0, Status: Queued})
		go q.run(b, 0)
	} else {
		for i := range req.Files {
			q.emit(Update{BatchID: b.id, Index: i, Status: Queued})
		}
		for i := range req.Files {
			go q.run(b, i)
		}
	}
	return b.id, nil
}

// Cancel stops every unfinished task of a batch.
func (q *Queue) Cancel(batchID string) {
	q.mu.Lock()
	b := q.batches[batchID]
	q.mu.Unlock()
	if b != nil {
		b.cancel()
	}
}

// Retry runs one task of a batch again (after it failed or was cancelled).
func (q *Queue) Retry(batchID string, index int) error {
	q.mu.Lock()
	b := q.batches[batchID]
	q.mu.Unlock()
	if b == nil {
		return errors.New("batch not found")
	}
	if b.tool.Mode == Each && (index < 0 || index >= len(b.req.Files)) {
		return errors.New("index out of range")
	}
	b.mu.Lock()
	if b.ctx.Err() != nil {
		b.ctx, b.cancel = context.WithCancel(context.Background())
	}
	b.mu.Unlock()
	q.emit(Update{BatchID: b.id, Index: index, Status: Queued})
	go q.run(b, index)
	return nil
}

// Forget drops a finished batch from memory (the front end calls it on Clear).
func (q *Queue) Forget(batchID string) {
	q.mu.Lock()
	if b := q.batches[batchID]; b != nil {
		b.cancel()
		delete(q.batches, batchID)
	}
	q.mu.Unlock()
}

func (q *Queue) run(b *batch, index int) {
	b.mu.Lock()
	parent := b.ctx
	b.mu.Unlock()

	inputs := b.req.Files
	input := inputs[0]
	if b.tool.Mode == Each {
		input = inputs[index]
	}
	inSize := sizeOf(inputs, b.tool.Mode, index)

	slots := q.slots
	if b.tool.Heavy {
		slots = q.heavy
	}
	select {
	case slots <- struct{}{}:
	case <-parent.Done():
		q.emit(Update{BatchID: b.id, Index: index, Status: Cancelled, InSize: inSize})
		return
	}
	defer func() { <-slots }()

	ctx, cancel := context.WithCancel(parent)
	defer cancel()

	var last time.Time
	task := &Task{
		Input:   input,
		Inputs:  inputs,
		Options: b.req.Options,
		Out:     b.policy,
		Progress: func(p float64) {
			// Throttle to ~10 updates per second per task.
			if now := time.Now(); now.Sub(last) > 100*time.Millisecond || p >= 1 {
				last = now
				q.emit(Update{BatchID: b.id, Index: index, Status: Running, Progress: clamp(p), InSize: inSize})
			}
		},
	}
	q.emit(Update{BatchID: b.id, Index: index, Status: Running, InSize: inSize})

	// Log the tool and the file's type and size only, never its name (see logx).
	logAttrs := []any{"tool", b.tool.ID, logx.File(input)}
	if b.tool.Mode == Combine {
		logAttrs = append(logAttrs, "files", len(inputs), "bytes", inSize)
	}
	started := time.Now()
	res, err := safeRun(ctx, b.tool.Run, task)
	logAttrs = append(logAttrs, "ms", time.Since(started).Milliseconds())
	switch {
	case ctx.Err() != nil:
		slog.Info("job cancelled", logAttrs...)
		// Cancelled: the processor must have cleaned up; remove any outputs it reported anyway.
		for _, o := range res.Outputs {
			os.Remove(o)
		}
		q.emit(Update{BatchID: b.id, Index: index, Status: Cancelled, InSize: inSize})
	case err != nil:
		slog.Warn("job failed", append(logAttrs, "err", logx.Scrub(err.Error(), append(inputs, res.Outputs...)...))...)
		q.emit(Update{BatchID: b.id, Index: index, Status: Failed, InSize: inSize, Error: err.Error()})
	default:
		if res.OutSize == 0 {
			for _, o := range res.Outputs {
				if fi, err := os.Stat(o); err == nil && !fi.IsDir() {
					res.OutSize += fi.Size()
				}
			}
		}
		slog.Info("job done", append(logAttrs, "outputs", len(res.Outputs), "outBytes", res.OutSize)...)
		q.emit(Update{BatchID: b.id, Index: index, Status: Done, Progress: 1, InSize: inSize, Result: &res})
	}
}

// safeRun turns a panic in a processor into an error so one bad file cannot crash the app.
func safeRun(ctx context.Context, p Processor, t *Task) (res Result, err error) {
	defer func() {
		if r := recover(); r != nil {
			paths := append([]string{t.Input}, t.Inputs...)
			slog.Error("job panicked", "panic", logx.Scrub(fmt.Sprint(r), paths...), "stack", logx.Scrub(string(debug.Stack()), paths...))
			err = fmt.Errorf("internal error: %v", r)
		}
	}()
	return p(ctx, t)
}

func sizeOf(files []string, mode Mode, index int) int64 {
	if mode == Each {
		files = files[index : index+1]
	}
	var n int64
	for _, f := range files {
		if fi, err := os.Stat(f); err == nil {
			n += fi.Size()
		}
	}
	return n
}

func clamp(p float64) float64 {
	if p < 0 {
		return 0
	}
	if p > 1 {
		return 1
	}
	return p
}
