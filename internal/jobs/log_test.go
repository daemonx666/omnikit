package jobs

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/daemonx666/omnikit/internal/outpath"
)

// The log names the tool and the file type and size, never the file name or path.
func TestJobLogHasNoFileNames(t *testing.T) {
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	defer slog.SetDefault(old)

	dir := t.TempDir()
	in := filepath.Join(dir, "合同-张三.png")
	os.WriteFile(in, make([]byte, 321), 0o644)

	reg := NewRegistry()
	reg.Add(Tool{ID: "test.ok", Run: func(ctx context.Context, t *Task) (Result, error) { return Result{}, nil }})
	reg.Add(Tool{ID: "test.fail", Run: func(ctx context.Context, t *Task) (Result, error) {
		return Result{}, errors.New("open " + t.Input + ": permission denied")
	}})
	reg.Add(Tool{ID: "test.panic", Run: func(ctx context.Context, t *Task) (Result, error) { panic("bad " + t.Input) }})

	done := make(chan Update, 16)
	q := NewQueue(reg, func(u Update) {
		if u.Status == Done || u.Status == Failed {
			done <- u
		}
	}, func() outpath.Policy { return outpath.Policy{} })
	for _, id := range []string{"test.ok", "test.fail", "test.panic"} {
		if _, err := q.Start(Request{ToolID: id, Files: []string{in}}); err != nil {
			t.Fatal(err)
		}
		<-done
	}

	out := buf.String()
	for _, bad := range []string{"合同", "张三", dir} {
		if strings.Contains(out, bad) {
			t.Fatalf("log contains %q:\n%s", bad, out)
		}
	}
	for _, want := range []string{"tool=test.ok", "tool=test.fail", "job panicked", "file.ext=.png", "file.size=321", "<file.png>"} {
		if !strings.Contains(out, want) {
			t.Fatalf("log lacks %q:\n%s", want, out)
		}
	}
}
