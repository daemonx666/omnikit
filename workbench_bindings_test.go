package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/daemonx666/omnikit/internal/appsvc"
	"github.com/daemonx666/omnikit/internal/automation"
	"github.com/daemonx666/omnikit/internal/calendar"
	"github.com/daemonx666/omnikit/internal/filesvc"
	"github.com/daemonx666/omnikit/internal/insights"
	"github.com/daemonx666/omnikit/internal/localai"
	"github.com/daemonx666/omnikit/internal/portability"
	"github.com/daemonx666/omnikit/internal/settings"
	"github.com/daemonx666/omnikit/internal/tools/officetools"
	"github.com/daemonx666/omnikit/internal/workbench"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// Exercise the JSON boundary used by Call.ByName. Do not start a window,
// register shortcuts, read account state, or access the real settings store.
func TestWorkbenchBindings(t *testing.T) {
	dir := t.TempDir()
	ws := workbench.New(workbench.Deps{DataDir: dir})
	defer ws.Close()
	flows, err := automation.New(automation.Deps{DataDir: dir, Brief: ws.Brief, Capture: ws.Capture, Notify: ws.Notify})
	if err != nil {
		t.Fatal(err)
	}
	defer flows.Close()
	_ = application.New(application.Options{})
	b := application.NewBindings(nil, nil)
	for _, svc := range []application.Service{
		application.NewService(appsvc.New(settings.NewStore(filepath.Join(dir, "settings.json")))),
		application.NewService(officetools.New(officetools.Deps{})),
		application.NewService(filesvc.New()),
		application.NewService(ws), application.NewService(calendar.New()),
		application.NewService(flows), application.NewService(insights.NewService()),
		application.NewService(localai.New()), application.NewService(portability.NewService()),
	} {
		if err := b.Add(svc); err != nil {
			t.Fatal(err)
		}
	}
	lookup := func(name string) *application.BoundMethod {
		t.Helper()
		service, method, ok := strings.Cut(name, ".")
		if !ok {
			t.Fatal(name)
		}
		result := b.Get(&application.CallOptions{MethodName: "github.com/daemonx666/omnikit/internal/" + service + ".Service." + method})
		if result == nil {
			t.Fatalf("missing binding %s", name)
		}
		return result
	}
	for _, name := range strings.Fields(
		"workbench.Merge workbench.Document workbench.Summary workbench.Authorization workbench.NextHabit " +
			"localai.Refresh localai.Chat localai.CancelChat localai.MCPCall localai.MCPList calendar.Fetch " +
			"automation.Save automation.SetEnabled automation.History automation.Run automation.RunShortcut automation.Retry " +
			"insights.Feed insights.Cities insights.Weather insights.Quote insights.ArticleText insights.System " +
			"portability.ExportSnapshot portability.ListSnapshots portability.ReadSnapshot portability.WriteSnapshot portability.SelectFolder") {
		lookup(name)
	}
	invoke := func(name string, args ...any) (any, error) {
		t.Helper()
		params := make([]json.RawMessage, 0, len(args))
		for _, item := range args {
			serialized, err := json.Marshal(item)
			if err != nil {
				t.Fatal(err)
			}
			params = append(params, serialized)
		}
		return lookup(name).Call(t.Context(), params)
	}
	call := func(name string, args ...any) any {
		t.Helper()
		result, err := invoke(name, args...)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		// Read results as a JSON consumer to catch renamed or omitted fields.
		data, err := json.Marshal(result)
		if err != nil {
			t.Fatal(err)
		}
		var wire any
		if err = json.Unmarshal(data, &wire); err != nil {
			t.Fatal(err)
		}
		return wire
	}
	left, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	right, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(left, "config.env"), []byte("STATE=off"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(right, "config.env"), []byte("STATE=on!"), 0600); err != nil {
		t.Fatal(err)
	}
	dirResult := call("filesvc.CompareFolders", left, right, true).(map[string]any)
	diffRows := dirResult["rows"].([]any)
	if len(diffRows) != 1 || diffRows[0].(map[string]any)["status"] != "changed" || diffRows[0].(map[string]any)["path"] != "config.env" || dirResult["bytesRead"] != float64(18) {
		t.Fatalf("folder comparison returned unexpected metadata: %v", dirResult)
	}
	lookup("tools/officetools.ComparisonSheet")
	const payload = "OmniKit · QR · 本地往返"
	if decoded := call("tools/officetools.QRText", call("tools/officetools.QRPNG", payload, 512, "M")); decoded != payload {
		t.Fatalf("QR round trip = %q", decoded)
	}
	if call("appsvc.GetSettings").(map[string]any)["language"] == nil {
		t.Fatal("missing language")
	}
	if call("localai.LocalTool", "trim", "  本地  ") != "本地" {
		t.Fatal("local tool failed")
	}
	if _, err := invoke("automation.List"); err != nil {
		t.Fatal(err)
	}
	saved := call("workbench.Save", []map[string]any{
		{"kind": "task", "title": "处理工作台反馈", "data": map[string]any{"subtasks": []any{map[string]any{"title": "复核", "done": false}}}},
		{"kind": "note", "title": "知识评分", "body": "间隔复习", "data": map[string]any{"mode": "fsrs", "remind": true}},
	}).([]any)
	if len(saved) != 2 || len(call("workbench.List").([]any)) != 2 {
		t.Fatal("incomplete batch")
	}
	if found := call("workbench.Search", "工作台").([]any); len(found) != 1 || found[0].(map[string]any)["kind"] != "task" {
		t.Fatal("search mismatch")
	}
	task := saved[0].(map[string]any)
	task["done"] = true
	call("workbench.Save", []any{task})
	if _, err := invoke("workbench.Save", []any{task}); err == nil || !strings.Contains(err.Error(), "WORKSPACE_CONFLICT") {
		t.Fatalf("stale write: %v", err)
	}
	checked := call("workbench.ByIDs", []any{task["id"]}).([]any)[0].(map[string]any)
	if checked["done"] != true || checked["updatedAt"].(float64) <= task["updatedAt"].(float64) {
		t.Fatal("version not advanced")
	}
	note := saved[1].(map[string]any)
	reviewed := call("workbench.Review", note["id"], note["updatedAt"], 3).(map[string]any)
	if reviewed["dueAt"].(float64) <= note["updatedAt"].(float64) || reviewed["nextAt"] != reviewed["dueAt"] || reviewed["data"].(map[string]any)["fsrs"] == nil {
		t.Fatal("review state missing")
	}
	now := time.Now().Truncate(time.Second).UnixMilli()
	ics := call("calendar.Export", []map[string]any{{"title": "工作回顾", "uid": "test-event", "start": now, "end": now + 3600000}}).(string)
	parsed := call("calendar.Parse", ics, now-1000, now+7200000).(map[string]any)
	events := parsed["events"].([]any)
	if len(events) != 1 || events[0].(map[string]any)["title"] != "工作回顾" {
		t.Fatal("calendar did not round-trip")
	}
}
