package calendar

import (
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/daemonx666/omnikit/internal/workbench"
)

func TestParseRecurrenceAndExceptions(t *testing.T) {
	raw := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Test//EN\r\nBEGIN:VEVENT\r\nUID:one\r\nDTSTAMP:20260101T000000Z\r\nDTSTART:20260101T100000Z\r\nDTEND:20260101T110000Z\r\nSUMMARY:Hello\\, world\r\nRRULE:FREQ=DAILY;COUNT=3\r\nEXDATE:20260102T100000Z\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).UnixMilli()
	to := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC).UnixMilli()
	got, err := (&Service{}).Parse(raw, from, to)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Events) != 2 || got.Events[0].Title != "Hello, world" {
		t.Fatalf("events: %+v warnings: %v", got.Events, got.Warnings)
	}
}
func TestUnsupportedRecurrenceIsReported(t *testing.T) {
	raw := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Test//EN\r\nBEGIN:VEVENT\r\nUID:one\r\nDTSTART:20260101T100000Z\r\nRRULE:FREQ=MONTHLY;BYDAY=1MO\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	got, err := (&Service{}).Parse(raw, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).UnixMilli(), time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC).UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Events) != 0 || len(got.Warnings) == 0 {
		t.Fatalf("unexpected %+v", got)
	}
}
func TestExportEscapesText(t *testing.T) {
	s := &Service{}
	raw, err := s.Export([]Event{{UID: "a", Title: "hello, world", Body: "a\nb", Start: 1767261600000, End: 1767265200000}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(raw, `hello\, world`) || !strings.Contains(raw, `a\nb`) {
		t.Fatalf("missing escaping: %s", raw)
	}
}
func TestPublicIP(t *testing.T) {
	for _, s := range []string{"127.0.0.1", "10.1.2.3", "169.254.169.254", "::1", "fc00::1", "100.64.0.1", "::ffff:192.168.1.2"} {
		if publicIP(netip.MustParseAddr(s).Unmap()) {
			t.Errorf("accepted %s", s)
		}
	}
	if !publicIP(netip.MustParseAddr("8.8.8.8")) {
		t.Error("rejected public address")
	}
}

func TestSingleEventMoveAndInstantImport(t *testing.T) {
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	raw := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Test//EN\r\nBEGIN:VEVENT\r\nUID:single\r\nDTSTART:20260101T100000Z\r\nSUMMARY:Meeting\r\nEND:VEVENT\r\nBEGIN:VEVENT\r\nUID:party\r\nDTSTART;VALUE=DATE:20260102\r\nSUMMARY:All day\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	svc := New()
	parse := func(input string) Result {
		t.Helper()
		r, err := svc.Parse(input, base.UnixMilli(), base.AddDate(0, 0, 5).UnixMilli())
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	original := parse(raw)
	moved := parse(strings.Replace(raw, "T100000Z", "T150000Z", 1))
	if len(original.Events) != 2 || len(moved.Events) != 2 {
		t.Fatal(original, moved)
	}
	point := original.Events[0]
	if point.Start != point.End || point.UID != moved.Events[0].UID || point.Start == moved.Events[0].Start {
		t.Fatal("moving a one-off meeting must preserve its identity")
	}
	if !original.Events[1].AllDay || original.Events[1].End <= original.Events[1].Start {
		t.Fatal("all-day missing end")
	}
	db := workbench.New(workbench.Deps{DataDir: t.TempDir()})
	defer db.Close()
	var batch []workbench.Entry
	for _, e := range original.Events {
		batch = append(batch, workbench.Entry{Kind: "event", Title: e.Title, DueAt: e.Start, Data: map[string]any{"calendarNamespace": "local-import", "calendarUID": e.UID, "endAt": e.End, "allDay": e.AllDay}})
	}
	if rows, err := db.Save(batch); err != nil || len(rows) != 2 {
		t.Fatalf("batch: %v %v", rows, err)
	}
	if _, err := db.Save([]workbench.Entry{{Kind: "event", Title: "manual", DueAt: point.Start, Data: map[string]any{"endAt": point.Start}}}); err == nil {
		t.Fatal("manual event must still have a duration")
	}
	text, err := svc.Export([]Event{point})
	if err != nil || strings.Contains(text, "DTEND") {
		t.Fatal("point event gained an end", err)
	}
	if r := parse(text); len(r.Events) != 1 || r.Events[0] != point {
		t.Fatal("round trip", r)
	}
	broken := parse(strings.Replace(raw, "SUMMARY:Meeting", "DTEND:not-a-time\r\nSUMMARY:Meeting", 1))
	if len(broken.Events) != 1 || len(broken.Warnings) != 1 {
		t.Fatalf("invalid end: %+v", broken)
	}
}
