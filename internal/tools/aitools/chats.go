package aitools

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

// AiChatFile is a text file inlined in a user message (the text itself is part of the message).
type AiChatFile struct {
	Name  string `json:"name"`
	Chars int    `json:"chars"`
	// Text is the extracted text that was quoted to the model (kept so a conversation can be resent).
	Text string `json:"text,omitempty"`
}

// AiChatMessage is one message of a conversation.
type AiChatMessage struct {
	ID   string `json:"id"`
	Role string `json:"role"` // "user" or "assistant"
	Text string `json:"text"`
	// Images are data: URLs attached to a user message.
	Images []string     `json:"images,omitempty"`
	Files  []AiChatFile `json:"files,omitempty"`
	// Tokens used by an assistant reply (0 when unknown).
	InputTokens  int `json:"inputTokens,omitempty"`
	OutputTokens int `json:"outputTokens,omitempty"`
	// Error is set on an assistant message whose request failed or was stopped.
	Error string `json:"error,omitempty"`
}

// AiChatModel is an optional per-conversation model.
type AiChatModel struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
}

// AiChat is a stored conversation. API keys are never part of it.
type AiChat struct {
	ID       string          `json:"id"`
	Title    string          `json:"title"`
	System   string          `json:"system"`
	Model    AiChatModel     `json:"model"`
	Created  int64           `json:"created"` // unix milliseconds
	Updated  int64           `json:"updated"`
	Messages []AiChatMessage `json:"messages"`
}

// AiChatMeta is the list entry of a conversation.
type AiChatMeta struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Updated  int64  `json:"updated"`
	Messages int    `json:"messages"`
	// Snippet is the matching text when listing by search.
	Snippet string `json:"snippet"`
}

var idRe = regexp.MustCompile(`^[a-f0-9]{8,32}$`)

// chatStore keeps one JSON file per conversation under <DataDir>/ai/chats.
type chatStore struct {
	mu  sync.Mutex
	dir string
}

func (s *Service) chats() *chatStore {
	s.chatOnce.Do(func() { s.chatStore = &chatStore{dir: filepath.Join(s.deps.DataDir, "ai", "chats")} })
	return s.chatStore
}

func (c *chatStore) path(id string) (string, error) {
	if !idRe.MatchString(id) {
		return "", errors.New("invalid conversation id")
	}
	return filepath.Join(c.dir, id+".json"), nil
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

var lastMs atomic.Int64

// nowMs returns the time in milliseconds, strictly increasing within the process
// so that chats saved in the same millisecond still list newest first.
func nowMs() int64 {
	for {
		prev := lastMs.Load()
		t := max(time.Now().UnixMilli(), prev+1)
		if lastMs.CompareAndSwap(prev, t) {
			return t
		}
	}
}

func (c *chatStore) read(id string) (AiChat, error) {
	p, err := c.path(id)
	if err != nil {
		return AiChat{}, err
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return AiChat{}, err
	}
	var ch AiChat
	if err := json.Unmarshal(b, &ch); err != nil {
		return AiChat{}, err
	}
	if ch.Messages == nil {
		ch.Messages = []AiChatMessage{}
	}
	return ch, nil
}

func (c *chatStore) write(ch AiChat) error {
	p, err := c.path(ch.ID)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(c.dir, 0o700); err != nil {
		return err
	}
	b, err := json.Marshal(ch)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(c.dir, ".tmp-*")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), p)
}

func (c *chatStore) all() []AiChat {
	ents, _ := os.ReadDir(c.dir)
	var out []AiChat
	for _, e := range ents {
		id := strings.TrimSuffix(e.Name(), ".json")
		if e.IsDir() || id == e.Name() || !idRe.MatchString(id) {
			continue
		}
		if ch, err := c.read(id); err == nil {
			out = append(out, ch)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Updated > out[j].Updated })
	return out
}

func meta(ch AiChat, snippet string) AiChatMeta {
	return AiChatMeta{ID: ch.ID, Title: ch.Title, Updated: ch.Updated, Messages: len(ch.Messages), Snippet: snippet}
}

// AiChatCreate starts an empty conversation.
func (s *Service) AiChatCreate(title, system string) (AiChat, error) {
	c := s.chats()
	c.mu.Lock()
	defer c.mu.Unlock()
	t := nowMs()
	ch := AiChat{ID: newID(), Title: clipRunes(strings.TrimSpace(title), 120), System: system, Created: t, Updated: t, Messages: []AiChatMessage{}}
	return ch, c.write(ch)
}

// AiChatList returns the conversations, newest first.
func (s *Service) AiChatList() []AiChatMeta {
	c := s.chats()
	c.mu.Lock()
	defer c.mu.Unlock()
	out := []AiChatMeta{}
	for _, ch := range c.all() {
		out = append(out, meta(ch, ""))
	}
	return out
}

// AiChatGet loads a conversation.
func (s *Service) AiChatGet(id string) (AiChat, error) {
	c := s.chats()
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.read(id)
}

// AiChatSave stores a conversation (created if its id is unknown) and returns it with the new update time.
func (s *Service) AiChatSave(ch AiChat) (AiChat, error) {
	c := s.chats()
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, err := c.path(ch.ID); err != nil {
		return AiChat{}, err
	}
	for _, m := range ch.Messages {
		if m.Role != "user" && m.Role != "assistant" {
			return AiChat{}, errors.New("invalid message role")
		}
	}
	if ch.Messages == nil {
		ch.Messages = []AiChatMessage{}
	}
	ch.Title = clipRunes(strings.TrimSpace(ch.Title), 120)
	if old, err := c.read(ch.ID); err == nil {
		ch.Created = old.Created
	} else if ch.Created == 0 {
		ch.Created = nowMs()
	}
	ch.Updated = nowMs()
	return ch, c.write(ch)
}

// AiChatRename changes a conversation's title.
func (s *Service) AiChatRename(id, title string) error {
	c := s.chats()
	c.mu.Lock()
	defer c.mu.Unlock()
	ch, err := c.read(id)
	if err != nil {
		return err
	}
	ch.Title = clipRunes(strings.TrimSpace(title), 120)
	return c.write(ch)
}

// AiChatDelete removes a conversation for good (it only holds the user's own chat text).
func (s *Service) AiChatDelete(id string) error {
	c := s.chats()
	c.mu.Lock()
	defer c.mu.Unlock()
	p, err := c.path(id)
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// AiChatSearch finds conversations whose title, system prompt or messages contain query (case-insensitive).
func (s *Service) AiChatSearch(query string) []AiChatMeta {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return s.AiChatList()
	}
	c := s.chats()
	c.mu.Lock()
	defer c.mu.Unlock()
	out := []AiChatMeta{}
	for _, ch := range c.all() {
		if strings.Contains(strings.ToLower(ch.Title), q) {
			out = append(out, meta(ch, ""))
			continue
		}
		for _, m := range ch.Messages {
			if sn, ok := snippet(m.Text, q); ok {
				out = append(out, meta(ch, sn))
				break
			}
		}
	}
	return out
}

// snippet returns text around the first case-insensitive match of lowered q.
func snippet(text, q string) (string, bool) {
	low := strings.ToLower(text)
	i := strings.Index(low, q)
	if i < 0 {
		return "", false
	}
	if len(low) != len(text) { // case mapping changed byte lengths; fall back to the start
		return clipRunes(strings.TrimSpace(text), 80), true
	}
	start, end := i, i+len(q)
	for n := 0; start > 0 && n < 30; n++ {
		_, sz := utf8.DecodeLastRuneInString(text[:start])
		start -= sz
	}
	for n := 0; end < len(text) && n < 50; n++ {
		_, sz := utf8.DecodeRuneInString(text[end:])
		end += sz
	}
	sn := strings.Join(strings.Fields(text[start:end]), " ")
	if start > 0 {
		sn = "…" + sn
	}
	if end < len(text) {
		sn += "…"
	}
	return sn, true
}

func clipRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n])
}
