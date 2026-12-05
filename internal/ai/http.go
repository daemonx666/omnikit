package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
)

// post sends a JSON body and returns the response if it is 2xx.
func post(ctx context.Context, c *http.Client, url string, headers map[string]string, body any) (*http.Response, error) {
	data, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(data))
	if err != nil {
		return nil, errf(CodeBadInput, "%v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	return do(c, req)
}

func get(ctx context.Context, c *http.Client, url string, headers map[string]string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, errf(CodeBadInput, "%v", err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	return do(c, req)
}

func do(c *http.Client, req *http.Request) (*http.Response, error) {
	resp, err := c.Do(req)
	if err != nil {
		if req.Context().Err() != nil {
			return nil, &Error{Code: CodeCancelled}
		}
		var ne net.Error
		var oe *net.OpError
		if errors.As(err, &ne) || errors.As(err, &oe) {
			return nil, errf(CodeNetwork, "%v", err)
		}
		return nil, errf(CodeNetwork, "%v", err)
	}
	if resp.StatusCode/100 == 2 {
		return resp, nil
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<10))
	msg := providerMessage(raw)
	code := CodeHTTP
	switch resp.StatusCode {
	case 401, 403:
		code = CodeAuth
	case 429:
		code = CodeRateLimit
	}
	return nil, &Error{Code: code, Status: resp.StatusCode, Msg: fmt.Sprintf("HTTP %d: %s", resp.StatusCode, msg)}
}

// providerMessage pulls the human-readable message out of an error body.
func providerMessage(raw []byte) string {
	var v struct {
		Error any `json:"error"`
		// Some servers put it at the top level.
		Message string `json:"message"`
	}
	if json.Unmarshal(raw, &v) == nil {
		switch e := v.Error.(type) {
		case string:
			if e != "" {
				return e
			}
		case map[string]any:
			if m, ok := e["message"].(string); ok && m != "" {
				return m
			}
		}
		if v.Message != "" {
			return v.Message
		}
	}
	s := strings.TrimSpace(string(raw))
	if len(s) > 300 {
		s = s[:300] + "…"
	}
	if s == "" {
		return "no details"
	}
	return s
}

// readSSE calls fn with the data of each server-sent event until the stream
// ends, fn returns stop=true, or "[DONE]" arrives.
func readSSE(r io.Reader, fn func(event string, data []byte) (stop bool, err error)) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64<<10), 8<<20)
	var event string
	var data bytes.Buffer
	flush := func() (bool, error) {
		defer func() { event = ""; data.Reset() }()
		if data.Len() == 0 {
			return false, nil
		}
		d := bytes.TrimSpace(data.Bytes())
		if string(d) == "[DONE]" {
			return true, nil
		}
		return fn(event, d)
	}
	for sc.Scan() {
		line := sc.Text()
		switch {
		case line == "":
			if stop, err := flush(); stop || err != nil {
				return err
			}
		case strings.HasPrefix(line, ":"):
		case strings.HasPrefix(line, "event:"):
			event = strings.TrimSpace(line[6:])
		case strings.HasPrefix(line, "data:"):
			if data.Len() > 0 {
				data.WriteByte('\n')
			}
			data.WriteString(strings.TrimPrefix(line[5:], " "))
		}
	}
	if err := sc.Err(); err != nil {
		return errf(CodeNetwork, "stream interrupted: %v", err)
	}
	_, err := flush()
	return err
}
