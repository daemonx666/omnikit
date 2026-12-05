package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/daemonx666/omnikit/internal/settings"
)

type memKeys map[string]string

func (m memKeys) Load(n string) (string, error) { return m[n], nil }
func (m memKeys) Save(n, v string) error        { m[n] = v; return nil }

type capture struct {
	mu      sync.Mutex
	path    string
	headers http.Header
	body    map[string]any
}

func (c *capture) set(r *http.Request) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.path = r.URL.Path + "?" + r.URL.RawQuery
	c.headers = r.Header.Clone()
	raw, _ := io.ReadAll(r.Body)
	c.body = nil
	_ = json.Unmarshal(raw, &c.body)
}

func sse(w http.ResponseWriter, events ...string) {
	w.Header().Set("Content-Type", "text/event-stream")
	for _, e := range events {
		fmt.Fprint(w, e, "\n\n")
		w.(http.Flusher).Flush()
	}
}

func gw(srvURL, protocol string, keys memKeys) *Gateway {
	s := settings.Defaults()
	s.AIProviders = []settings.AIProvider{{ID: "p", Name: "P", Protocol: protocol, BaseURL: srvURL, Models: []string{"m1"}, Enabled: true}}
	s.AIDefault = settings.ModelRef{Provider: "p", Model: "m1"}
	return &Gateway{Settings: func() settings.Settings { return s }, Keys: keys}
}

func hello() Request {
	return Request{System: "sys", Messages: []Message{{Role: "user", Content: []Part{
		{Type: "text", Text: "hi"},
		{Type: "image", Image: "data:image/png;base64,AAAA"},
	}}}, JSON: true}
}

func TestOpenAIStream(t *testing.T) {
	var c capture
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.set(r)
		sse(w,
			`data: {"choices":[{"delta":{"content":"Hel"}}]}`,
			": keep-alive",
			`data: {"choices":[{"delta":{"content":"lo"},"finish_reason":"stop"}]}`,
			`data: {"choices":[],"usage":{"prompt_tokens":5,"completion_tokens":2}}`,
			`data: [DONE]`)
	}))
	defer srv.Close()
	g := gw(srv.URL+"/v1", settings.AIOpenAI, memKeys{"ai-key-p": "sk-1"})
	var deltas []string
	res, err := g.Stream(context.Background(), hello(), func(s string) { deltas = append(deltas, s) })
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "Hello" || strings.Join(deltas, "|") != "Hel|lo" || res.Usage.OutputTokens != 2 || res.Stop != "stop" {
		t.Fatalf("%+v %v", res, deltas)
	}
	if c.path != "/v1/chat/completions?" || c.headers.Get("Authorization") != "Bearer sk-1" {
		t.Fatalf("%s %v", c.path, c.headers)
	}
	msgs := c.body["messages"].([]any)
	if msgs[0].(map[string]any)["role"] != "system" || c.body["response_format"] == nil {
		t.Fatalf("body %v", c.body)
	}
	parts := msgs[1].(map[string]any)["content"].([]any)
	if parts[1].(map[string]any)["type"] != "image_url" {
		t.Fatalf("image part %v", parts)
	}
}

func TestAnthropicStream(t *testing.T) {
	var c capture
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.set(r)
		sse(w,
			"event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"usage\":{\"input_tokens\":7}}}",
			"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"Hi\"}}",
			"event: ping\ndata: {\"type\":\"ping\"}",
			"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\" there\"}}",
			"event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"output_tokens\":3}}",
			"event: message_stop\ndata: {\"type\":\"message_stop\"}")
	}))
	defer srv.Close()
	// A base URL ending in /v1 must not produce /v1/v1.
	g := gw(srv.URL+"/v1", settings.AIAnthropic, memKeys{"ai-key-p": "k"})
	res, err := g.Complete(context.Background(), hello())
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "Hi there" || res.Usage != (Usage{7, 3}) || res.Stop != "end_turn" {
		t.Fatalf("%+v", res)
	}
	if c.path != "/v1/messages?" || c.headers.Get("x-api-key") != "k" || c.headers.Get("anthropic-version") == "" {
		t.Fatalf("%s %v", c.path, c.headers)
	}
	if !strings.Contains(c.body["system"].(string), "JSON") || c.body["max_tokens"].(float64) <= 0 {
		t.Fatalf("body %v", c.body)
	}
	img := c.body["messages"].([]any)[0].(map[string]any)["content"].([]any)[1].(map[string]any)
	if img["source"].(map[string]any)["media_type"] != "image/png" {
		t.Fatalf("image %v", img)
	}
}

func TestGeminiStream(t *testing.T) {
	var c capture
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.set(r)
		sse(w,
			`data: {"candidates":[{"content":{"parts":[{"text":"thinking","thought":true},{"text":"A"}]}}]}`,
			`data: {"candidates":[{"content":{"parts":[{"text":"B"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":4,"candidatesTokenCount":2}}`)
	}))
	defer srv.Close()
	g := gw(srv.URL, settings.AIGemini, memKeys{"ai-key-p": "g"})
	req := hello()
	req.Messages = append(req.Messages, Message{Role: "assistant", Content: []Part{{Type: "text", Text: "ok"}}})
	res, err := g.Complete(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "AB" || res.Usage != (Usage{4, 2}) || res.Stop != "stop" {
		t.Fatalf("%+v", res)
	}
	if c.path != "/v1beta/models/m1:streamGenerateContent?alt=sse" || c.headers.Get("x-goog-api-key") != "g" {
		t.Fatalf("%s", c.path)
	}
	if c.body["contents"].([]any)[1].(map[string]any)["role"] != "model" || c.body["systemInstruction"] == nil {
		t.Fatalf("body %v", c.body)
	}
}

func TestErrorsAndResolution(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Header.Get("Authorization") {
		case "Bearer limited":
			w.WriteHeader(429)
			fmt.Fprint(w, `{"error":{"message":"slow down"}}`)
		default:
			w.WriteHeader(401)
			fmt.Fprint(w, `{"error":{"message":"bad key"}}`)
		}
	}))
	defer srv.Close()
	ctx := context.Background()

	_, err := gw(srv.URL, settings.AIOpenAI, memKeys{"ai-key-p": "x"}).Complete(ctx, hello())
	if CodeOf(err) != CodeAuth || !strings.Contains(err.Error(), "bad key") {
		t.Fatalf("auth: %v", err)
	}
	_, err = gw(srv.URL, settings.AIOpenAI, memKeys{"ai-key-p": "limited"}).Complete(ctx, hello())
	if CodeOf(err) != CodeRateLimit {
		t.Fatalf("rate: %v", err)
	}
	// Remote OpenAI-compatible provider without a key.
	_, err = gw("https://example.invalid/v1", settings.AIOpenAI, memKeys{}).Complete(ctx, hello())
	if CodeOf(err) != CodeNoKey {
		t.Fatalf("no key: %v", err)
	}
	// Local servers need no key (the 401 here proves the request was sent).
	_, err = gw(strings.Replace(srv.URL, "127.0.0.1", "localhost", 1), settings.AIOpenAI, memKeys{}).Complete(ctx, hello())
	if CodeOf(err) != CodeAuth {
		t.Fatalf("local: %v", err)
	}
	// Nothing configured.
	empty := &Gateway{Settings: settings.Defaults}
	if _, err := empty.Complete(ctx, hello()); CodeOf(err) != CodeNoProvider {
		t.Fatalf("none: %v", err)
	}
	// Offline.
	_, err = gw("http://127.0.0.1:1", settings.AIOpenAI, memKeys{"ai-key-p": "x"}).Complete(ctx, hello())
	if CodeOf(err) != CodeNetwork {
		t.Fatalf("network: %v", err)
	}
	// Bad input.
	bad := hello()
	bad.Messages[0].Content[1].Image = "http://x/y.png"
	if _, err := empty.Complete(ctx, bad); CodeOf(err) != CodeBadInput {
		t.Fatalf("bad image: %v", err)
	}
	if _, err := empty.Complete(ctx, Request{}); CodeOf(err) != CodeBadInput {
		t.Fatalf("empty: %v", err)
	}
}

func TestToolModelOverride(t *testing.T) {
	s := settings.Defaults()
	s.AIProviders = []settings.AIProvider{
		{ID: "a", Protocol: settings.AIOpenAI, Models: []string{"x"}, Enabled: true},
		{ID: "b", Protocol: settings.AIGemini, Models: []string{"y"}, Enabled: false},
	}
	s.AIDefault = settings.ModelRef{Provider: "a", Model: "x"}
	s.AIToolModels = map[string]settings.ModelRef{"ai.chat": {Provider: "b", Model: "y"}}
	g := &Gateway{Settings: func() settings.Settings { return s }}
	if p, m, err := g.resolve(Request{ToolID: "ai.polish"}); err != nil || p.ID != "a" || m != "x" {
		t.Fatal(p, m, err)
	}
	if _, _, err := g.resolve(Request{ToolID: "ai.chat"}); CodeOf(err) != CodeNoProvider {
		t.Fatalf("disabled provider should fail: %v", err)
	}
	s.AIDefault = settings.ModelRef{}
	if p, m, err := g.resolve(Request{}); err != nil || p.ID != "a" || m != "x" {
		t.Fatal("fallback", p, m, err)
	}
}

func TestModelsAndEmbeddings(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v1/models":
			fmt.Fprint(w, `{"data":[{"id":"b"},{"id":"a"},{"id":"a"}]}`)
		case r.URL.Path == "/v1/embeddings":
			fmt.Fprint(w, `{"data":[{"index":1,"embedding":[2]},{"index":0,"embedding":[1]}]}`)
		case r.URL.Path == "/v1beta/models":
			fmt.Fprint(w, `{"models":[{"name":"models/g1","supportedGenerationMethods":["generateContent"]},{"name":"models/tts","supportedGenerationMethods":["other"]}]}`)
		case strings.HasSuffix(r.URL.Path, ":batchEmbedContents"):
			fmt.Fprint(w, `{"embeddings":[{"values":[0.5]}]}`)
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	ctx := context.Background()
	o := gw(srv.URL+"/v1", settings.AIOpenAI, memKeys{"ai-key-p": "k"})
	if ms, err := o.ListModels(ctx, "p"); err != nil || strings.Join(ms, ",") != "a,b" {
		t.Fatal(ms, err)
	}
	if v, err := o.Embed(ctx, settings.ModelRef{Provider: "p", Model: "e"}, []string{"x", "y"}); err != nil || v[0][0] != 1 || v[1][0] != 2 {
		t.Fatal(v, err)
	}
	gm := gw(srv.URL, settings.AIGemini, memKeys{"ai-key-p": "k"})
	if ms, err := gm.ListModels(ctx, "p"); err != nil || strings.Join(ms, ",") != "g1" {
		t.Fatal(ms, err)
	}
	if v, err := gm.Embed(ctx, settings.ModelRef{Provider: "p", Model: "e"}, []string{"x"}); err != nil || v[0][0] != 0.5 {
		t.Fatal(v, err)
	}
	an := gw(srv.URL, settings.AIAnthropic, memKeys{"ai-key-p": "k"})
	if _, err := an.Embed(ctx, settings.ModelRef{Provider: "p", Model: "e"}, []string{"x"}); CodeOf(err) != CodeUnsupport {
		t.Fatal(err)
	}
}

func TestServiceStreamAndCancel(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sse(w, `data: {"choices":[{"delta":{"content":"a"}}]}`)
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		sse(w, `data: {"choices":[{"delta":{"content":"b"}}]}`, `data: [DONE]`)
	}))
	defer srv.Close()
	var mu sync.Mutex
	var events []StreamEvent
	done := make(chan StreamEvent, 2)
	s := NewService(gw(srv.URL, settings.AIOpenAI, memKeys{"ai-key-p": "k"}), func(_ string, d any) {
		ev := d.(StreamEvent)
		mu.Lock()
		events = append(events, ev)
		mu.Unlock()
		if ev.Done {
			done <- ev
		}
	})
	id, err := s.AIStart(hello())
	if err != nil {
		t.Fatal(err)
	}
	close(release)
	ev := <-done
	if ev.ID != id || ev.Error != "" || ev.Result.Text != "ab" {
		t.Fatalf("%+v", ev)
	}
	release = make(chan struct{})
	id, _ = s.AIStart(hello())
	time.Sleep(100 * time.Millisecond)
	s.AICancel(id)
	select {
	case ev = <-done:
		if !strings.HasPrefix(ev.Error, CodeCancelled) {
			t.Fatalf("cancel: %+v", ev)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("cancel did not finish the stream")
	}
	if err := s.AISetKey("Bad ID", "x"); CodeOf(err) != CodeBadInput {
		t.Fatal(err)
	}
}
