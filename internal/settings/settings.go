// Package settings stores OmniKit's user preferences as a JSON file in the
// user's config directory. It never stores secrets: AI API keys go to the
// system keychain.
package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
)

// Language values. "system" follows the OS language.
const (
	LangSystem = "system"
	LangZhCN   = "zh-CN"
	LangEn     = "en"
)

// Theme values. "system" follows the OS appearance.
const (
	ThemeSystem = "system"
	ThemeLight  = "light"
	ThemeDark   = "dark"
)

// Output location values for file tools.
const (
	OutputBesideSource = "beside"
	OutputFolder       = "folder"
)

// MaxRecent is how many recently used tools are remembered.
const MaxRecent = 12

// Global shortcut actions. Settings.Shortcuts maps these to accelerators such as
// "Alt+Space" or "CmdOrCtrl+Shift+2"; "" (or a missing key) means no shortcut.
const (
	ShortcutPalette     = "palette"
	ShortcutCapture     = "capture-inbox"
	ShortcutMonitor     = "monitor"
	ShortcutFlows       = "workflows"
	ShortcutToday       = "today"
	ShortcutScreenshot  = "screenshot"
	ShortcutColorPicker = "color-picker"
	ShortcutClipboard   = "clipboard-history"
	ShortcutSelection   = "selection-translate"
	ShortcutAskScreen   = "ask-screen"
)

// ShortcutActions lists every action that can have a global shortcut.
var ShortcutActions = []string{ShortcutPalette, ShortcutScreenshot, ShortcutColorPicker, ShortcutClipboard, ShortcutSelection, ShortcutAskScreen, ShortcutCapture, ShortcutMonitor, ShortcutFlows, ShortcutToday}

// AI gateway protocols.
const (
	AIOpenAI    = "openai"    // OpenAI and compatible APIs (DeepSeek, OpenRouter, Ollama, …)
	AIAnthropic = "anthropic" // Anthropic Messages API
	AIGemini    = "gemini"    // Google Gemini API
)

// AIProvider is one AI service the user added. Its API key is kept in the
// secure store (name "ai-key-<ID>"), never in this file.
type AIProvider struct {
	// ID is a slug: a–z, 0–9 and "-", 1–40 characters.
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Protocol string   `json:"protocol"`
	BaseURL  string   `json:"baseUrl"`
	Models   []string `json:"models"`
	Enabled  bool     `json:"enabled"`
	// Proxy is an optional http(s):// or socks5:// proxy URL for this provider.
	Proxy string `json:"proxy"`
}

// ModelRef picks a model of a provider.
type ModelRef struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
}

// AIVariable is an input of a custom AI tool.
type AIVariable struct {
	Name    string   `json:"name"`  // used as {{name}} in the prompt
	Label   string   `json:"label"` // shown to the user
	Kind    string   `json:"kind"`  // "text", "textarea" or "select"
	Options []string `json:"options"`
	Default string   `json:"default"`
}

// AICustomTool is a prompt template the user saved as a tool (ai.custom-tools).
type AICustomTool struct {
	ID          string       `json:"id"` // slug, unique
	Name        string       `json:"name"`
	Description string       `json:"description"`
	Icon        string       `json:"icon"` // one emoji
	System      string       `json:"system"`
	Prompt      string       `json:"prompt"`
	Variables   []AIVariable `json:"variables"`
	Model       ModelRef     `json:"model"` // empty = default model
}

// ClipboardHistory configures utilities.clipboard-history. It is off until the user turns it on.
type ClipboardHistory struct {
	Enabled bool `json:"enabled"`
	// MaxItems is how many entries are kept (pinned entries are not counted). 10–5000.
	MaxItems int `json:"maxItems"`
	// KeepDays removes unpinned entries older than this; 0 keeps them until MaxItems pushes them out.
	KeepDays int `json:"keepDays"`
	// Encrypt stores entry contents encrypted with a key kept in the system keychain.
	Encrypt bool `json:"encrypt"`
	// Images also records copied images.
	Images bool `json:"images"`
}

// Settings is everything the user can change in the Settings page, plus
// favorites and recent tools.
type Settings struct {
	Language string `json:"language"`
	Theme    string `json:"theme"`
	// PaletteShortcut is the pre-M4 palette shortcut; Normalize moves it into Shortcuts.
	PaletteShortcut string `json:"paletteShortcut,omitempty"`
	// Shortcuts maps ShortcutActions to global accelerators.
	Shortcuts map[string]string `json:"shortcuts"`
	// KeepRunning keeps OmniKit in the menu bar / tray when the window is closed,
	// so global shortcuts and clipboard history keep working.
	KeepRunning      bool             `json:"keepRunning"`
	ClipboardHistory ClipboardHistory `json:"clipboardHistory"`
	// AIProviders are the AI services the user added (Settings → AI).
	AIProviders []AIProvider `json:"aiProviders"`
	// AIDefault is the model AI tools use unless AIToolModels overrides it.
	AIDefault ModelRef `json:"aiDefault"`
	// AIToolModels maps a tool id to the model it uses.
	AIToolModels    map[string]ModelRef `json:"aiToolModels"`
	AICustomTools   []AICustomTool      `json:"aiCustomTools"`
	OutputMode      string              `json:"outputMode"`
	OutputFolder    string              `json:"outputFolder"`
	ClipboardDetect bool                `json:"clipboardDetect"`
	Favorites       []string            `json:"favorites"`
	Recent          []string            `json:"recent"`
	// NetworkTools lists tool ids the user allows to go online.
	NetworkTools []string `json:"networkTools"`
	// BinaryPaths overrides where external programs are found, e.g. {"ffmpeg": "/opt/bin/ffmpeg"}.
	BinaryPaths map[string]string `json:"binaryPaths"`
	// UpdateCheck asks GitHub for a newer version at most once a day.
	UpdateCheck bool `json:"updateCheck"`
	// UpdateSkip is a version the user chose to skip, e.g. "0.2.0".
	UpdateSkip string `json:"updateSkip"`
	// UpdateLastCheck is the Unix time in milliseconds of the last automatic check.
	UpdateLastCheck int64 `json:"updateLastCheck"`
	// LaunchAtLogin mirrors the login item; the system's state wins (see autostart).
	LaunchAtLogin bool `json:"launchAtLogin"`
}

// Defaults returns the settings used on first launch.
func Defaults() Settings {
	return Settings{
		Language:         LangSystem,
		Theme:            ThemeSystem,
		Shortcuts:        map[string]string{ShortcutPalette: "Alt+Space"},
		KeepRunning:      true,
		ClipboardHistory: ClipboardHistory{MaxItems: 500, KeepDays: 30, Encrypt: true, Images: true},
		OutputMode:       OutputBesideSource,
		ClipboardDetect:  true,
		Favorites:        []string{"dev.json-format", "image.compress", "pdf.merge", "dev.timestamp"},
		Recent:           []string{},
		NetworkTools: []string{"converters.currency", "dev.http-client", "text.dictionary", "file.lan-transfer",
			"audio.speech-to-text", "video.subtitles", "image.remove-bg"},
		BinaryPaths:   map[string]string{},
		AIProviders:   []AIProvider{},
		AIToolModels:  map[string]ModelRef{},
		AICustomTools: []AICustomTool{},
		UpdateCheck:   true,
	}
}

// Normalize replaces unknown enum values with defaults and trims lists, so a
// hand-edited or older settings file can never put the app in a bad state.
func (s Settings) Normalize() Settings {
	d := Defaults()
	if !slices.Contains([]string{LangSystem, LangZhCN, LangEn}, s.Language) {
		s.Language = d.Language
	}
	if !slices.Contains([]string{ThemeSystem, ThemeLight, ThemeDark}, s.Theme) {
		s.Theme = d.Theme
	}
	if !slices.Contains([]string{OutputBesideSource, OutputFolder}, s.OutputMode) {
		s.OutputMode = d.OutputMode
	}
	if s.OutputMode == OutputFolder && s.OutputFolder == "" {
		s.OutputMode = OutputBesideSource
	}
	if s.Shortcuts == nil {
		s.Shortcuts = d.Shortcuts
	}
	if s.PaletteShortcut != "" {
		s.Shortcuts[ShortcutPalette] = s.PaletteShortcut
		s.PaletteShortcut = ""
	}
	clean := map[string]string{}
	for _, a := range ShortcutActions {
		if v, ok := s.Shortcuts[a]; ok {
			clean[a] = strings.TrimSpace(v)
		}
	}
	for name, accelerator := range s.Shortcuts {
		if (IsToolShortcut(name) || IsWorkflowShortcut(name)) && len(accelerator) <= 80 && strings.TrimSpace(accelerator) != "" {
			clean[name] = strings.TrimSpace(accelerator)
		}
	}
	s.Shortcuts = clean
	ch := &s.ClipboardHistory
	if ch.MaxItems == 0 {
		ch.MaxItems = d.ClipboardHistory.MaxItems
	}
	ch.MaxItems = min(max(ch.MaxItems, 10), 5000)
	ch.KeepDays = min(max(ch.KeepDays, 0), 3650)
	s.normalizeAI()
	s.Favorites = dedupe(s.Favorites)
	s.Recent = dedupe(s.Recent)
	if len(s.Recent) > MaxRecent {
		s.Recent = s.Recent[:MaxRecent]
	}
	s.NetworkTools = dedupe(s.NetworkTools)
	if s.BinaryPaths == nil {
		s.BinaryPaths = map[string]string{}
	}
	// Launch at login starts the app in the menu bar only, which needs keep running.
	if !s.KeepRunning {
		s.LaunchAtLogin = false
	}
	return s
}

func dedupe(in []string) []string {
	out := make([]string, 0, len(in))
	for _, v := range in {
		if v != "" && !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}

// Store reads and writes settings at a fixed path. It is safe for concurrent use.
type Store struct {
	path string
	mu   sync.Mutex
}

// NewStore returns a store backed by the given file path.
func NewStore(path string) *Store { return &Store{path: path} }

// DefaultPath is <user config dir>/OmniKit/settings.json.
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "OmniKit", "settings.json"), nil
}

// Load returns the saved settings, or defaults if none are saved yet. A file
// that cannot be parsed is kept aside as settings.json.bad and defaults are used.
func (s *Store) Load() (Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return Defaults(), nil
	}
	if err != nil {
		return Defaults(), err
	}
	v := Defaults()
	if err := json.Unmarshal(data, &v); err != nil {
		_ = os.Rename(s.path, s.path+".bad")
		return Defaults(), fmt.Errorf("settings file was invalid and has been reset: %w", err)
	}
	return v.Normalize(), nil
}

// Save normalizes and writes settings atomically (temp file + rename).
func (s *Store) Save(v Settings) (Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v = v.Normalize()
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return v, err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return v, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".settings-*.json")
	if err != nil {
		return v, err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return v, err
	}
	if err := tmp.Close(); err != nil {
		return v, err
	}
	return v, os.Rename(tmp.Name(), s.path)
}

var slugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)

// IsSlug reports whether id is a valid provider / custom tool id.
func IsSlug(id string) bool { return slugRe.MatchString(id) }

// normalizeAI drops providers and custom tools that could not work and
// references to providers that no longer exist.
func (s *Settings) normalizeAI() {
	providers := make([]AIProvider, 0, len(s.AIProviders))
	ids := map[string]bool{}
	for _, p := range s.AIProviders {
		p.ID = strings.TrimSpace(p.ID)
		p.Name = strings.TrimSpace(p.Name)
		p.BaseURL = strings.TrimRight(strings.TrimSpace(p.BaseURL), "/")
		p.Proxy = strings.TrimSpace(p.Proxy)
		if !IsSlug(p.ID) || ids[p.ID] || !slices.Contains([]string{AIOpenAI, AIAnthropic, AIGemini}, p.Protocol) {
			continue
		}
		if u, err := url.Parse(p.BaseURL); p.BaseURL != "" && (err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "") {
			continue
		}
		if p.Proxy != "" {
			if u, err := url.Parse(p.Proxy); err != nil || !slices.Contains([]string{"http", "https", "socks5"}, u.Scheme) || u.Host == "" {
				p.Proxy = ""
			}
		}
		if p.Name == "" {
			p.Name = p.ID
		}
		var models []string
		for _, m := range p.Models {
			if m = strings.TrimSpace(m); m != "" && !slices.Contains(models, m) {
				models = append(models, m)
			}
		}
		p.Models = models
		if p.Models == nil {
			p.Models = []string{}
		}
		ids[p.ID] = true
		providers = append(providers, p)
	}
	s.AIProviders = providers
	valid := func(r ModelRef) bool { return ids[r.Provider] && strings.TrimSpace(r.Model) != "" }
	if !valid(s.AIDefault) {
		s.AIDefault = ModelRef{}
	}
	tm := map[string]ModelRef{}
	for k, v := range s.AIToolModels {
		if valid(v) {
			tm[k] = v
		}
	}
	s.AIToolModels = tm
	tools := make([]AICustomTool, 0, len(s.AICustomTools))
	toolIDs := map[string]bool{}
	for _, t := range s.AICustomTools {
		t.Name = strings.TrimSpace(t.Name)
		if !IsSlug(t.ID) || toolIDs[t.ID] || t.Name == "" {
			continue
		}
		if !valid(t.Model) {
			t.Model = ModelRef{}
		}
		if t.Variables == nil {
			t.Variables = []AIVariable{}
		}
		toolIDs[t.ID] = true
		tools = append(tools, t)
	}
	s.AICustomTools = tools
}

var workflowShortcutPattern = regexp.MustCompile("^flow:[a-zA-Z0-9_-]{1,96}$")

func IsWorkflowShortcut(key string) bool { return workflowShortcutPattern.MatchString(key) }

var toolShortcutPattern = regexp.MustCompile(`^tool:[a-z0-9_-]+[.][a-z0-9_.-]{1,96}$`)

// IsToolShortcut accepts only a local tool identifier, never a path or URI.
func IsToolShortcut(name string) bool { return toolShortcutPattern.MatchString(name) }
