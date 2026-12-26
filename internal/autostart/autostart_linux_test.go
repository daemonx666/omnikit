package autostart

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLinuxAutostartOwnedAndDisabled(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	if err := Set(true, "/opt/My App/omnikit%test"); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "autostart", Label+".desktop")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `Exec="/opt/My App/omnikit%%test" --background`) {
		t.Fatal(string(b))
	}
	if on, err := Enabled(); err != nil || !on {
		t.Fatalf("enabled %v %v", on, err)
	}
	if err := Set(false, ""); err != nil {
		t.Fatal(err)
	}
	if on, err := Enabled(); err != nil || on {
		t.Fatalf("disabled %v %v", on, err)
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatal("disable should retain entry", err)
	}
}
func TestLinuxAutostartRejectsForeignEntry(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	p := filepath.Join(dir, "autostart", Label+".desktop")
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("foreign"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Set(true, "/opt/app"); err == nil {
		t.Fatal("foreign entry replaced")
	}
	b, _ := os.ReadFile(p)
	if string(b) != "foreign" {
		t.Fatal("foreign entry changed")
	}
}
