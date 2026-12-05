package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/daemonx666/omnikit/internal/settings"
)

// anthropic speaks the Anthropic Messages API.
type anthropic struct{}

const anthropicVersion = "2023-06-01"

// root strips a trailing /v1 so both "https://api.anthropic.com" and ".../v1" work.
func (anthropic) root(p settings.AIProvider) string {
	return strings.TrimSuffix(baseURL(p), "/v1")
}

func (anthropic) headers(key string) map[string]string {
	return map[string]string{"x-api-key": key, "anthropic-version": anthropicVersion}
}

func (a anthropic) stream(ctx context.Context, c *http.Client, p settings.AIProvider, key, model string, r Request, emit func(string)) (Result, error) {
	var msgs []map[string]any
	for _, m := range r.Messages {
		var parts []map[string]any
		for _, pt := range m.Content {
			if pt.Type == "image" {
				mt, data, _ := splitDataURL(pt.Image)
				parts = append(parts, map[string]any{
					"type":   "image",
					"source": map[string]any{"type": "base64", "media_type": mt, "data": data},
				})
			} else if pt.Text != "" {
				parts = append(parts, map[string]any{"type": "text", "text": pt.Text})
			}
		}
		msgs = append(msgs, map[string]any{"role": m.Role, "content": parts})
	}
	maxTokens := r.MaxTokens
	if maxTokens <= 0 {
		maxTokens = 8192
	}
	system := r.System
	if r.JSON {
		system = strings.TrimSpace(system + "\n\nRespond with a single JSON object only, no prose and no code fences.")
	}
	body := map[string]any{"model": model, "messages": msgs, "max_tokens": maxTokens, "stream": true}
	if system != "" {
		body["system"] = system
	}
	if r.Temperature != nil {
		body["temperature"] = *r.Temperature
	}
	resp, err := post(ctx, c, a.root(p)+"/v1/messages", a.headers(key), body)
	if err != nil {
		return Result{}, err
	}
	defer resp.Body.Close()
	var res Result
	err = readSSE(resp.Body, func(event string, data []byte) (bool, error) {
		var ev struct {
			Type  string `json:"type"`
			Delta struct {
				Type       string `json:"type"`
				Text       string `json:"text"`
				StopReason string `json:"stop_reason"`
			} `json:"delta"`
			Message struct {
				Usage struct {
					InputTokens int `json:"input_tokens"`
				} `json:"usage"`
			} `json:"message"`
			Usage struct {
				OutputTokens int `json:"output_tokens"`
			} `json:"usage"`
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(data, &ev) != nil {
			return false, nil
		}
		switch ev.Type {
		case "message_start":
			res.Usage.InputTokens = ev.Message.Usage.InputTokens
		case "content_block_delta":
			if ev.Delta.Type == "text_delta" {
				emit(ev.Delta.Text)
			}
		case "message_delta":
			if ev.Delta.StopReason != "" {
				res.Stop = ev.Delta.StopReason
			}
			if ev.Usage.OutputTokens > 0 {
				res.Usage.OutputTokens = ev.Usage.OutputTokens
			}
		case "message_stop":
			return true, nil
		case "error":
			return true, errf(CodeHTTP, "%s", ev.Error.Message)
		}
		return false, nil
	})
	return res, err
}

func (a anthropic) models(ctx context.Context, c *http.Client, p settings.AIProvider, key string) ([]string, error) {
	resp, err := get(ctx, c, a.root(p)+"/v1/models?limit=1000", a.headers(key))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var v struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&v); err != nil {
		return nil, errf(CodeHTTP, "unexpected model list: %v", err)
	}
	var out []string
	for _, m := range v.Data {
		out = append(out, m.ID)
	}
	return out, nil
}

func (anthropic) embed(context.Context, *http.Client, settings.AIProvider, string, string, []string) ([][]float32, error) {
	return nil, errf(CodeUnsupport, "Anthropic has no embeddings API")
}
