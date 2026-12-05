package filetools

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/daemonx666/omnikit/internal/jobs"
	"github.com/daemonx666/omnikit/internal/outpath"
)

func write(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func runTool(t *testing.T, tool jobs.Tool, opts string, inputs ...string) (jobs.Result, error) {
	t.Helper()
	task := &jobs.Task{Input: inputs[0], Inputs: inputs, Options: []byte(opts), Out: outpath.Policy{}}
	return tool.Run(context.Background(), task)
}
