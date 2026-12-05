package speechtools

import (
	"os"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestParseWhisperJSON(t *testing.T) {
	data, err := os.ReadFile("testdata/whisper-sample.json")
	if err != nil {
		t.Fatal(err)
	}
	tr, err := ParseWhisperJSON(data)
	if err != nil {
		t.Fatal(err)
	}
	if tr.Language != "zh" || len(tr.Segments) != 2 {
		t.Fatalf("got %+v", tr)
	}
	if tr.Segments[0].Text != "大家好，欢迎收听本期节目。" || tr.Segments[0].End != 3200 {
		t.Errorf("segment 0: %+v", tr.Segments[0])
	}
	if tr.Segments[1].Start != 4000 || tr.Segments[1].End != 65250 {
		t.Errorf("segment 1: %+v", tr.Segments[1])
	}
}

func TestParseWhisperJSONFallbackAndErrors(t *testing.T) {
	tr, err := ParseWhisperJSON([]byte(`{"transcription":[{"timestamps":{"from":"00:00:01,500","to":"01:02:03.040"},"text":"hi"}]}`))
	if err != nil || tr.Segments[0].Start != 1500 || tr.Segments[0].End != 3723040 {
		t.Fatalf("%+v %v", tr, err)
	}
	if _, err := ParseWhisperJSON([]byte("not json")); err == nil {
		t.Error("want error")
	}
	if _, err := ParseWhisperJSON([]byte(`{"transcription":[{"timestamps":{"from":"x","to":"y"},"text":"hi"}]}`)); err == nil {
		t.Error("want timestamp error")
	}
	tr, err = ParseWhisperJSON([]byte(`{"transcription":[]}`))
	if err != nil || len(tr.Segments) != 0 || tr.Segments == nil {
		t.Errorf("%+v %v", tr, err)
	}
	// Invalid UTF-8 (a character cut in half by token splitting) is removed.
	tr, _ = ParseWhisperJSON([]byte("{\"transcription\":[{\"offsets\":{\"from\":0,\"to\":1},\"text\":\"a\xe4\xbd b\"}]}"))
	if !utf8.ValidString(tr.Segments[0].Text) {
		t.Error("invalid utf-8 kept")
	}
}

func TestFormatTimestamp(t *testing.T) {
	cases := map[int64]string{0: "00:00:00,000", 999: "00:00:00,999", 61001: "00:01:01,001", 3723456: "01:02:03,456", 360000000: "100:00:00,000", -5: "00:00:00,000"}
	for in, want := range cases {
		if got := FormatTimestamp(in, ","); got != want {
			t.Errorf("%d: %s want %s", in, got, want)
		}
	}
	if FormatTimestamp(1500, ".") != "00:00:01.500" || FormatClock(3723456) != "01:02:03" {
		t.Error("separator or clock")
	}
}

func TestSRTVTTTXTMarkdownJSON(t *testing.T) {
	segs := []Segment{{0, 1500, "Hello"}, {1500, 3000, "a\nb --> c"}}
	if got, want := SRT(segs), "1\n00:00:00,000 --> 00:00:01,500\nHello\n\n2\n00:00:01,500 --> 00:00:03,000\na\nb --> c\n\n"; got != want {
		t.Errorf("SRT:\n%q", got)
	}
	v := VTT(segs)
	if !strings.HasPrefix(v, "WEBVTT\n\n00:00:00.000 --> 00:00:01.500\nHello\n\n") || strings.Contains(v, "b --> c") {
		t.Errorf("VTT:\n%q", v)
	}
	if got := TXT(segs); got != "Hello\na b --> c\n" {
		t.Errorf("TXT %q", got)
	}
	if got := Markdown("talk", segs); got != "# talk\n\n- **[00:00:00]** Hello\n- **[00:00:01]** a b --> c\n" {
		t.Errorf("MD %q", got)
	}
	if got := string(JSONOut(&Transcript{Language: "en"})); !strings.Contains(got, `"segments": []`) {
		t.Errorf("JSON %q", got)
	}
	if SRT(nil) != "" {
		t.Error("empty SRT")
	}
}

func TestWrapLines(t *testing.T) {
	cases := []struct {
		in   string
		max  int
		want []string
	}{
		{"", 10, nil},
		{"short", 10, []string{"short"}},
		{"the quick brown fox jumps over the lazy dog", 16, []string{"the quick brown", "fox jumps over", "the lazy dog"}},
		{"今天天气很好我们去公园玩吧", 5, []string{"今天天气很", "好我们去公", "园玩吧"}},
		// A closing mark never starts a line.
		{"今天天气很好，我们去玩", 5, []string{"今天天气很", "好，我们去", "玩"}},
		{"今天天气好，我们去玩", 5, []string{"今天天气好，", "我们去玩"}},
		{"hello 世界你好朋友", 6, []string{"hello", "世界你好朋友"}},
		{"supercalifragilistic", 8, []string{"supercal", "ifragili", "stic"}},
		{"anything goes", 0, []string{"anything goes"}},
		{"  many   spaces\n here ", 100, []string{"many spaces here"}},
		{"😀😀😀😀😀😀", 4, []string{"😀😀😀😀", "😀😀"}},
	}
	for _, c := range cases {
		got := WrapLines(c.in, c.max)
		if strings.Join(got, "|") != strings.Join(c.want, "|") {
			t.Errorf("WrapLines(%q,%d) = %q want %q", c.in, c.max, got, c.want)
		}
		for _, l := range got {
			if c.max > 0 && utf8.RuneCountInString(l) > c.max+1 {
				t.Errorf("line %q too long", l)
			}
		}
	}
}

func TestDefaultLineChars(t *testing.T) {
	if DefaultLineChars("你好世界 hello") != defaultCJKChars || DefaultLineChars("hello world") != defaultLatinChars || DefaultLineChars("") != defaultLatinChars {
		t.Error("default chars")
	}
}

func TestCues(t *testing.T) {
	// Short segments pass through; empty ones are dropped; bad end is repaired.
	got := Cues([]Segment{{0, 1000, "Hi there"}, {1000, 1000, "  "}, {2000, 2000, "again"}}, 0, 2)
	if len(got) != 2 || got[1].End != 2500 {
		t.Fatalf("%+v", got)
	}
	// A long Chinese segment splits into several cues, time shared by length, last cue ends at the segment end.
	text := strings.Repeat("好", 100)
	got = Cues([]Segment{{1000, 11000, text}}, 10, 2)
	if len(got) != 5 {
		t.Fatalf("want 5 cues, got %d", len(got))
	}
	if got[0].Start != 1000 || got[4].End != 11000 || got[0].End != 3000 {
		t.Errorf("times: %+v", got)
	}
	for i := 1; i < len(got); i++ {
		if got[i].Start != got[i-1].End {
			t.Errorf("gap at %d", i)
		}
	}
	if strings.Count(got[0].Text, "\n") != 1 {
		t.Errorf("two lines expected: %q", got[0].Text)
	}
	// maxLines 1 makes single-line cues.
	got = Cues([]Segment{{0, 4000, "one two three four"}}, 10, 1)
	if len(got) != 2 || strings.Contains(got[0].Text, "\n") {
		t.Errorf("%+v", got)
	}
	// Overlap with the next cue is trimmed.
	got = Cues([]Segment{{0, 5000, "a"}, {3000, 4000, "b"}}, 0, 2)
	if got[0].End != 3000 {
		t.Errorf("overlap: %+v", got)
	}
	// Negative maxChars = no wrapping.
	if got = Cues([]Segment{{0, 1000, strings.Repeat("x ", 80)}}, -1, 2); len(got) != 1 || strings.Contains(got[0].Text, "\n") {
		t.Errorf("no wrap: %+v", got)
	}
}
