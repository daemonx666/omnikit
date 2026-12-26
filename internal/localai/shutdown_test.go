package localai

import (
	"context"
	"errors"
	"testing"
)

func TestQuitCancelsLocalClients(t *testing.T) {
	// Use controlled contexts instead of launching a real provider.
	status, stopStatus := context.WithCancel(t.Context())
	defer stopStatus()
	chat, stopChat := context.WithCancel(t.Context())
	defer stopChat()
	svc := New()
	svc.current = Snapshot{Clients: []Client{{ID: "codex", State: "signedIn"}}}
	svc.inflight = &readFlight{cancel: stopStatus, done: make(chan struct{})}
	svc.runs = map[string]context.CancelFunc{"synthetic": stopChat}
	svc.workers.Go(func() { <-status.Done() })
	svc.workers.Go(func() { <-chat.Done() })
	if err := svc.ServiceShutdown(); err != nil {
		t.Fatal(err)
	}
	if len(svc.current.Clients) > 0 || !errors.Is(status.Err(), context.Canceled) || !errors.Is(chat.Err(), context.Canceled) {
		t.Fatal("client or cached account survived shutdown")
	}
	if _, err := svc.Refresh(true); !errors.Is(err, context.Canceled) {
		t.Fatal("refresh allowed during shutdown")
	}
	if err := svc.ServiceShutdown(); err != nil {
		t.Fatal("repeated shutdown", err)
	}
}
