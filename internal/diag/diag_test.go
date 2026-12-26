package diag

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/daemonx666/omnikit/internal/settings"
)

func TestExportHasNoPrivateDetails(t *testing.T) {
	home, _ := os.UserHomeDir()
	cur := settings.Defaults()
	cur.AIProviders = []settings.AIProvider{{ID: "corp", Name: "公司网关", Protocol: settings.AIOpenAI, BaseURL: "https://ai.corp.example/v1", Models: []string{"m1", "m2"}, Enabled: true, Proxy: "socks5://10.0.0.1:1080"}}
	cur.AIDefault = settings.ModelRef{Provider: "corp", Model: "m1"}
	cur.AICustomTools = []settings.AICustomTool{{ID: "x", Name: "周报", Prompt: "秘密提示词"}}
	cur.OutputFolder = filepath.Join(home, "私人文件夹")
	s := New(Deps{Version: "0.2.0", DataDir: t.TempDir(), Settings: func() settings.Settings { return cur }})

	dest := filepath.Join(t.TempDir(), s.DiagDefaultName())
	if err := s.DiagExport(dest); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.OpenReader(dest)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	var all strings.Builder
	names := map[string]bool{}
	for _, f := range zr.File {
		names[f.Name] = true
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		rc.Close()
		all.Write(b)
	}
	for _, want := range []string{"info.txt", "settings.json"} {
		if !names[want] {
			t.Fatalf("zip lacks %s: %v", want, names)
		}
	}
	text := all.String()
	for _, bad := range []string{"公司网关", "corp.example", "10.0.0.1", "周报", "秘密提示词", home} {
		if strings.Contains(text, bad) {
			t.Fatalf("zip contains %q", bad)
		}
	}
	for _, want := range []string{"0.2.0", `"protocol": "openai"`, `"models": 2`, `"aiCustomTools": 1`, "私人文件夹"} {
		if !strings.Contains(text, want) {
			t.Fatalf("zip lacks %q", want)
		}
	}
}

func TestExportLeavesNothingOnFailure(t *testing.T) {
	s := New(Deps{Version: "0.2.0", DataDir: t.TempDir(), Settings: settings.Defaults})
	if err := s.DiagExport(filepath.Join(t.TempDir(), "missing", "x.zip")); err == nil {
		t.Fatal("expected an error")
	}
}

func TestReportIssueURL(t *testing.T) {
	u := New(Deps{Version: "0.2.0"}).DiagReportIssueURL()
	if !strings.Contains(u, "template=bug_report.yml") || !strings.Contains(u, "version=0.2.0") || !strings.Contains(u, "os=") {
		t.Fatal(u)
	}
}
