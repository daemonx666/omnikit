package ai

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/daemonx666/omnikit/internal/settings"
)

// openAI speaks the Chat Completions API (OpenAI and the many compatible servers).
type openAI struct{}

func (openAI) headers(key string) map[string]string {
	h := map[string]string{"Accept": "text/event-stream"}
	if key != "" {
		h["Authorization"] = "Bearer " + key
	}
	return h
}

func (o openAI) stream(ctx context.Context, c *http.Client, p settings.AIProvider, key, model string, r Request, emit func(string)) (Result, error) {
	type imageURL struct {
		URL string `json:"url"`
	}
	type part struct {
		Type     string    `json:"type"`
		Text     string    `json:"text,omitempty"`
		ImageURL *imageURL `json:"image_url,omitempty"`
	}
	var msgs []map[string]any
	if r.System != "" {
		msgs = append(msgs, map[string]any{"role": "system", "content": r.System})
	}
	for _, m := range r.Messages {
		onlyText := true
		for _, pt := range m.Content {
			if pt.Type != "text" {
				onlyText = false
			}
		}
		if onlyText {
			// Plain string content works with every compatible server.
			s := ""
			for _, pt := range m.Content {
				s += pt.Text
			}
			msgs = append(msgs, map[string]any{"role": m.Role, "content": s})
			continue
		}
		var parts []part
		for _, pt := range m.Content {
			if pt.Type == "image" {
				parts = append(parts, part{Type: "image_url", ImageURL: &imageURL{URL: pt.Image}})
			} else {
				parts = append(parts, part{Type: "text", Text: pt.Text})
			}
		}
		msgs = append(msgs, map[string]any{"role": m.Role, "content": parts})
	}
	body := map[string]any{
		"model":          model,
		"messages":       msgs,
		"stream":         true,
		"stream_options": map[string]any{"include_usage": true},
	}
	if r.Temperature != nil {
		body["temperature"] = *r.Temperature
	}
	if r.MaxTokens > 0 {
		body["max_tokens"] = r.MaxTokens
	}
	if r.JSON {
		body["response_format"] = map[string]string{"type": "json_object"}
	}
	resp, err := post(ctx, c, baseURL(p)+"/chat/completions", o.headers(key), body)
	if err != nil {
		return Result{}, err
	}
	defer resp.Body.Close()
	var res Result
	err = readSSE(resp.Body, func(_ string, data []byte) (bool, error) {
		var ch struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
				FinishReason *string `json:"finish_reason"`
			} `json:"choices"`
			Usage *struct {
				PromptTokens     int `json:"prompt_tokens"`
				CompletionTokens int `json:"completion_tokens"`
			} `json:"usage"`
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(data, &ch) != nil {
			return false, nil
		}
		if ch.Error != nil {
			return true, errf(CodeHTTP, "%s", ch.Error.Message)
		}
		for _, c := range ch.Choices {
			emit(c.Delta.Content)
			if c.FinishReason != nil && *c.FinishReason != "" {
				res.Stop = *c.FinishReason
			}
		}
		if ch.Usage != nil {
			res.Usage = Usage{InputTokens: ch.Usage.PromptTokens, OutputTokens: ch.Usage.CompletionTokens}
		}
		return false, nil
	})
	return res, err
}

func (o openAI) models(ctx context.Context, c *http.Client, p settings.AIProvider, key string) ([]string, error) {
	h := o.headers(key)
	delete(h, "Accept")
	resp, err := get(ctx, c, baseURL(p)+"/models", h)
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
		if m.ID != "" {
			out = append(out, m.ID)
		}
	}
	return out, nil
}

func (o openAI) embed(ctx context.Context, c *http.Client, p settings.AIProvider, key, model string, texts []string) ([][]float32, error) {
	h := o.headers(key)
	delete(h, "Accept")
	resp, err := post(ctx, c, baseURL(p)+"/embeddings", h, map[string]any{"model": model, "input": texts})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var v struct {
		Data []struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&v); err != nil {
		return nil, errf(CodeHTTP, "unexpected embeddings: %v", err)
	}
	out := make([][]float32, len(texts))
	for _, d := range v.Data {
		if d.Index >= 0 && d.Index < len(out) {
			out[d.Index] = d.Embedding
		}
	}
	for _, e := range out {
		if e == nil {
			return nil, errf(CodeHTTP, "embeddings missing in the response")
		}
	}
	return out, nil
}
