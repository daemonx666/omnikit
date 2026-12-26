package localai

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func (s *Service) LocalTool(name, input string) (string, error) {
	if len(input) > 1<<20 {
		return "", errors.New("input too large")
	}
	switch name {
	case "sha256":
		sum := sha256.Sum256([]byte(input))
		return hex.EncodeToString(sum[:]), nil
	case "trim":
		return strings.TrimSpace(input), nil
	default:
		return "", errors.New("unknown tool")
	}
}

type mcpResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Error   json.RawMessage `json:"error"`
	Result  json.RawMessage `json:"result"`
}

// MCPList and MCPCall only connect to the explicitly provided endpoint. Every
// operation starts a fresh session; redirects and implicit credentials are disabled.
func (s *Service) MCPList(endpoint string) (string, error) {
	return mcpRequest(endpoint, "tools/list", nil)
}
func (s *Service) MCPCall(endpoint, name, arguments string) (string, error) {
	if len(name) == 0 || len(name) > 200 || len(arguments) > 1<<20 {
		return "", errors.New("invalid request")
	}
	var args map[string]any
	if json.Unmarshal([]byte(arguments), &args) != nil || args == nil {
		return "", errors.New("arguments must be a JSON object")
	}
	return mcpRequest(endpoint, "tools/call", map[string]any{"name": name, "arguments": args})
}
func mcpRequest(endpoint, method string, params any) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil || u.Fragment != "" || u.Opaque != "" {
		return "", errors.New("invalid endpoint")
	}
	if u.Scheme == "http" && !strings.EqualFold(u.Hostname(), "localhost") && u.Hostname() != "127.0.0.1" && u.Hostname() != "::1" {
		return "", errors.New("HTTP is only allowed for loopback MCP servers")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	if u.Scheme == "http" {
		transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(address)
			if err != nil || !strings.EqualFold(host, u.Hostname()) {
				return nil, errors.New("invalid MCP destination")
			}
			if strings.EqualFold(host, "localhost") {
				host = "127.0.0.1"
			}
			return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, network, net.JoinHostPort(host, port))
		}
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	post := func(body any, session, version string, expectedID string) (mcpResponse, string, error) {
		payload, err := json.Marshal(body)
		if err != nil {
			return mcpResponse{}, "", err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader(payload))
		if err != nil {
			return mcpResponse{}, "", err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		if version != "" {
			req.Header.Set("MCP-Protocol-Version", version)
		}
		if session != "" {
			req.Header.Set("Mcp-Session-Id", session)
		}
		resp, err := client.Do(req)
		if err != nil {
			return mcpResponse{}, "", err
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return mcpResponse{}, "", fmt.Errorf("MCP HTTP status %d", resp.StatusCode)
		}
		if expectedID == "" {
			_, err = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
			return mcpResponse{}, resp.Header.Get("Mcp-Session-Id"), err
		}
		r, err := readMCPResponse(resp.Body, resp.Header.Get("Content-Type"), expectedID)
		return r, resp.Header.Get("Mcp-Session-Id"), err
	}
	init := map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{"protocolVersion": "2025-03-26", "capabilities": map[string]any{}, "clientInfo": map[string]string{"name": "omnikit", "version": "1"}}}
	reply, session, err := post(init, "", "", "1")
	if err != nil {
		return "", err
	}
	var initialized struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	if json.Unmarshal(reply.Result, &initialized) != nil || (initialized.ProtocolVersion != "2025-03-26" && initialized.ProtocolVersion != "2024-11-05") {
		return "", errors.New("unsupported MCP protocol version")
	}
	if _, _, err = post(map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"}, session, initialized.ProtocolVersion, ""); err != nil {
		return "", err
	}
	request := map[string]any{"jsonrpc": "2.0", "id": 2, "method": method}
	if params != nil {
		request["params"] = params
	}
	reply, _, err = post(request, session, initialized.ProtocolVersion, "2")
	if err != nil {
		return "", err
	}
	return string(reply.Result), nil
}
func readMCPResponse(body io.Reader, contentType, id string) (mcpResponse, error) {
	reader := io.LimitReader(body, (2<<20)+1)
	validate := func(data []byte) (mcpResponse, error) {
		var r mcpResponse
		if json.Unmarshal(data, &r) != nil || r.JSONRPC != "2.0" || string(r.ID) != id {
			return r, errors.New("invalid MCP response")
		}
		if len(r.Error) > 0 && string(r.Error) != "null" {
			return r, fmt.Errorf("MCP error: %s", r.Error)
		}
		if len(r.Result) == 0 || string(r.Result) == "null" {
			return r, errors.New("missing MCP result")
		}
		return r, nil
	}
	if !strings.HasPrefix(strings.ToLower(contentType), "text/event-stream") {
		data, err := io.ReadAll(reader)
		if err != nil {
			return mcpResponse{}, err
		}
		if len(data) > 2<<20 {
			return mcpResponse{}, errors.New("response too large")
		}
		return validate(data)
	}
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 4096), 2<<20)
	var lines []string
	total := 0
	for scanner.Scan() {
		line := scanner.Text()
		total += len(line) + 1
		if total > 2<<20 {
			return mcpResponse{}, errors.New("response too large")
		}
		if line == "" {
			if len(lines) > 0 {
				raw := []byte(strings.Join(lines, "\n"))
				var r mcpResponse
				if json.Unmarshal(raw, &r) == nil && string(r.ID) == id {
					return validate(raw)
				}
				lines = nil
			}
			continue
		}
		if strings.HasPrefix(line, "data:") {
			lines = append(lines, strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
		}
	}
	if err := scanner.Err(); err != nil {
		return mcpResponse{}, err
	}
	return mcpResponse{}, errors.New("MCP stream ended without a response")
}
