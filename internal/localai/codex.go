package localai

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Only public account metadata is projected into the desktop model.
// Codex owns its login and makes the authenticated requests itself.
type accountInfo struct {
	Type     string `json:"type"`
	PlanType string `json:"planType"`
}

type quotaWindow struct {
	UsedPercent        *float64 `json:"usedPercent"`
	WindowDurationMins int      `json:"windowDurationMins"`
	ResetsAt           int64    `json:"resetsAt"`
}

type bucket struct {
	LimitID   string       `json:"limitId"`
	LimitName string       `json:"limitName"`
	PlanType  string       `json:"planType"`
	Primary   *quotaWindow `json:"primary"`
	Secondary *quotaWindow `json:"secondary"`
}

type limitsReply struct {
	RateLimits          *bucket           `json:"rateLimits"`
	RateLimitsByLimitID map[string]bucket `json:"rateLimitsByLimitId"`
}

type rpcSession struct {
	input    io.WriteCloser
	encoder  *json.Encoder
	scanner  *bufio.Scanner
	cmd      *exec.Cmd
	nextID   int
	stopRead func() bool
}

var (
	errProtocol = errors.New("invalid app-server response")
	errRemote   = errors.New("app-server request failed")
)

// Do not surface subprocess output, auth challenges or server-provided error
// details. They may contain local paths, account identifiers or other secrets.
func openSession(ctx context.Context, cli executable) (*rpcSession, error) {
	cmd := cli.command(ctx, "app-server")
	input, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		input.Close()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		input.Close()
		stdout.Close()
		return nil, err
	}
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 8<<10), 2<<20)
	s := &rpcSession{input: input, encoder: json.NewEncoder(input), scanner: scanner, cmd: cmd}
	s.stopRead = context.AfterFunc(ctx, func() { _ = stdout.Close() })
	var init struct {
		UserAgent string `json:"userAgent"`
	}
	if err := s.call("initialize", map[string]any{
		"clientInfo": map[string]string{"name": "omnikit", "title": "OmniKit", "version": "0.1.0"},
	}, &init); err != nil {
		s.close()
		return nil, err
	}
	if err := s.encoder.Encode(map[string]any{"method": "initialized", "params": struct{}{}}); err != nil {
		s.close()
		return nil, err
	}
	return s, nil
}

func (s *rpcSession) close() {
	s.stopRead()
	s.input.Close()
	// A plugin or old CLI may keep the stdio server alive after EOF.
	stop := time.AfterFunc(time.Second, func() { _ = s.cmd.Process.Kill() })
	defer stop.Stop()
	_ = s.cmd.Wait()
}

func (s *rpcSession) call(method string, params, dst any) error {
	s.nextID++
	request := map[string]any{"method": method, "id": s.nextID}
	if params != nil {
		request["params"] = params
	}
	if err := s.encoder.Encode(request); err != nil {
		return err
	}
	for s.scanner.Scan() {
		var msg struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Result json.RawMessage `json:"result"`
			Error  json.RawMessage `json:"error"`
		}
		if err := json.Unmarshal(s.scanner.Bytes(), &msg); err != nil {
			return errProtocol
		}
		if msg.Method != "" {
			if len(msg.ID) > 0 {
				// This monitor never accepts client-side actions or token refreshes.
				err := s.encoder.Encode(map[string]any{
					"id": msg.ID, "error": map[string]any{"code": -32601, "message": "Unsupported request"},
				})
				if err != nil {
					return err
				}
			}
			continue
		}
		if string(msg.ID) != strconv.Itoa(s.nextID) {
			continue
		}
		if len(msg.Error) > 0 && string(msg.Error) != "null" {
			return errRemote
		}
		if len(msg.Result) == 0 || string(msg.Result) == "null" || json.Unmarshal(msg.Result, dst) != nil {
			return errProtocol
		}
		return nil
	}
	if err := s.scanner.Err(); err != nil {
		return err
	}
	return io.ErrUnexpectedEOF
}

func readCodex(ctx context.Context, cli executable) Client {
	c := Client{ID: "codex", State: "unknown"}
	s, err := openSession(ctx, cli)
	if err != nil {
		c.Issue = failure(ctx, err)
		return c
	}
	defer s.close()
	var result struct {
		Account json.RawMessage `json:"account"`
	}
	if err := s.call("account/read", map[string]bool{"refreshToken": false}, &result); err != nil {
		c.Issue = failure(ctx, err)
		return c
	}
	if string(result.Account) == "null" {
		c.State = "signedOut"
		return c
	}
	var account accountInfo
	if json.Unmarshal(result.Account, &account) != nil || account.Type == "" {
		c.Issue = "incompatible"
		return c
	}
	c.Auth = identifier(account.Type)
	c.Plan = identifier(account.PlanType)
	switch strings.ToLower(c.Auth) {
	case "chatgpt", "chatgptauthtokens":
		c.State = "signedIn"
	case "apikey", "amazonbedrock", "personalaccesstoken", "agentidentity":
		c.State = "configured"
		return c
	default:
		c.State = "unsupported"
		return c
	}
	var reply limitsReply
	if err := s.call("account/rateLimits/read", nil, &reply); err != nil {
		c.Issue = failure(ctx, err)
		return c
	}
	applyLimits(&c, reply)
	if len(c.Windows) == 0 {
		c.Issue = "noLimits"
	}
	return c
}

func applyLimits(c *Client, reply limitsReply) {
	buckets := reply.RateLimitsByLimitID
	if len(buckets) == 0 && reply.RateLimits != nil {
		buckets = map[string]bucket{cmp.Or(reply.RateLimits.LimitID, "codex"): *reply.RateLimits}
	}
	keys := slices.Sorted(maps.Keys(buckets))
	// The main Codex quota should precede separate model-specific buckets.
	if i := slices.Index(keys, "codex"); i > 0 {
		copy(keys[1:i+1], keys[:i])
		keys[0] = "codex"
	}
	for _, id := range keys {
		b := buckets[id]
		name := cmp.Or(identifier(b.LimitName), identifier(b.LimitID), identifier(id), "codex")
		if id == "codex" || b.LimitID == "codex" || len(keys) == 1 {
			c.Plan = cmp.Or(c.Plan, identifier(b.PlanType))
		}
		for _, w := range []*quotaWindow{b.Primary, b.Secondary} {
			if w == nil || w.UsedPercent == nil || *w.UsedPercent < 0 {
				continue
			}
			c.Windows = append(c.Windows, Window{
				Bucket: name, Minutes: max(0, w.WindowDurationMins),
				Remaining: max(0, 100-*w.UsedPercent), ResetsAt: max(0, w.ResetsAt),
			})
		}
	}
}
