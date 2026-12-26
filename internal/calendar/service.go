package calendar

import (
	"errors"
	"fmt"
	"strings"
	"time"

	ical "github.com/arran4/golang-ical"
)

const maxSize = 4 << 20

type Event struct {
	UID    string `json:"uid"`
	Title  string `json:"title"`
	Body   string `json:"body"`
	Start  int64  `json:"start"`
	End    int64  `json:"end"`
	AllDay bool   `json:"allDay"`
}
type Result struct {
	Events   []Event  `json:"events"`
	Warnings []string `json:"warnings"`
}
type Service struct{}

func New() *Service { return &Service{} }
func prop(e *ical.VEvent, key ical.ComponentProperty) string {
	if p := e.GetProperty(key); p != nil {
		return p.Value
	}
	return ""
}

// Parse expands supported simple daily and weekly recurrence into a bounded window.
// Unsupported recurrence is explicitly reported, never silently treated as one event.
func (s *Service) Parse(raw string, from, to int64) (Result, error) {
	out := Result{Events: []Event{}, Warnings: []string{}}
	if len(raw) > maxSize || from >= to || to-from > int64(5*366*24*time.Hour/time.Millisecond) {
		return out, errors.New("invalid calendar or date range")
	}
	cal, err := ical.ParseCalendar(strings.NewReader(raw))
	if err != nil {
		return out, err
	}
	events := cal.Events()
	if len(events) > 10000 {
		return out, errors.New("too many events")
	}
	// This parser only returns importable events. Cancellation messages are
	// not deletion instructions: refresh must never remove existing history.
	if method := cal.GetProperty(ical.PropertyMethod); method != nil && strings.EqualFold(strings.TrimSpace(method.Value), "CANCEL") {
		out.Warnings = append(out.Warnings, "METHOD:CANCEL ignored; existing events are unchanged")
		return out, nil
	}
	iterations := 0
	exceptions := make(map[string]bool)
	cancelledSeries := make(map[string]bool)
	cancelledOccurrences := make(map[string]map[int64]bool)
	cancelled := func(e *ical.VEvent) bool {
		return strings.EqualFold(strings.TrimSpace(prop(e, ical.ComponentPropertyStatus)), "CANCELLED")
	}
	for _, e := range events {
		uid := prop(e, ical.ComponentProperty("UID"))
		if uid == "" || len(uid) > 8192 {
			continue
		}
		recurrence := e.GetProperty(ical.ComponentPropertyRecurrenceId)
		if !cancelled(e) {
			if recurrence != nil {
				exceptions[uid] = true
			}
			continue
		}
		if recurrence == nil {
			cancelledSeries[uid] = true
			continue
		}
		// RANGE cancellation affects more than a single occurrence. Do not
		// guess which dates remain importable when that extension is present.
		unsupportedRange := false
		for name, values := range recurrence.ICalParameters {
			if strings.EqualFold(name, "RANGE") {
				for _, value := range values {
					unsupportedRange = unsupportedRange || strings.TrimSpace(value) != ""
				}
			}
		}
		if unsupportedRange || len(e.GetProperties(ical.ComponentPropertyRecurrenceId)) != 1 {
			exceptions[uid] = true
			out.Warnings = append(out.Warnings, uid+": unsupported cancellation range; series not imported")
			continue
		}
		occurrence, err := e.GetRecurrenceID()
		if err != nil {
			exceptions[uid] = true
			out.Warnings = append(out.Warnings, uid+": invalid cancellation recurrence ID; series not imported")
			continue
		}
		if cancelledOccurrences[uid] == nil {
			cancelledOccurrences[uid] = make(map[int64]bool)
		}
		cancelledOccurrences[uid][occurrence.UnixMilli()] = true
	}
	seen := make(map[string]bool)
	duplicateWarnings := make(map[string]bool)
	for _, e := range events {
		uid := prop(e, ical.ComponentProperty("UID"))
		title := strings.TrimSpace(prop(e, ical.ComponentPropertySummary))
		if len(title) > 2000 || len(uid) > 8192 {
			out.Warnings = append(out.Warnings, "event title or UID too long")
			continue
		}
		if uid == "" {
			out.Warnings = append(out.Warnings, "event missing UID")
			continue
		}
		if cancelled(e) || cancelledSeries[uid] {
			out.Warnings = append(out.Warnings, uid+": cancelled event ignored; existing events are unchanged")
			continue
		}
		if exceptions[uid] || e.GetProperty(ical.ComponentPropertyRecurrenceId) != nil || e.GetProperty(ical.ComponentPropertyRdate) != nil || e.GetProperty(ical.ComponentPropertyExrule) != nil || len(e.GetProperties(ical.ComponentPropertyRrule)) > 1 {
			out.Warnings = append(out.Warnings, uid+": recurrence exceptions are unsupported")
			continue
		}
		start, err := e.GetStartAt()
		if err != nil {
			out.Warnings = append(out.Warnings, uid+": invalid start")
			continue
		}
		p := e.GetProperty(ical.ComponentPropertyDtStart)
		allDay := p != nil && len(p.Value) == 8
		if e.GetProperty(ical.ComponentPropertyDtEnd) == nil && e.GetProperty(ical.ComponentProperty("DURATION")) != nil {
			out.Warnings = append(out.Warnings, uid+": duration is unsupported")
			continue
		}
		end, err := e.GetEndAt()
		if err != nil {
			if e.GetProperty(ical.ComponentPropertyDtEnd) != nil {
				out.Warnings = append(out.Warnings, uid+": invalid end")
				continue
			}
			if allDay {
				end = start.AddDate(0, 0, 1)
			} else {
				end = start
			}
		}
		if end.Before(start) || (allDay && end.Equal(start)) {
			out.Warnings = append(out.Warnings, uid+": invalid end")
			continue
		}
		interval, count, unit := 1, 1, ""
		var until time.Time
		if rawRule := prop(e, ical.ComponentPropertyRrule); rawRule != "" {
			if ical.CheckRecurrenceRuleSupport(rawRule) != nil {
				out.Warnings = append(out.Warnings, uid+": unsupported recurrence")
				continue
			}
			rule, err := ical.ParseRecurrenceRule(rawRule)
			if err != nil || (rule.Freq != ical.FrequencyDaily && rule.Freq != ical.FrequencyWeekly) || len(rule.ByDay)+len(rule.ByMonthDay)+len(rule.ByMonth)+len(rule.BySetPos)+len(rule.ByHour)+len(rule.ByMinute)+len(rule.BySecond)+len(rule.ByYearDay)+len(rule.ByWeekNo) > 0 {
				out.Warnings = append(out.Warnings, uid+": unsupported recurrence")
				continue
			}
			unit = string(rule.Freq)
			interval = max(1, rule.Interval)
			count = rule.Count
			until = rule.Until
			if rule.UntilDateOnly {
				until = until.AddDate(0, 0, 1).Add(-time.Nanosecond)
			}
		}
		excluded, err := e.GetExDates()
		if err != nil {
			out.Warnings = append(out.Warnings, uid+": invalid exclusions")
			continue
		}
		for i := 0; i < 100000; i++ {
			iterations++
			if iterations > 200000 {
				return Result{}, errors.New("calendar recurrence limit exceeded")
			}
			if count > 0 && i >= count {
				break
			}
			current := start
			if unit == "DAILY" {
				current = start.AddDate(0, 0, i*interval)
			} else if unit == "WEEKLY" {
				current = start.AddDate(0, 0, i*interval*7)
			}
			if !until.IsZero() && current.After(until) {
				break
			}
			if current.UnixMilli() >= to {
				break
			}
			skip := cancelledOccurrences[uid][current.UnixMilli()]
			for _, ex := range excluded {
				if ex.Equal(current) {
					skip = true
					break
				}
			}
			shiftedEnd := current.Add(end.Sub(start))
			if allDay {
				days := int(time.Date(end.Year(), end.Month(), end.Day(), 0, 0, 0, 0, time.UTC).Sub(time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, time.UTC)).Hours() / 24)
				shiftedEnd = current.AddDate(0, 0, days)
			}
			if !skip && shiftedEnd.UnixMilli() >= from {
				// A rescheduled one-off event has the same UID. Expanded series
				// need an occurrence key so separate dates cannot overwrite each other.
				key := uid
				if unit != "" {
					key = fmt.Sprintf("%s/%d", uid, current.UnixMilli())
				}
				if !seen[key] {
					seen[key] = true
					out.Events = append(out.Events, Event{UID: key, Title: title, Body: prop(e, ical.ComponentPropertyDescription), Start: current.UnixMilli(), End: shiftedEnd.UnixMilli(), AllDay: allDay})
					if len(out.Events) > 10000 {
						return Result{}, errors.New("too many occurrences")
					}
				} else if !duplicateWarnings[uid] {
					duplicateWarnings[uid] = true
					out.Warnings = append(out.Warnings, uid+": duplicate occurrence ignored; first record kept")
				}
			}
			if unit == "" {
				break
			}
			if i == 99999 {
				out.Warnings = append(out.Warnings, uid+": recurrence limit reached")
			}
		}
	}
	return out, nil
}
func (s *Service) Export(events []Event) (string, error) {
	if len(events) > 10000 {
		return "", errors.New("too many events")
	}
	cal := ical.NewCalendar()
	cal.SetProductId("-//OmniKit//Calendar//EN")
	for _, v := range events {
		if v.UID == "" || v.Start <= 0 || v.End < v.Start || (v.AllDay && v.End == v.Start) {
			return "", errors.New("invalid event")
		}
		e := cal.AddEvent(v.UID)
		e.SetSummary(v.Title)
		e.SetDescription(v.Body)
		a, b := time.UnixMilli(v.Start), time.UnixMilli(v.End)
		if v.AllDay {
			e.SetAllDayStartAt(a)
			e.SetAllDayEndAt(b)
		} else {
			e.SetStartAt(a)
			if v.End > v.Start {
				e.SetEndAt(b)
			}
		}
	}
	return cal.Serialize(), nil
}
