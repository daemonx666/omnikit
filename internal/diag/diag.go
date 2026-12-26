// Package diag builds the diagnostics zip a user can attach to a bug report,
// and takes error reports from the front end into the log.
//
// Nothing here goes online. The zip holds system and component information,
// the settings with anything personal removed, and the log files (which by
// design hold no file names, contents or secrets; see logx).
package diag

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/daemonx666/omnikit/internal/logx"
	"github.com/daemonx666/omnikit/internal/media"
	"github.com/daemonx666/omnikit/internal/models"
	"github.com/daemonx666/omnikit/internal/platform"
	"github.com/daemonx666/omnikit/internal/settings"
)

// IssueURL is the "new bug report" form on GitHub.
const IssueURL = "https://github.com/daemonx666/omnikit/issues/new"

// Deps is what the diagnostics need from the rest of the app.
type Deps struct {
	Version  string
	DataDir  string
	Settings func() settings.Settings
	// Program reports an external program (ffmpeg, whisper-cli).
	Program func(name string) media.ProgramStatus
	// Models lists the known models and whether each is installed.
	Models func() []models.Status
	// LaunchAtLogin reports the login item state; nil = unknown.
	LaunchAtLogin func() bool
}

// Service is bound to the front end.
type Service struct{ d Deps }

// New returns the service.
func New(d Deps) *Service { return &Service{d: d} }

// DiagLogDir returns the log folder, or "" if logs go to stderr only.
func (s *Service) DiagLogDir() string { return logx.Dir() }

// DiagOpenLogDir opens the log folder in Finder / Explorer.
func (s *Service) DiagOpenLogDir() error {
	dir := logx.Dir()
	if dir == "" {
		return fmt.Errorf("logs are not available")
	}
	return platform.Open(dir)
}

// DiagReportIssueURL returns the bug report form with version and OS filled in.
func (s *Service) DiagReportIssueURL() string {
	q := url.Values{}
	q.Set("template", "bug_report.yml")
	q.Set("version", s.d.Version)
	q.Set("os", platform.OSVersion()+" "+runtime.GOARCH)
	return IssueURL + "?" + q.Encode()
}

// DiagLogFrontendError writes an uncaught front-end error to the log.
func (s *Service) DiagLogFrontendError(message, stack string) {
	slog.Error("frontend error", "msg", logx.Scrub(clip(message, 500)), "stack", logx.Scrub(clip(stack, 4000)))
}

// DefaultName is the suggested file name for the zip.
func (s *Service) DiagDefaultName() string {
	return fmt.Sprintf("OmniKit-diagnostics-%s-%s.zip", s.d.Version, time.Now().Format("20060102"))
}

// DiagExport writes the diagnostics zip to dest. It writes a temporary file
// next to dest and renames it, so a failure leaves nothing behind.
func (s *Service) DiagExport(dest string) error {
	if dest == "" {
		return fmt.Errorf("no file chosen")
	}
	tmp, err := os.CreateTemp(filepath.Dir(dest), ".omnikit-diag-*.zip")
	if err != nil {
		return err
	}
	ok := false
	defer func() {
		if !ok {
			tmp.Close()
			os.Remove(tmp.Name())
		}
	}()
	zw := zip.NewWriter(tmp)
	if err := s.write(zw); err != nil {
		return err
	}
	if err := zw.Close(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), dest); err != nil {
		return err
	}
	ok = true
	slog.Info("diagnostics exported")
	return nil
}

func (s *Service) write(zw *zip.Writer) error {
	add := func(name string, data []byte) error {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: time.Now()})
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	}
	cur := s.d.Settings()
	if err := add("info.txt", []byte(s.info(cur))); err != nil {
		return err
	}
	red, err := json.MarshalIndent(Redact(cur), "", "  ")
	if err != nil {
		return err
	}
	if err := add("settings.json", red); err != nil {
		return err
	}
	dir := logx.Dir()
	if dir == "" {
		return add("logs/README.txt", []byte("File logging was not available on this computer.\n"))
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), logx.FileName) {
			continue
		}
		f, err := os.Open(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		w, err := zw.CreateHeader(&zip.FileHeader{Name: "logs/" + e.Name(), Method: zip.Deflate, Modified: time.Now()})
		if err == nil {
			_, err = io.Copy(w, f)
		}
		f.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// info is the human-readable summary at the top of the zip.
func (s *Service) info(cur settings.Settings) string {
	var b strings.Builder
	line := func(k string, v any) { fmt.Fprintf(&b, "%-16s %v\n", k+":", v) }
	line("OmniKit", s.d.Version)
	line("System", platform.OSVersion())
	line("Architecture", runtime.GOARCH)
	line("Language", cur.Language)
	line("Theme", cur.Theme)
	line("Keep running", cur.KeepRunning)
	if s.d.LaunchAtLogin != nil {
		line("Launch at login", s.d.LaunchAtLogin())
	}
	line("Update check", cur.UpdateCheck)
	line("Clipboard log", cur.ClipboardHistory.Enabled)
	line("Output", cur.OutputMode)
	line("Exported", time.Now().Format(time.RFC3339))
	b.WriteString("\nPrograms\n")
	for _, name := range []string{"ffmpeg", "whisper-cli"} {
		if s.d.Program == nil {
			break
		}
		st := s.d.Program(name)
		if !st.Found {
			fmt.Fprintf(&b, "  %-12s not found\n", name)
			continue
		}
		fmt.Fprintf(&b, "  %-12s %s (%s)\n    %s\n", name, programSource(name, st.Path, cur), home(st.Path), st.Version)
	}
	b.WriteString("\nModels\n")
	n := 0
	if s.d.Models != nil {
		for _, m := range s.d.Models() {
			if m.Installed {
				fmt.Fprintf(&b, "  %-28s %s\n", m.ID, size(m.Size))
				n++
			}
		}
	}
	if n == 0 {
		b.WriteString("  (none)\n")
	}
	fmt.Fprintf(&b, "\nData folder      %s, %s\n", home(s.d.DataDir), size(dirSize(s.d.DataDir)))
	return b.String()
}

// programSource says whether a program is the bundled one, chosen by the user, or found on the system.
func programSource(name, path string, cur settings.Settings) string {
	if cur.BinaryPaths[name] != "" {
		return "chosen in Settings"
	}
	if exe, err := os.Executable(); err == nil {
		app := filepath.Dir(exe)
		if runtime.GOOS == "darwin" {
			app = filepath.Dir(app) // Contents/
		}
		if strings.HasPrefix(path, app+string(filepath.Separator)) {
			return "bundled"
		}
	}
	return "system"
}

// Redacted is the settings as written to the diagnostics zip.
type Redacted struct {
	settings.Settings
	// AIProviders keeps only the protocol and number of models of each.
	AIProviders []RedactedProvider `json:"aiProviders"`
	// AICustomTools is only a count.
	AICustomTools int `json:"aiCustomTools"`
}

// RedactedProvider is an AI provider without its name, address or proxy.
type RedactedProvider struct {
	Protocol string `json:"protocol"`
	Models   int    `json:"models"`
	Enabled  bool   `json:"enabled"`
	Proxy    bool   `json:"proxy"`
}

// Redact removes what could identify the user or their organisation:
// AI provider names, addresses and proxies, custom AI prompts, and the home
// folder in paths. Tool ids and switches stay.
func Redact(s settings.Settings) Redacted {
	r := Redacted{Settings: s, AICustomTools: len(s.AICustomTools)}
	for _, p := range s.AIProviders {
		r.AIProviders = append(r.AIProviders, RedactedProvider{Protocol: p.Protocol, Models: len(p.Models), Enabled: p.Enabled, Proxy: p.Proxy != ""})
	}
	if r.AIProviders == nil {
		r.AIProviders = []RedactedProvider{}
	}
	r.Settings.AIProviders = nil
	r.Settings.AICustomTools = nil
	// A default model names a provider id the user typed; keep only whether one is set.
	if s.AIDefault.Provider != "" {
		r.Settings.AIDefault = settings.ModelRef{Provider: "(set)", Model: "(set)"}
	}
	r.Settings.AIToolModels = nil
	r.Settings.OutputFolder = home(s.OutputFolder)
	bp := map[string]string{}
	for k, v := range s.BinaryPaths {
		bp[k] = home(v)
	}
	r.Settings.BinaryPaths = bp
	return r
}

func home(p string) string {
	if p == "" {
		return ""
	}
	return logx.Scrub(p)
}

func clip(s string, n int) string {
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}

func size(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

func dirSize(dir string) int64 {
	var n int64
	filepath.WalkDir(dir, func(_ string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if fi, err := d.Info(); err == nil {
				n += fi.Size()
			}
		}
		return nil
	})
	return n
}
