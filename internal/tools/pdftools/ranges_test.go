package pdftools

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseRanges(t *testing.T) {
	ok := []struct {
		in    string
		total int
		want  []PageRange
	}{
		{"1-3,5,8-", 10, []PageRange{{1, 3}, {5, 5}, {8, 10}}},
		{"5", 5, []PageRange{{5, 5}}},
		{" 2 - 4 ; 7 ", 9, []PageRange{{2, 4}, {7, 7}}},
		{"-3", 9, []PageRange{{1, 3}}},
		{"3-", 3, []PageRange{{3, 3}}},
		{"1，3、5", 9, []PageRange{{1, 1}, {3, 3}, {5, 5}}},
		{"2–4", 9, []PageRange{{2, 4}}},
		{"5,1-2,1", 9, []PageRange{{5, 5}, {1, 2}, {1, 1}}},
		{"1,,2,", 3, []PageRange{{1, 1}, {2, 2}}},
		{"007", 10, []PageRange{{7, 7}}},
	}
	for _, c := range ok {
		got, err := ParseRanges(c.in, c.total)
		if err != nil {
			t.Errorf("%q: %v", c.in, err)
			continue
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q = %v, want %v", c.in, got, c.want)
		}
	}
	bad := []struct{ in, msg string }{
		{"", "no pages"},
		{" , ", "no pages"},
		{"0", "start at 1"},
		{"0-3", "start at 1"},
		{"11", "beyond"},
		{"3-12", "beyond"},
		{"5-3", "backwards"},
		{"a", "invalid"},
		{"1-2-3", "invalid"},
		{"-", "invalid"},
		{"1.5", "invalid"},
		{"-5-", "invalid"},
	}
	for _, c := range bad {
		_, err := ParseRanges(c.in, 10)
		if err == nil {
			t.Errorf("%q: expected error", c.in)
		} else if !strings.Contains(err.Error(), c.msg) {
			t.Errorf("%q: error %q lacks %q", c.in, err, c.msg)
		}
	}
	if _, err := ParseRanges("1", 0); err == nil {
		t.Error("zero pages must fail")
	}
}

func TestExpandPages(t *testing.T) {
	got := ExpandPages([]PageRange{{3, 4}, {1, 1}, {4, 5}})
	if !reflect.DeepEqual(got, []int{3, 4, 1, 5}) {
		t.Fatal(got)
	}
}

func TestPageSpan(t *testing.T) {
	if pageSpec(1, 3, 1) != "p1-3" || pageSpec(5, 5, 2) != "p05" || pageSpec(1, 12, 2) != "p01-12" {
		t.Fatal("pageSpec")
	}
}
