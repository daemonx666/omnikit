package autostart

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestDarwinLaunchAgent(t *testing.T) {
	dir := t.TempDir()
	old := agentDir
	agentDir = func() (string, error) { return dir, nil }
	defer func() { agentDir = old }()

	if on, err := Enabled(); err != nil || on {
		t.Fatal(on, err)
	}
	exe := "/Applications/OmniKit & Co.app/Contents/MacOS/omnikit"
	if err := Set(true, exe); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, Label+".plist"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if !strings.Contains(s, "OmniKit &amp; Co.app") || !strings.Contains(s, "<string>--background</string>") || !strings.Contains(s, "<key>RunAtLoad</key>") {
		t.Fatal(s)
	}
	if plutil, err := exec.LookPath("plutil"); err == nil {
		if out, err := exec.Command(plutil, "-lint", filepath.Join(dir, Label+".plist")).CombinedOutput(); err != nil {
			t.Fatalf("plutil: %s", out)
		}
	}
	// Moving the app rewrites the path.
	if err := Set(true, "/Users/x/Downloads/OmniKit.app/Contents/MacOS/omnikit"); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(filepath.Join(dir, Label+".plist"))
	if !strings.Contains(string(b), "Downloads/OmniKit.app") {
		t.Fatal(string(b))
	}
	if on, _ := Enabled(); !on {
		t.Fatal("expected on")
	}
	if err := Set(false, ""); err != nil {
		t.Fatal(err)
	}
	if err := Set(false, ""); err != nil {
		t.Fatal("turning off twice:", err)
	}
	if on, _ := Enabled(); on {
		t.Fatal("expected off")
	}
}
