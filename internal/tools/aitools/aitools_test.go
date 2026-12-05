package aitools

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/daemonx666/omnikit/internal/textextract"
)

func TestExtractFiles(t *testing.T) {
	dir := t.TempDir()
	txt := filepath.Join(dir, "a.txt")
	os.WriteFile(txt, []byte("你好 world"), 0o644)
	empty := filepath.Join(dir, "e.txt")
	os.WriteFile(empty, []byte(" "), 0o644)
	bin := filepath.Join(dir, "x.bin")
	os.WriteFile(bin, []byte("x"), 0o644)
	s := New(Deps{DataDir: dir})
	got := s.AiTextExtract([]string{txt, txt, empty, bin, filepath.Join(dir, "missing.txt"), ""})
	if len(got) != 4 {
		t.Fatalf("%+v", got)
	}
	if got[0].Chars != 8 || got[0].Text != "你好 world" || got[0].Error != "" || got[0].Title != "a" || got[0].Name != "a.txt" {
		t.Fatalf("%+v", got[0])
	}
	if got[1].Error != "TEXT_EMPTY" || got[2].Error != "TEXT_UNSUPPORTED" || got[3].Error == "" {
		t.Fatalf("%+v", got)
	}
	if len(s.AiTextExts()) < 10 {
		t.Fatal(s.AiTextExts())
	}
}

func TestExtractFakeReader(t *testing.T) {
	fake := func(ctx context.Context, p string) (textextract.Doc, error) {
		switch filepath.Base(p) {
		case "pw.pdf":
			return textextract.Doc{}, textextract.ErrPassword
		case "long.txt":
			return textextract.Doc{Text: "字字字", Truncated: true, Title: "T"}, nil
		}
		return textextract.Doc{}, errors.New("boom")
	}
	got := extractFiles(context.Background(), []string{"/x/pw.pdf", "/x/long.txt", "/x/other"}, fake)
	if got[0].Error != "PDF_PASSWORD_REQUIRED" || !got[1].Truncated || got[1].Chars != 3 || got[1].Title != "T" || got[2].Error != "boom" {
		t.Fatalf("%+v", got)
	}
}

func TestChatLifecycle(t *testing.T) {
	dir := t.TempDir()
	s := New(Deps{DataDir: dir})
	if len(s.AiChatList()) != 0 {
		t.Fatal("expected empty")
	}
	a, err := s.AiChatCreate("  Alpha  ", "be brief")
	if err != nil || a.Title != "Alpha" || a.System != "be brief" {
		t.Fatal(a, err)
	}
	b, _ := s.AiChatCreate("Beta", "")
	a.Messages = []AiChatMessage{
		{ID: "1", Role: "user", Text: "How do I cook 红烧肉 at home?", Files: []AiChatFile{{Name: "x.txt", Chars: 3}}},
		{ID: "2", Role: "assistant", Text: "Use soy sauce.", InputTokens: 5, OutputTokens: 7},
	}
	saved, err := s.AiChatSave(a)
	if err != nil || saved.Updated < b.Updated {
		t.Fatal(saved, err)
	}
	list := s.AiChatList()
	if len(list) != 2 || list[0].ID != a.ID || list[0].Messages != 2 {
		t.Fatalf("%+v", list)
	}
	got, err := s.AiChatGet(a.ID)
	if err != nil || len(got.Messages) != 2 || got.Messages[1].OutputTokens != 7 || got.Messages[0].Files[0].Name != "x.txt" {
		t.Fatal(got, err)
	}
	if r := s.AiChatSearch("红烧"); len(r) != 1 || r[0].ID != a.ID || !strings.Contains(r[0].Snippet, "红烧肉") {
		t.Fatalf("%+v", r)
	}
	if r := s.AiChatSearch("BETA"); len(r) != 1 || r[0].ID != b.ID {
		t.Fatalf("%+v", r)
	}
	if r := s.AiChatSearch("nothing-here"); len(r) != 0 {
		t.Fatal(r)
	}
	if len(s.AiChatSearch("")) != 2 {
		t.Fatal("empty search lists all")
	}
	if err := s.AiChatRename(a.ID, "Renamed"); err != nil {
		t.Fatal(err)
	}
	got, _ = s.AiChatGet(a.ID)
	if got.Title != "Renamed" || len(got.Messages) != 2 {
		t.Fatal(got)
	}
	if err := s.AiChatDelete(a.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.AiChatDelete(a.ID); err != nil {
		t.Fatal("deleting twice is fine", err)
	}
	if _, err := s.AiChatGet(a.ID); err == nil {
		t.Fatal("expected not found")
	}
	if len(s.AiChatList()) != 1 {
		t.Fatal("one left")
	}
}

func TestChatRejectsBadInput(t *testing.T) {
	s := New(Deps{DataDir: t.TempDir()})
	for _, id := range []string{"../evil", "", "ABC", "a/b", "..", "zzzzzzzzzz"} {
		if _, err := s.AiChatGet(id); err == nil {
			t.Errorf("id %q accepted", id)
		}
		if err := s.AiChatDelete(id); err == nil {
			t.Errorf("delete id %q accepted", id)
		}
		if _, err := s.AiChatSave(AiChat{ID: id}); err == nil {
			t.Errorf("save id %q accepted", id)
		}
	}
	c, _ := s.AiChatCreate("x", "")
	c.Messages = []AiChatMessage{{Role: "system", Text: "no"}}
	if _, err := s.AiChatSave(c); err == nil {
		t.Fatal("bad role accepted")
	}
}

func TestChatCorruptFileIgnored(t *testing.T) {
	dir := t.TempDir()
	s := New(Deps{DataDir: dir})
	c, _ := s.AiChatCreate("ok", "")
	os.WriteFile(filepath.Join(dir, "ai", "chats", "0123456789abcdef.json"), []byte("{broken"), 0o600)
	if l := s.AiChatList(); len(l) != 1 || l[0].ID != c.ID {
		t.Fatal(l)
	}
}

func TestLongTitleClipped(t *testing.T) {
	s := New(Deps{DataDir: t.TempDir()})
	c, _ := s.AiChatCreate(strings.Repeat("字", 500), "")
	if n := len([]rune(c.Title)); n != 120 {
		t.Fatal(n)
	}
}
