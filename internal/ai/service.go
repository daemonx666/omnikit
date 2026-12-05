package ai

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"strings"
	"sync"
	"time"

	"github.com/daemonx666/omnikit/internal/settings"
)

// EventStream carries streamed output to the front end. Payload: StreamEvent.
const EventStream = "ai:stream"

// StreamEvent is one update of a request started with AIStart.
type StreamEvent struct {
	ID    string `json:"id"`
	Delta string `json:"delta,omitempty"`
	// Done is set on the last event, with Result or Error.
	Done   bool    `json:"done,omitempty"`
	Result *Result `json:"result,omitempty"`
	Error  string  `json:"error,omitempty"`
}

// ProviderStatus is a provider as the settings page shows it.
type ProviderStatus struct {
	ID     string `json:"id"`
	HasKey bool   `json:"hasKey"`
	// NeedsKey is false for local servers such as Ollama.
	NeedsKey bool `json:"needsKey"`
}

// TestResult is the outcome of "Test connection".
type TestResult struct {
	OK        bool   `json:"ok"`
	Reply     string `json:"reply"`
	Error     string `json:"error"`
	LatencyMS int64  `json:"latencyMs"`
}

// Service exposes the gateway to the front end.
type Service struct {
	G    *Gateway
	Emit func(name string, data any)

	mu      sync.Mutex
	running map[string]context.CancelFunc
}

// NewService returns the bound service.
func NewService(g *Gateway, emit func(string, any)) *Service {
	return &Service{G: g, Emit: emit, running: map[string]context.CancelFunc{}}
}

// AIStatus reports, for every configured provider, whether it has an API key.
func (s *Service) AIStatus() []ProviderStatus {
	out := []ProviderStatus{}
	for _, p := range s.G.Settings().AIProviders {
		k, _ := s.G.key(p)
		out = append(out, ProviderStatus{ID: p.ID, HasKey: k != "", NeedsKey: needsKey(p)})
	}
	return out
}

// AISetKey stores (or, with "", removes) a provider's API key in the secure store.
// The key is never sent back to the front end.
func (s *Service) AISetKey(providerID, key string) error {
	if !settings.IsSlug(providerID) {
		return errf(CodeBadInput, "bad provider id")
	}
	if s.G.Keys == nil {
		return errf(CodeBadInput, "no key store")
	}
	return s.G.Keys.Save(KeyName(providerID), strings.TrimSpace(key))
}

// AIListModels fetches the models a provider offers.
func (s *Service) AIListModels(providerID string) ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return s.G.ListModels(ctx, providerID)
}

// AITest sends a tiny request to a model and reports what happened.
func (s *Service) AITest(providerID, model string) TestResult {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	start := time.Now()
	res, err := s.G.Complete(ctx, Request{
		Model:     settings.ModelRef{Provider: providerID, Model: model},
		Messages:  []Message{{Role: "user", Content: []Part{{Type: "text", Text: "Reply with the single word: OK"}}}},
		MaxTokens: 16,
	})
	tr := TestResult{LatencyMS: time.Since(start).Milliseconds()}
	if err != nil {
		tr.Error = err.Error()
		return tr
	}
	tr.OK = true
	tr.Reply = strings.TrimSpace(res.Text)
	return tr
}

// AIStart starts a streamed request and returns its id. Output arrives as
// EventStream events with that id; the last one has Done set.
func (s *Service) AIStart(r Request) (string, error) {
	if err := validate(r); err != nil {
		return "", err
	}
	id := newID()
	ctx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	s.running[id] = cancel
	s.mu.Unlock()
	go func() {
		defer func() {
			cancel()
			s.mu.Lock()
			delete(s.running, id)
			s.mu.Unlock()
		}()
		res, err := s.G.Stream(ctx, r, func(d string) {
			s.Emit(EventStream, StreamEvent{ID: id, Delta: d})
		})
		ev := StreamEvent{ID: id, Done: true, Result: &res}
		if err != nil {
			ev.Error = err.Error()
		}
		s.Emit(EventStream, ev)
	}()
	return id, nil
}

// AICancel stops a request started with AIStart.
func (s *Service) AICancel(id string) {
	s.mu.Lock()
	cancel := s.running[id]
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// AIComplete runs a request and waits for the whole answer (no streaming).
func (s *Service) AIComplete(r Request) (Result, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	return s.G.Complete(ctx, r)
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
