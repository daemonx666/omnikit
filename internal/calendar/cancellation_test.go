package calendar

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

func cancellationComponent(lines ...string) string {
	return "BEGIN:VEVENT\r\n" + strings.Join(lines, "\r\n") + "\r\nEND:VEVENT\r\n"
}

func cancellationDocument(method string, events ...string) string {
	header := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//OmniKit Cancellation Tests//EN\r\n"
	if method != "" {
		header += "METHOD:" + method + "\r\n"
	}
	return header + strings.Join(events, "") + "END:VCALENDAR\r\n"
}

func parseCancellationDocument(t *testing.T, raw string) Result {
	t.Helper()
	from := time.Date(2025, 12, 31, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	result, err := New().Parse(raw, from.UnixMilli(), to.UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestCalendarCancelledEventsAreNotImported(t *testing.T) {
	for _, status := range []string{"CANCELLED", "cancelled"} {
		t.Run(status, func(t *testing.T) {
			cancelled := cancellationComponent("UID:cancelled", "DTSTART:20260101T100000Z", "STATUS:"+status, "SUMMARY:Do not import")
			active := cancellationComponent("UID:active", "DTSTART:20260101T110000Z", "STATUS:CONFIRMED", "SUMMARY:Keep")
			result := parseCancellationDocument(t, cancellationDocument("PUBLISH", cancelled, active))
			if len(result.Events) != 1 || result.Events[0].UID != "active" || len(result.Warnings) == 0 {
				t.Fatalf("cancelled event leaked into import: %+v", result)
			}
		})
	}
	withoutStart := cancellationComponent("UID:cancelled", "STATUS:CANCELLED")
	result := parseCancellationDocument(t, cancellationDocument("", withoutStart))
	if len(result.Events) != 0 || !strings.Contains(strings.Join(result.Warnings, "\n"), "cancelled event ignored") {
		t.Fatalf("cancellation without DTSTART was not recognized: %+v", result)
	}
}

func TestCalendarMethodCancelNeverImportsDeletionMessages(t *testing.T) {
	for _, method := range []string{"CANCEL", "cancel"} {
		t.Run(method, func(t *testing.T) {
			// A METHOD:CANCEL message need not repeat STATUS:CANCELLED.
			event := cancellationComponent("UID:existing", "DTSTART:20260101T100000Z", "STATUS:CONFIRMED")
			result := parseCancellationDocument(t, cancellationDocument(method, event))
			if len(result.Events) != 0 || !strings.Contains(strings.Join(result.Warnings, "\n"), "METHOD:CANCEL") {
				t.Fatalf("cancellation message became a new event: %+v", result)
			}
			if !strings.Contains(strings.Join(result.Warnings, "\n"), "existing events are unchanged") {
				t.Fatal("cancellation message must not instruct removal of saved events")
			}
		})
	}
}

func TestCalendarCancelledMasterWinsOverStaleActiveCopy(t *testing.T) {
	master := cancellationComponent("UID:series", "DTSTART:20260101T100000Z", "RRULE:FREQ=DAILY;COUNT=3")
	cancelled := cancellationComponent("UID:series", "STATUS:CANCELLED")
	unrelated := cancellationComponent("UID:unrelated", "DTSTART:20260105T100000Z")
	for _, pair := range [][]string{{master, cancelled}, {cancelled, master}} {
		result := parseCancellationDocument(t, cancellationDocument("", pair[0], unrelated, pair[1]))
		if len(result.Events) != 1 || result.Events[0].UID != "unrelated" {
			t.Fatalf("whole-series cancellation leaked stale events: %+v", result)
		}
	}
}

func TestCalendarCancelledOccurrenceOnlyExcludesRecurrenceID(t *testing.T) {
	master := cancellationComponent("UID:series", "DTSTART:20260101T100000Z", "DTEND:20260101T110000Z", "RRULE:FREQ=DAILY;COUNT=4", "SUMMARY:Daily meeting")
	cancelled := cancellationComponent(
		"UID:series", "RECURRENCE-ID:20260102T100000Z", "STATUS:CANCELLED",
		"DTSTART:20260104T100000Z", "SUMMARY:Cancellation payload is not an occurrence",
	)
	for _, order := range []string{"before", "after"} {
		t.Run(order, func(t *testing.T) {
			components := []string{master, cancelled, cancelled}
			if order == "before" {
				components = []string{cancelled, cancelled, master}
			}
			raw := cancellationDocument("", components...)
			result := parseCancellationDocument(t, raw)
			if len(result.Events) != 3 {
				t.Fatalf("single cancellation removed the whole series or was imported twice: %+v", result)
			}
			wantDays := []int{1, 3, 4}
			seen := make(map[string]bool)
			for i, event := range result.Events {
				date := time.UnixMilli(event.Start).UTC()
				wantUID := fmt.Sprintf("series/%d", event.Start)
				if date.Day() != wantDays[i] || event.UID != wantUID || event.Title != "Daily meeting" || seen[event.UID] {
					t.Fatalf("wrong or duplicate occurrence: %+v", event)
				}
				seen[event.UID] = true
			}
			if again := parseCancellationDocument(t, raw); !reflect.DeepEqual(again, result) {
				t.Fatal("repeated parse changed occurrence identities or cancellation results")
			}
		})
	}
}

func TestCalendarCancelledAllDayAndZonedOccurrences(t *testing.T) {
	t.Run("all day", func(t *testing.T) {
		master := cancellationComponent("UID:days", "DTSTART;VALUE=DATE:20260101", "DTEND;VALUE=DATE:20260102", "RRULE:FREQ=DAILY;COUNT=3")
		cancelled := cancellationComponent("UID:days", "RECURRENCE-ID;VALUE=DATE:20260102", "STATUS:CANCELLED")
		result := parseCancellationDocument(t, cancellationDocument("", master, cancelled))
		if len(result.Events) != 2 {
			t.Fatalf("all-day cancellation: %+v", result)
		}
		for i, day := range []int{1, 3} {
			event := result.Events[i]
			if !event.AllDay || time.UnixMilli(event.Start).In(time.Local).Day() != day || event.End <= event.Start {
				t.Fatalf("wrong all-day occurrence: %+v", event)
			}
		}
	})
	t.Run("TZID occurrence", func(t *testing.T) {
		master := cancellationComponent("UID:zoned", "DTSTART:20260101T100000Z", "RRULE:FREQ=DAILY;COUNT=3")
		cancelled := cancellationComponent("UID:zoned", "RECURRENCE-ID;TZID=UTC:20260102T100000", "STATUS:CANCELLED")
		result := parseCancellationDocument(t, cancellationDocument("", master, cancelled))
		if len(result.Events) != 2 || time.UnixMilli(result.Events[0].Start).UTC().Day() != 1 || time.UnixMilli(result.Events[1].Start).UTC().Day() != 3 {
			t.Fatalf("TZID recurrence ID was not matched by instant: %+v", result)
		}
	})
}

func TestCalendarCancellationAndExdateDoNotDuplicateOrOverexclude(t *testing.T) {
	master := cancellationComponent("UID:series", "DTSTART:20260101T100000Z", "RRULE:FREQ=DAILY;COUNT=3", "EXDATE:20260102T100000Z")
	cancelled := cancellationComponent("UID:series", "RECURRENCE-ID:20260102T100000Z", "STATUS:CANCELLED")
	result := parseCancellationDocument(t, cancellationDocument("", master, cancelled, master, cancelled))
	if len(result.Events) != 2 || result.Events[0].UID == result.Events[1].UID {
		t.Fatalf("repeated components duplicated/removed valid occurrences: %+v", result)
	}
	if time.UnixMilli(result.Events[0].Start).UTC().Day() != 1 || time.UnixMilli(result.Events[1].Start).UTC().Day() != 3 {
		t.Fatalf("wrong remaining occurrence dates: %+v", result.Events)
	}
}

func TestCalendarUnsupportedCancellationExceptionsAreReported(t *testing.T) {
	master := cancellationComponent("UID:series", "DTSTART:20260101T100000Z", "RRULE:FREQ=DAILY;COUNT=3")
	unrelated := cancellationComponent("UID:unrelated", "DTSTART:20260105T100000Z")
	for _, tc := range []struct {
		name, recurrence, warning string
	}{
		{"range", "RECURRENCE-ID;RANGE=THISANDFUTURE:20260102T100000Z", "unsupported cancellation range"},
		{"invalid date", "RECURRENCE-ID:not-a-time", "invalid cancellation recurrence ID"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cancelled := cancellationComponent("UID:series", tc.recurrence, "STATUS:CANCELLED")
			result := parseCancellationDocument(t, cancellationDocument("", master, cancelled, unrelated))
			if len(result.Events) != 1 || result.Events[0].UID != "unrelated" || !strings.Contains(strings.Join(result.Warnings, "\n"), tc.warning) {
				t.Fatalf("unsupported cancellation was guessed or not reported: %+v", result)
			}
		})
	}
}

func TestCalendarNonCancelledOverridesRemainExplicitlyUnsupported(t *testing.T) {
	master := cancellationComponent("UID:series", "DTSTART:20260101T100000Z", "RRULE:FREQ=DAILY;COUNT=3")
	override := cancellationComponent("UID:series", "RECURRENCE-ID:20260102T100000Z", "DTSTART:20260102T120000Z", "STATUS:CONFIRMED")
	result := parseCancellationDocument(t, cancellationDocument("", master, override))
	if len(result.Events) != 0 || !strings.Contains(strings.Join(result.Warnings, "\n"), "recurrence exceptions are unsupported") {
		t.Fatalf("existing unsupported override behavior changed: %+v", result)
	}
}
