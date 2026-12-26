package workbench

import (
	"encoding/json"
	"github.com/daemonx666/omnikit/internal/automation"
	"strings"
	"testing"
	"time"
)

func TestCrossWindowDeltas(t *testing.T) {
	s := fixture(t)
	var changes []map[string]int64
	s.deps.Emit = func(name string, payload any) {
		if name == "workbench:changed" {
			changes = append(changes, payload.(map[string]int64))
		}
	}
	now := time.Now().UnixMilli()
	entry := add(t, s, Entry{Kind: "task", Title: "提醒测试", DueAt: now, NextAt: now})
	if len(changes) != 1 || changes[0][entry.ID] != entry.UpdatedAt {
		t.Fatal(changes)
	}
	if err := s.dispatch(time.Now()); err != nil {
		t.Fatal(err)
	}
	if len(changes) != 2 || len(changes[1]) != 2 || changes[1][entry.ID] <= entry.UpdatedAt {
		t.Fatal(changes)
	}
	bytes, _ := json.Marshal(changes)
	if strings.Contains(string(bytes), entry.Title) {
		t.Fatal("private content in version event")
	}
	result, err := s.ByIDs([]string{entry.ID})
	if err != nil || len(result) != 1 || result[0].NextAt != 0 || result[0].UpdatedAt != changes[1][entry.ID] {
		t.Fatalf("deltas %v %v", result, err)
	}
	if _, err = s.ByIDs([]string{"../bad"}); err == nil {
		t.Error("invalid id")
	}
}
func TestBriefWorkflowToInbox(t *testing.T) {
	s := fixture(t)
	add(t, s, Entry{Kind: "task", Title: "校对发布说明", DueAt: time.Now().UnixMilli()})
	ready := make(chan struct{}, 1)
	machine, err := automation.New(automation.Deps{DataDir: t.TempDir(), Brief: s.Brief, Capture: s.Capture, Notify: s.Notify, Emit: func(name string, _ any) {
		if name == "automation:update" {
			select {
			case ready <- struct{}{}:
			default:
			}
		}
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer machine.Close()
	workflow, err := machine.Save(automation.Workflow{Name: "今日摘要", Trigger: "manual", Enabled: true, Steps: []automation.Step{
		{Type: "brief", Value: "day"}, {Type: "inbox", Title: "本地简报"}, {Type: "notify", Title: "简报已生成"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = machine.Run(workflow.ID); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ready:
	case <-time.After(5 * time.Second):
		t.Fatal("no workflow completion")
	}
	runs := machine.History(workflow.ID)
	if len(runs) != 1 || runs[0].Status != "done" {
		t.Fatal(runs)
	}
	rows, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	var captured, notified bool
	for _, r := range rows {
		if r.Kind == "inbox" && strings.Contains(r.Body, "校对发布说明") {
			captured = true
		}
		if r.Kind == "notice" && r.Title == "简报已生成" {
			notified = true
		}
	}
	if !captured || !notified {
		t.Fatal("missing digest or notification", rows)
	}
}
