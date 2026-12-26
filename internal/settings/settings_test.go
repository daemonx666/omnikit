package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadMissingFileReturnsDefaults(t *testing.T) {
	s := NewStore(filepath.Join(t.TempDir(), "settings.json"))
	got, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.Language != LangSystem || got.Theme != ThemeSystem || !got.ClipboardDetect {
		t.Fatalf("unexpected defaults: %+v", got)
	}
}

func TestSaveThenLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "settings.json")
	s := NewStore(path)
	in := Defaults()
	in.Language = LangEn
	in.Theme = ThemeDark
	in.Favorites = []string{"dev.base64"}
	if _, err := s.Save(in); err != nil {
		t.Fatal(err)
	}
	got, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.Language != LangEn || got.Theme != ThemeDark || len(got.Favorites) != 1 || got.Favorites[0] != "dev.base64" {
		t.Fatalf("round trip mismatch: %+v", got)
	}
	info, err := os.Stat(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o077 != 0 {
		t.Fatalf("settings dir should be private, got %v", info.Mode().Perm())
	}
}

func TestNormalizeFixesBadValues(t *testing.T) {
	in := Settings{
		Language:   "fr",
		Theme:      "neon",
		OutputMode: OutputFolder, // folder mode without a folder
		Favorites:  []string{"a", "a", "", "b"},
	}
	for i := 0; i < 20; i++ {
		in.Recent = append(in.Recent, string(rune('a'+i)))
	}
	got := in.Normalize()
	if got.Language != LangSystem || got.Theme != ThemeSystem || got.OutputMode != OutputBesideSource {
		t.Fatalf("enums not normalized: %+v", got)
	}
	if len(got.Favorites) != 2 {
		t.Fatalf("favorites not deduped: %v", got.Favorites)
	}
	if len(got.Recent) != MaxRecent {
		t.Fatalf("recent not trimmed: %d", len(got.Recent))
	}
	if got.Shortcuts[ShortcutPalette] != "Alt+Space" {
		t.Fatalf("palette shortcut should get the default: %v", got.Shortcuts)
	}
}

func TestShortcutMigrationAndClipboardLimits(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	old := `{"paletteShortcut":"Ctrl+Alt+K","shortcuts":{"bogus":"X","screenshot":" Alt+2 "},"clipboardHistory":{"maxItems":99999,"keepDays":-3}}`
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := NewStore(path).Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.PaletteShortcut != "" || got.Shortcuts[ShortcutPalette] != "Ctrl+Alt+K" || got.Shortcuts[ShortcutScreenshot] != "Alt+2" {
		t.Fatalf("migration: %q %v", got.PaletteShortcut, got.Shortcuts)
	}
	if _, ok := got.Shortcuts["bogus"]; ok {
		t.Fatal("unknown action kept")
	}
	if got.ClipboardHistory.MaxItems != 5000 || got.ClipboardHistory.KeepDays != 0 {
		t.Fatalf("limits: %+v", got.ClipboardHistory)
	}
	if !got.KeepRunning || got.ClipboardHistory.Enabled {
		t.Fatal("defaults: keepRunning on, clipboard history off")
	}
	// A cleared shortcut stays cleared.
	got.Shortcuts[ShortcutPalette] = ""
	saved, err := NewStore(path).Save(got)
	if err != nil || saved.Shortcuts[ShortcutPalette] != "" {
		t.Fatalf("cleared shortcut: %v %v", saved.Shortcuts, err)
	}
	again, _ := NewStore(path).Load()
	if v, ok := again.Shortcuts[ShortcutPalette]; !ok || v != "" {
		t.Fatalf("reload cleared shortcut: %v", again.Shortcuts)
	}
}

func TestInvalidFileIsSetAsideAndDefaultsUsed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := NewStore(path).Load()
	if err == nil {
		t.Fatal("expected an error for an invalid file")
	}
	if got.Language != LangSystem {
		t.Fatalf("expected defaults, got %+v", got)
	}
	if _, err := os.Stat(path + ".bad"); err != nil {
		t.Fatalf("bad file should be kept aside: %v", err)
	}
}

func TestNormalizeAI(t *testing.T) {
	s := Defaults()
	s.AIProviders = []AIProvider{
		{ID: "openai", Protocol: AIOpenAI, BaseURL: "https://api.openai.com/v1/", Models: []string{" gpt-x ", "gpt-x", ""}},
		{ID: "openai", Protocol: AIOpenAI},                // duplicate id
		{ID: "Bad", Protocol: AIOpenAI},                   // not a slug
		{ID: "x", Protocol: "smtp"},                       // unknown protocol
		{ID: "y", Protocol: AIGemini, BaseURL: "ftp://h"}, // bad URL
		{ID: "local", Protocol: AIOpenAI, BaseURL: "http://localhost:11434/v1", Proxy: "nonsense"},
	}
	s.AIDefault = ModelRef{Provider: "gone", Model: "m"}
	s.AIToolModels = map[string]ModelRef{"ai.chat": {Provider: "openai", Model: "gpt-x"}, "ai.polish": {Provider: "gone", Model: "m"}}
	s.AICustomTools = []AICustomTool{{ID: "t1", Name: "T", Model: ModelRef{Provider: "gone", Model: "m"}}, {ID: "t1", Name: "dup"}, {ID: "t2"}}
	n := s.Normalize()
	if len(n.AIProviders) != 2 || n.AIProviders[0].BaseURL != "https://api.openai.com/v1" || len(n.AIProviders[0].Models) != 1 || n.AIProviders[0].Name != "openai" {
		t.Fatalf("providers: %+v", n.AIProviders)
	}
	if n.AIProviders[1].Proxy != "" {
		t.Fatal("invalid proxy kept")
	}
	if n.AIDefault != (ModelRef{}) || len(n.AIToolModels) != 1 {
		t.Fatalf("refs: %+v %+v", n.AIDefault, n.AIToolModels)
	}
	if len(n.AICustomTools) != 1 || n.AICustomTools[0].Model != (ModelRef{}) {
		t.Fatalf("custom tools: %+v", n.AICustomTools)
	}
}

func TestLaunchAtLoginNeedsKeepRunning(t *testing.T) {
	s := Defaults()
	s.LaunchAtLogin = true
	if !s.Normalize().LaunchAtLogin {
		t.Fatal("keep running is on by default; launch at login should stay")
	}
	s.KeepRunning = false
	if s.Normalize().LaunchAtLogin {
		t.Fatal("launch at login must turn off with keep running")
	}
	if !Defaults().UpdateCheck || Defaults().LaunchAtLogin {
		t.Fatal("defaults: update check on, launch at login off")
	}
}

func TestOldFileGetsUpdateCheckOn(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(p, []byte(`{"language":"en","theme":"dark","keepRunning":true}`), 0o644)
	s, err := NewStore(p).Load()
	if err != nil || !s.UpdateCheck || s.LaunchAtLogin {
		t.Fatal(s.UpdateCheck, s.LaunchAtLogin, err)
	}
}
