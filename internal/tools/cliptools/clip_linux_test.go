package cliptools

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLinuxCapabilityDetection(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("DISPLAY", "")
	t.Setenv("WAYLAND_DISPLAY", "wayland-0")
	if got := linuxBackend(); got != "" {
		t.Fatal(got)
	}
	for _, name := range []string{"wl-paste", "wl-copy"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if got := linuxBackend(); got != "wayland" {
		t.Fatal(got)
	}
}
