package localai

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Chat runs a user-selected local client with fixed, restrictive arguments.
// The client retains its own authentication and approval mechanisms.
func (s *Service) Chat(id, client, prompt string) (string, error) {
	if len(id) < 8 || len(id) > 80 || len(prompt) == 0 || len(prompt) > 1<<20 {
		return "", errors.New("invalid request")
	}
	cli, ok := locate(client)
	if !ok || (client != "codex" && client != "claude") {
		return "", errors.New("client unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	s.mu.Lock()
	if s.closing {
		s.mu.Unlock()
		cancel()
		return "", context.Canceled
	}
	if s.canceled != nil {
		for key, at := range s.canceled {
			if time.Since(at) > time.Minute {
				delete(s.canceled, key)
			}
		}
		if _, ok := s.canceled[id]; ok {
			delete(s.canceled, id)
			s.mu.Unlock()
			cancel()
			return "", context.Canceled
		}
	}
	if s.runs == nil {
		s.runs = make(map[string]context.CancelFunc)
	}
	if _, exists := s.runs[id]; exists {
		s.mu.Unlock()
		cancel()
		return "", errors.New("duplicate request")
	}
	s.runs[id] = cancel
	s.workers.Add(1)
	defer s.workers.Done()
	s.mu.Unlock()
	defer func() { cancel(); s.mu.Lock(); delete(s.runs, id); s.mu.Unlock() }()
	var args []string
	switch client {
	case "codex":
		args = []string{"exec", "--skip-git-repo-check", "--sandbox", "read-only", "-c", "features.shell_tool=false", "-c", "features.plugins=false", "-c", "mcp_servers={}", "-c", "web_search=\"disabled\"", "-"}
	case "claude":
		args = []string{"--safe-mode", "--print", "--tools", "", "--disallowedTools", "mcp__*", "--strict-mcp-config", "--setting-sources", "", "--disable-slash-commands"}
	}
	cmd := cli.command(ctx, args...)
	cmd.Stdin = strings.NewReader(prompt)
	var output limitedBuffer
	cmd.Stdout = &output
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", fmt.Errorf("local client failed: %w", err)
	}
	if output.truncated {
		return "", errors.New("local client response exceeded limit")
	}
	return strings.TrimSpace(output.String()), nil
}

// CancelChat cancels a running local client request.
func (s *Service) CancelChat(id string) {
	s.mu.Lock()
	cancel := s.runs[id]
	if cancel == nil && len(id) >= 8 && len(id) <= 80 {
		if s.canceled == nil {
			s.canceled = make(map[string]time.Time)
		}
		if len(s.canceled) < 1000 {
			s.canceled[id] = time.Now()
		}
	}
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

type limitedBuffer struct {
	bytes.Buffer
	truncated bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	n := len(p)
	remaining := (2 << 20) - b.Len()
	if remaining < n {
		b.truncated = true
		if remaining < 0 {
			remaining = 0
		}
		p = p[:remaining]
	}
	_, _ = b.Buffer.Write(p)
	return n, nil
}
