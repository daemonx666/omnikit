package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/daemonx666/omnikit/internal/settings"
)

// gemini speaks the Google Gemini (Generative Language) API.
type gemini struct{}

// root strips a trailing /v1beta so either form of base URL works.
func (gemini) root(p settings.AIProvider) string {
	return strings.TrimSuffix(baseURL(p), "/v1beta")
}

func (gemini) headers(key string) map[string]string {
	return map[string]string{"x-goog-api-key": key}
}

func modelPath(model string) string {
	return "models/" + url.PathEscape(strings.TrimPrefix(model, "models/"))
}

func (g gemini) stream(ctx context.Context, c *http.Client, p settings.AIProvider, key, model string, r Request, emit func(string)) (Result, error) {
	var contents []map[string]any
	for _, m := range r.Messages {
		role := "user"
		if m.Role == "assistant" {
			role = "model"
		}
		var parts []map[string]any
		for _, pt := range m.Content {
			if pt.Type == "image" {
				mt, data, _ := splitDataURL(pt.Image)
				parts = append(parts, map[string]any{"inline_data": map[string]any{"mime_type": mt, "data": data}})
			} else if pt.Text != "" {
				parts = append(parts, map[string]any{"text": pt.Text})
			}
		}
		contents = append(contents, map[string]any{"role": role, "parts": parts})
	}
	body := map[string]any{"contents": contents}
	if r.System != "" {
		body["systemInstruction"] = map[string]any{"parts": []map[string]any{{"text": r.System}}}
	}
	cfg := map[string]any{}
	if r.Temperature != nil {
		cfg["temperature"] = *r.Temperature
	}
	if r.MaxTokens > 0 {
		cfg["maxOutputTokens"] = r.MaxTokens
	}
	if r.JSON {
		cfg["responseMimeType"] = "application/json"
	}
	if len(cfg) > 0 {
		body["generationConfig"] = cfg
	}
	u := g.root(p) + "/v1beta/" + modelPath(model) + ":streamGenerateContent?alt=sse"
	resp, err := post(ctx, c, u, g.headers(key), body)
	if err != nil {
		return Result{}, err
	}
	defer resp.Body.Close()
	var res Result
	err = readSSE(resp.Body, func(_ string, data []byte) (bool, error) {
		var ch struct {
			Candidates []struct {
				Content struct {
					Parts []struct {
						Text    string `json:"text"`
						Thought bool   `json:"thought"`
					} `json:"parts"`
				} `json:"content"`
				FinishReason string `json:"finishReason"`
			} `json:"candidates"`
			UsageMetadata *struct {
				PromptTokenCount     int `json:"promptTokenCount"`
				CandidatesTokenCount int `json:"candidatesTokenCount"`
			} `json:"usageMetadata"`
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
		for _, cand := range ch.Candidates {
			for _, pt := range cand.Content.Parts {
				if !pt.Thought {
					emit(pt.Text)
				}
			}
			if cand.FinishReason != "" {
				res.Stop = strings.ToLower(cand.FinishReason)
			}
		}
		if ch.UsageMetadata != nil {
			res.Usage = Usage{InputTokens: ch.UsageMetadata.PromptTokenCount, OutputTokens: ch.UsageMetadata.CandidatesTokenCount}
		}
		return false, nil
	})
	return res, err
}

func (g gemini) models(ctx context.Context, c *http.Client, p settings.AIProvider, key string) ([]string, error) {
	var out []string
	token := ""
	for range 20 { // pages
		u := g.root(p) + "/v1beta/models?pageSize=1000"
		if token != "" {
			u += "&pageToken=" + url.QueryEscape(token)
		}
		resp, err := get(ctx, c, u, g.headers(key))
		if err != nil {
			return nil, err
		}
		var v struct {
			Models []struct {
				Name    string   `json:"name"`
				Methods []string `json:"supportedGenerationMethods"`
			} `json:"models"`
			Next string `json:"nextPageToken"`
		}
		err = json.NewDecoder(resp.Body).Decode(&v)
		resp.Body.Close()
		if err != nil {
			return nil, errf(CodeHTTP, "unexpected model list: %v", err)
		}
		for _, m := range v.Models {
			if slices.Contains(m.Methods, "generateContent") || slices.Contains(m.Methods, "embedContent") {
				out = append(out, strings.TrimPrefix(m.Name, "models/"))
			}
		}
		if v.Next == "" {
			break
		}
		token = v.Next
	}
	return out, nil
}

func (g gemini) embed(ctx context.Context, c *http.Client, p settings.AIProvider, key, model string, texts []string) ([][]float32, error) {
	reqs := make([]map[string]any, len(texts))
	for i, t := range texts {
		reqs[i] = map[string]any{
			"model":   modelPath(model),
			"content": map[string]any{"parts": []map[string]any{{"text": t}}},
		}
	}
	u := g.root(p) + "/v1beta/" + modelPath(model) + ":batchEmbedContents"
	resp, err := post(ctx, c, u, g.headers(key), map[string]any{"requests": reqs})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var v struct {
		Embeddings []struct {
			Values []float32 `json:"values"`
		} `json:"embeddings"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&v); err != nil {
		return nil, errf(CodeHTTP, "unexpected embeddings: %v", err)
	}
	if len(v.Embeddings) != len(texts) {
		return nil, errf(CodeHTTP, "got %d embeddings for %d texts", len(v.Embeddings), len(texts))
	}
	out := make([][]float32, len(texts))
	for i, e := range v.Embeddings {
		out[i] = e.Values
	}
	return out, nil
}
