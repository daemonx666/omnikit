// Package ai is OmniKit's AI gateway: it talks to the providers the user
// added in Settings → AI (OpenAI-compatible, Anthropic, Gemini), with API keys
// from the secure store. Tools call Gateway.Stream / Complete from Go, or the
// front end calls Service.AIStart and listens to EventStream.
package ai

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"golang.org/x/net/proxy"

	"github.com/daemonx666/omnikit/internal/logx"
	"github.com/daemonx666/omnikit/internal/settings"
)

// Part is a piece of a message: text, or an image as a data: URL.
type Part struct {
	Type  string `json:"type"` // "text" or "image"
	Text  string `json:"text,omitempty"`
	Image string `json:"image,omitempty"` // data:image/png;base64,...
}

// Message is one turn of a conversation.
type Message struct {
	Role    string `json:"role"` // "user" or "assistant"
	Content []Part `json:"content"`
}

// Request is a chat completion request.
type Request struct {
	// ToolID picks the model configured for that tool when Model is empty.
	ToolID string `json:"toolId"`
	// Model overrides the tool / default model.
	Model       settings.ModelRef `json:"model"`
	System      string            `json:"system"`
	Messages    []Message         `json:"messages"`
	Temperature *float64          `json:"temperature,omitempty"`
	MaxTokens   int               `json:"maxTokens,omitempty"`
	// JSON asks the model for a JSON object (where the protocol supports it).
	JSON bool `json:"json,omitempty"`
}

// Usage is token usage reported by the provider (0 when unknown).
type Usage struct {
	InputTokens  int `json:"inputTokens"`
	OutputTokens int `json:"outputTokens"`
}

// Result is a finished completion.
type Result struct {
	Text  string            `json:"text"`
	Usage Usage             `json:"usage"`
	Model settings.ModelRef `json:"model"`
	// Stop is why the model stopped ("stop", "length", ...), as reported.
	Stop string `json:"stop"`
}

// Error codes. Errors from this package start with one of them followed by ": ",
// so the front end can show a translated message.
const (
	CodeNoProvider = "AI_NO_PROVIDER" // no provider / model configured
	CodeNoKey      = "AI_NO_KEY"      // the provider needs an API key
	CodeAuth       = "AI_AUTH"        // 401 / 403
	CodeRateLimit  = "AI_RATE_LIMIT"  // 429
	CodeNetwork    = "AI_NETWORK"     // could not reach the provider
	CodeHTTP       = "AI_HTTP"        // other HTTP errors
	CodeBadInput   = "AI_BAD_INPUT"   // request rejected before sending
	CodeCancelled  = "AI_CANCELLED"
	CodeUnsupport  = "AI_UNSUPPORTED" // e.g. embeddings on Anthropic
)

// Error is a gateway error with a code.
type Error struct {
	Code   string
	Status int
	Msg    string
}

func (e *Error) Error() string {
	if e.Msg == "" {
		return e.Code
	}
	return e.Code + ": " + e.Msg
}

func errf(code, format string, a ...any) error {
	return &Error{Code: code, Msg: fmt.Sprintf(format, a...)}
}

// CodeOf returns the code of an error from this package ("" otherwise).
func CodeOf(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	if errors.Is(err, context.Canceled) {
		return CodeCancelled
	}
	return ""
}

// KeyStore keeps API keys (securestore.Store satisfies it).
type KeyStore interface {
	Load(name string) (string, error)
	Save(name, value string) error
}

// KeyName is the secure-store document holding a provider's API key.
func KeyName(providerID string) string { return "ai-key-" + providerID }

// Gateway sends requests to the configured providers. It is safe for concurrent use.
type Gateway struct {
	Settings func() settings.Settings
	Keys     KeyStore
	// HTTP, if set, is used instead of a client built from the provider's proxy (tests).
	HTTP *http.Client
}

// MaxImageBytes caps one image data URL.
const MaxImageBytes = 20 << 20

// resolve finds the provider and model for a request.
func (g *Gateway) resolve(r Request) (settings.AIProvider, string, error) {
	s := g.Settings()
	ref := r.Model
	if ref.Model == "" {
		if t, ok := s.AIToolModels[r.ToolID]; ok && r.ToolID != "" {
			ref = t
		} else {
			ref = s.AIDefault
		}
	}
	if ref.Model == "" {
		// Fall back to the first enabled provider's first model.
		for _, p := range s.AIProviders {
			if p.Enabled && len(p.Models) > 0 {
				return p, p.Models[0], nil
			}
		}
		return settings.AIProvider{}, "", errf(CodeNoProvider, "no AI model is set up")
	}
	for _, p := range s.AIProviders {
		if p.ID == ref.Provider {
			if !p.Enabled {
				return p, "", errf(CodeNoProvider, "provider %q is turned off", p.Name)
			}
			return p, ref.Model, nil
		}
	}
	return settings.AIProvider{}, "", errf(CodeNoProvider, "provider %q not found", ref.Provider)
}

// Provider returns a configured provider by id.
func (g *Gateway) Provider(id string) (settings.AIProvider, bool) {
	for _, p := range g.Settings().AIProviders {
		if p.ID == id {
			return p, true
		}
	}
	return settings.AIProvider{}, false
}

func (g *Gateway) key(p settings.AIProvider) (string, error) {
	if g.Keys == nil {
		return "", nil
	}
	k, err := g.Keys.Load(KeyName(p.ID))
	if err != nil {
		return "", fmt.Errorf("read API key: %w", err)
	}
	return strings.TrimSpace(k), nil
}

// needsKey: local OpenAI-compatible servers (Ollama, LM Studio) work without one.
func needsKey(p settings.AIProvider) bool {
	if p.Protocol != settings.AIOpenAI {
		return true
	}
	u, err := url.Parse(baseURL(p))
	if err != nil {
		return true
	}
	h := u.Hostname()
	return !(h == "localhost" || h == "127.0.0.1" || h == "::1" || strings.HasSuffix(h, ".local"))
}

// baseURL is the provider's base URL or the protocol's default.
func baseURL(p settings.AIProvider) string {
	if p.BaseURL != "" {
		return strings.TrimRight(p.BaseURL, "/")
	}
	switch p.Protocol {
	case settings.AIAnthropic:
		return "https://api.anthropic.com"
	case settings.AIGemini:
		return "https://generativelanguage.googleapis.com"
	default:
		return "https://api.openai.com/v1"
	}
}

func (g *Gateway) client(p settings.AIProvider) (*http.Client, error) {
	if g.HTTP != nil {
		return g.HTTP, nil
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.ResponseHeaderTimeout = 120 * time.Second
	if p.Proxy != "" {
		u, err := url.Parse(p.Proxy)
		if err != nil {
			return nil, errf(CodeBadInput, "invalid proxy: %v", err)
		}
		if u.Scheme == "socks5" {
			d, err := proxy.FromURL(u, &net.Dialer{Timeout: 30 * time.Second})
			if err != nil {
				return nil, errf(CodeBadInput, "invalid proxy: %v", err)
			}
			cd, ok := d.(proxy.ContextDialer)
			if !ok {
				return nil, errf(CodeBadInput, "proxy does not support contexts")
			}
			tr.Proxy = nil
			tr.DialContext = cd.DialContext
		} else {
			tr.Proxy = http.ProxyURL(u)
		}
	}
	return &http.Client{Transport: logx.Transport(tr, "ai")}, nil
}

func validate(r Request) error {
	if len(r.Messages) == 0 {
		return errf(CodeBadInput, "no messages")
	}
	for _, m := range r.Messages {
		if !slices.Contains([]string{"user", "assistant"}, m.Role) {
			return errf(CodeBadInput, "bad role %q", m.Role)
		}
		for _, p := range m.Content {
			switch p.Type {
			case "text":
			case "image":
				if len(p.Image) > MaxImageBytes*4/3+64 {
					return errf(CodeBadInput, "image is larger than 20 MB")
				}
				if _, _, err := splitDataURL(p.Image); err != nil {
					return errf(CodeBadInput, "%v", err)
				}
			default:
				return errf(CodeBadInput, "bad part type %q", p.Type)
			}
		}
	}
	return nil
}

// splitDataURL returns the media type and base64 payload of a data: URL.
func splitDataURL(s string) (mediaType, b64 string, err error) {
	rest, ok := strings.CutPrefix(s, "data:")
	if !ok {
		return "", "", errors.New("image must be a data: URL")
	}
	meta, data, ok := strings.Cut(rest, ",")
	if !ok || !strings.HasSuffix(meta, ";base64") {
		return "", "", errors.New("image must be base64 encoded")
	}
	mediaType = strings.TrimSuffix(meta, ";base64")
	if !strings.HasPrefix(mediaType, "image/") {
		return "", "", errors.New("not an image")
	}
	return mediaType, data, nil
}

// Stream sends r and calls onDelta with each piece of text as it arrives.
// onDelta may be nil. It returns the full result when the model finishes.
func (g *Gateway) Stream(ctx context.Context, r Request, onDelta func(string)) (Result, error) {
	if err := validate(r); err != nil {
		return Result{}, err
	}
	p, model, err := g.resolve(r)
	if err != nil {
		return Result{}, err
	}
	key, err := g.key(p)
	if err != nil {
		return Result{}, err
	}
	if key == "" && needsKey(p) {
		return Result{}, errf(CodeNoKey, "%s has no API key", p.Name)
	}
	c, err := g.client(p)
	if err != nil {
		return Result{}, err
	}
	var b strings.Builder
	emit := func(s string) {
		if s == "" {
			return
		}
		b.WriteString(s)
		if onDelta != nil {
			onDelta(s)
		}
	}
	call := protocolFor(p.Protocol)
	res, err := call.stream(ctx, c, p, key, model, r, emit)
	res.Text = b.String()
	res.Model = settings.ModelRef{Provider: p.ID, Model: model}
	if err != nil {
		if ctx.Err() != nil {
			return res, &Error{Code: CodeCancelled}
		}
		return res, err
	}
	return res, nil
}

// Complete is Stream without deltas.
func (g *Gateway) Complete(ctx context.Context, r Request) (Result, error) {
	return g.Stream(ctx, r, nil)
}

// ListModels asks a provider for its models (sorted).
func (g *Gateway) ListModels(ctx context.Context, providerID string) ([]string, error) {
	p, ok := g.Provider(providerID)
	if !ok {
		return nil, errf(CodeNoProvider, "provider %q not found", providerID)
	}
	key, err := g.key(p)
	if err != nil {
		return nil, err
	}
	if key == "" && needsKey(p) {
		return nil, errf(CodeNoKey, "%s has no API key", p.Name)
	}
	c, err := g.client(p)
	if err != nil {
		return nil, err
	}
	ms, err := protocolFor(p.Protocol).models(ctx, c, p, key)
	if err != nil {
		return nil, err
	}
	slices.Sort(ms)
	return slices.Compact(ms), nil
}

// Embed returns one vector per text, using an embedding model of providerID.
// Anthropic has no embeddings API (CodeUnsupport).
func (g *Gateway) Embed(ctx context.Context, ref settings.ModelRef, texts []string) ([][]float32, error) {
	p, ok := g.Provider(ref.Provider)
	if !ok || ref.Model == "" {
		return nil, errf(CodeNoProvider, "embedding model not set")
	}
	key, err := g.key(p)
	if err != nil {
		return nil, err
	}
	if key == "" && needsKey(p) {
		return nil, errf(CodeNoKey, "%s has no API key", p.Name)
	}
	c, err := g.client(p)
	if err != nil {
		return nil, err
	}
	if len(texts) == 0 {
		return nil, nil
	}
	return protocolFor(p.Protocol).embed(ctx, c, p, key, ref.Model, texts)
}

type protocol interface {
	stream(ctx context.Context, c *http.Client, p settings.AIProvider, key, model string, r Request, emit func(string)) (Result, error)
	models(ctx context.Context, c *http.Client, p settings.AIProvider, key string) ([]string, error)
	embed(ctx context.Context, c *http.Client, p settings.AIProvider, key, model string, texts []string) ([][]float32, error)
}

func protocolFor(name string) protocol {
	switch name {
	case settings.AIAnthropic:
		return anthropic{}
	case settings.AIGemini:
		return gemini{}
	default:
		return openAI{}
	}
}
