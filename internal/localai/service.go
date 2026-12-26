package localai

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

// Window is one quota interval. Unknown percentages are not a zero balance.
// ResetsAt uses Unix seconds; Minutes or ResetsAt may be zero when omitted.
type Window struct {
	Bucket    string  `json:"bucket"`
	Minutes   int     `json:"minutes"`
	Remaining float64 `json:"remaining"`
	ResetsAt  int64   `json:"resetsAt"`
}

type Client struct {
	ID      string   `json:"id"`
	State   string   `json:"state"`
	Auth    string   `json:"auth,omitempty"`
	Plan    string   `json:"plan,omitempty"`
	Windows []Window `json:"windows,omitempty"`
	Issue   string   `json:"issue,omitempty"`
}

type Snapshot struct {
	CheckedAt int64    `json:"checkedAt"`
	Clients   []Client `json:"clients"`
}

// Service coalesces refreshes and keeps only sanitized metadata in memory.
type Service struct {
	mu       sync.Mutex
	closing  bool
	workers  sync.WaitGroup
	runs     map[string]context.CancelFunc
	canceled map[string]time.Time
	inflight *readFlight
	current  Snapshot
	checked  time.Time
}

type readFlight struct {
	cancel   context.CancelFunc
	done     chan struct{}
	snapshot Snapshot
	err      error
}

// Read shares the exact response, including cancellation, with concurrent
// callers. Never return a previous user's quota when the current read fails.
func (s *Service) Read(ctx context.Context, force bool) (Snapshot, error) {
	s.mu.Lock()
	if s.closing {
		s.mu.Unlock()
		return Snapshot{}, context.Canceled
	}
	if f := s.inflight; f != nil {
		s.mu.Unlock()
		select {
		case <-ctx.Done():
			return Snapshot{}, ctx.Err()
		case <-f.done:
			return f.snapshot, f.err
		}
	}
	// Leave headroom for the CLI lookup so the next five-minute poll gets a new sample.
	ttl := 5*time.Minute - 15*time.Second
	if force {
		ttl = 5 * time.Second
	}
	if time.Since(s.checked) < ttl {
		snap := s.current
		s.mu.Unlock()
		return snap, nil
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	s.workers.Add(1)
	defer s.workers.Done()
	f := &readFlight{done: make(chan struct{}), cancel: cancel}
	s.inflight = f
	s.mu.Unlock()

	result := probe(ctx)
	s.mu.Lock()
	defer s.mu.Unlock()
	defer close(f.done)
	s.inflight = nil
	f.err = ctx.Err()
	if f.err == nil {
		s.checked = time.Now()
		result.CheckedAt = s.checked.Unix()
		s.current = result
		f.snapshot = result
	} else {
		s.checked = time.Time{}
		s.current = Snapshot{}
	}
	return f.snapshot, f.err
}

// ServiceShutdown is called by Wails on an actual quit. No new subprocess
// can start after the shutdown guard is set, including a refresh in the UI.
func (s *Service) ServiceShutdown() error {
	s.mu.Lock()
	s.closing = true
	if s.inflight != nil {
		s.inflight.cancel()
	}
	for _, cancel := range s.runs {
		cancel()
	}
	s.current = Snapshot{}
	s.mu.Unlock()
	drained := make(chan struct{})
	go func() { s.workers.Wait(); close(drained) }()
	select {
	case <-drained:
		return nil
	case <-time.After(2 * time.Second):
		return errors.New("local AI shutdown timed out")
	}
}

func probe(ctx context.Context) Snapshot {
	ctx, cancel := context.WithTimeout(ctx, 14*time.Second)
	defer cancel()
	ids := []string{"codex", "claude", "gemini", "ollama"}
	result := Snapshot{Clients: make([]Client, len(ids))}
	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Go(func() {
			cli, ok := locate(id)
			client := Client{ID: id, State: "absent"}
			if ok {
				switch id {
				case "codex":
					client = readCodex(ctx, cli)
				case "claude":
					client = readClaude(ctx, cli)
				default:
					// Presence alone does not imply login, subscription or a running server.
					client.State = "installed"
				}
			}
			result.Clients[i] = client
		})
	}
	wg.Wait()
	return result
}

func failure(ctx context.Context, err error) string {
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return "timeout"
	case errors.Is(ctx.Err(), context.Canceled):
		return "cancelled"
	case errors.Is(err, errProtocol), errors.Is(err, io.ErrUnexpectedEOF):
		return "incompatible"
	case errors.Is(err, errRemote):
		return "unavailable"
	default:
		return "cliError"
	}
}

// Restrict external identifiers to short, printable labels. Raw CLI output,
// e-mail addresses, account IDs and credential files are never returned.
func identifier(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 80 {
		return ""
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune(" ._+-()", r)) {
			return ""
		}
	}
	return s
}

func readClaude(ctx context.Context, cli executable) Client {
	c := Client{ID: "claude", State: "unknown"}
	ctx, cancel := context.WithTimeout(ctx, 7*time.Second)
	defer cancel()
	cmd := cli.command(ctx, "auth", "status", "--json")
	out, err := cmd.StdoutPipe()
	if err != nil {
		c.Issue = failure(ctx, err)
		return c
	}
	if err = cmd.Start(); err != nil {
		out.Close()
		c.Issue = failure(ctx, err)
		return c
	}
	stop := context.AfterFunc(ctx, func() { _ = out.Close() })
	defer stop()
	var status struct {
		LoggedIn         *bool  `json:"loggedIn"`
		AuthMethod       string `json:"authMethod"`
		SubscriptionType string `json:"subscriptionType"`
	}
	decErr := json.NewDecoder(io.LimitReader(out, 64<<10)).Decode(&status)
	_ = out.Close()
	runErr := cmd.Wait()
	if decErr != nil || status.LoggedIn == nil {
		c.Issue = failure(ctx, errProtocol)
		return c
	}
	// Claude returns exit 1 when signed out, together with a JSON status.
	if runErr != nil && (*status.LoggedIn || cmd.ProcessState.ExitCode() != 1) {
		c.Issue = failure(ctx, runErr)
		return c
	}
	if !*status.LoggedIn {
		c.State = "signedOut"
		return c
	}
	c.State = "configured"
	c.Auth = identifier(status.AuthMethod)
	if c.Auth == "claude.ai" || c.Auth == "oauth_token" {
		c.State = "signedIn"
		c.Plan = identifier(status.SubscriptionType)
	}
	return c
}

type executable struct {
	file   string
	script string
}

func (cli executable) command(ctx context.Context, args ...string) *exec.Cmd {
	if cli.script != "" {
		args = append([]string{cli.script}, args...)
	}
	cmd := exec.CommandContext(ctx, cli.file, args...)
	cmd.WaitDelay = time.Second
	// Do not inherit the project working directory. Only fixed commands and
	// arguments declared here are accepted, never executable names from the UI.
	if home, err := os.UserHomeDir(); err == nil {
		cmd.Dir = home
	}
	if runtime.GOOS != "windows" {
		// GUI launches on macOS may miss Node/Homebrew paths needed by npm shebangs.
		dirs := []string{filepath.Dir(cli.file), "/opt/homebrew/bin", "/usr/local/bin", "/usr/bin", "/bin"}
		for _, p := range filepath.SplitList(os.Getenv("PATH")) {
			if filepath.IsAbs(p) && !slices.Contains(dirs, p) {
				dirs = append(dirs, p)
			}
		}
		cmd.Env = append(cmd.Environ(), "PATH="+strings.Join(dirs, string(os.PathListSeparator)))
	}
	prepareCLI(cmd)
	return cmd
}

func locate(id string) (executable, bool) {
	if !slices.Contains([]string{"codex", "claude", "gemini", "ollama"}, id) {
		return executable{}, false
	}
	home, _ := os.UserHomeDir()
	name := id
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	var dirs []string
	if home != "" {
		dirs = append(dirs, filepath.Join(home, ".local", "bin"), filepath.Join(home, ".local", "share", "nodejs", "current", "bin"), filepath.Join(home, ".volta", "bin"), filepath.Join(home, ".npm-global", "bin"))
		if id == "codex" {
			dirs = append(dirs, filepath.Join(home, ".codex", "packages", "standalone", "current", "bin"))
		}
	}
	switch runtime.GOOS {
	case "darwin":
		dirs = append(dirs, "/opt/homebrew/bin", "/usr/local/bin", "/opt/local/bin", "/usr/bin")
		if id == "codex" {
			dirs = append(dirs, "/Applications/Codex.app/Contents/Resources")
		}
		if id == "ollama" {
			dirs = append(dirs, "/Applications/Ollama.app/Contents/Resources")
		}
	case "windows":
		if local := os.Getenv("LOCALAPPDATA"); local != "" {
			dirs = append(dirs, filepath.Join(local, "Programs", "Ollama"), filepath.Join(local, "Microsoft", "WinGet", "Links"))
		}
		if program := os.Getenv("ProgramFiles"); program != "" {
			dirs = append(dirs, filepath.Join(program, "nodejs"))
		}
	default:
		dirs = append(dirs, "/usr/local/bin", "/usr/bin", "/snap/bin")
	}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if filepath.IsAbs(dir) && !slices.Contains(dirs, dir) {
			dirs = append(dirs, dir)
		}
	}
	for _, dir := range dirs {
		p := filepath.Join(dir, name)
		if !filepath.IsAbs(p) {
			continue
		}
		if path, err := exec.LookPath(p); err == nil {
			return executable{file: path}, true
		}
	}
	// npm's Windows launchers are shell scripts. Resolve the distribution's
	// fixed JS entrypoint and use node.exe directly instead of running cmd.exe.
	if runtime.GOOS == "windows" {
		entry := map[string]string{"codex": "@openai/codex/bin/codex.js", "claude": "@anthropic-ai/claude-code/cli.js", "gemini": "@google/gemini-cli/dist/index.js"}[id]
		if entry == "" {
			return executable{}, false
		}
		if appData := os.Getenv("APPDATA"); appData != "" {
			dirs = append(dirs, filepath.Join(appData, "npm"))
		}
		var node string
		for _, dir := range dirs {
			if p := filepath.Join(dir, "node.exe"); filepath.IsAbs(p) {
				if resolved, err := exec.LookPath(p); err == nil {
					node = resolved
					break
				}
			}
		}
		if node != "" {
			for _, dir := range dirs {
				p := filepath.Join(dir, "node_modules", filepath.FromSlash(entry))
				if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() && filepath.IsAbs(p) {
					return executable{file: node, script: p}, true
				}
			}
		}
	}
	return executable{}, false
}
