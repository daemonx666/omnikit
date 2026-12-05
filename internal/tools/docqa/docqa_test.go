package docqa

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/daemonx666/omnikit/internal/ai"
	"github.com/daemonx666/omnikit/internal/settings"
)

func newSvc(t *testing.T) *Service {
	t.Helper()
	return New(Deps{DataDir: t.TempDir()})
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestChunkText(t *testing.T) {
	if got := ChunkText("   \n ", 0); len(got) != 0 {
		t.Fatalf("blank: %v", got)
	}
	short := ChunkText("hello world", 3)
	if len(short) != 1 || short[0].Text != "hello world" || short[0].Page != 3 {
		t.Fatalf("short: %+v", short)
	}
	var b strings.Builder
	for i := 0; i < 400; i++ {
		fmt.Fprintf(&b, "Sentence number %d is here. ", i)
		if i%7 == 6 {
			b.WriteString("\n\n")
		}
	}
	text := b.String()
	cs := ChunkText(text, 0)
	if len(cs) < 5 {
		t.Fatalf("expected several chunks, got %d", len(cs))
	}
	r := []rune(text)
	for i, c := range cs {
		n := utf8.RuneCountInString(c.Text)
		if n > MaxChars {
			t.Fatalf("chunk %d has %d runes", i, n)
		}
		if i < len(cs)-1 && n < MinChars-OverlapChars {
			t.Fatalf("chunk %d too short: %d", i, n)
		}
		if !strings.HasPrefix(string(r[c.Offset:]), c.Text[:20]) {
			t.Fatalf("chunk %d offset %d does not point at its text", i, c.Offset)
		}
		if i > 0 {
			prevEnd := cs[i-1].Offset + utf8.RuneCountInString(cs[i-1].Text)
			if c.Offset >= prevEnd {
				t.Fatalf("chunk %d does not overlap the previous one", i)
			}
		}
	}
	// Every character is covered.
	last := cs[len(cs)-1]
	if !strings.HasSuffix(strings.TrimSpace(text), last.Text[len(last.Text)-10:]) {
		t.Fatalf("tail lost")
	}
}

func TestChunkChineseAndPages(t *testing.T) {
	zh := strings.Repeat("这是一个很长的句子，用来测试中文切分。", 200)
	cs := ChunkText(zh, 0)
	if len(cs) < 3 {
		t.Fatalf("got %d chunks", len(cs))
	}
	for _, c := range cs {
		if !utf8.ValidString(c.Text) || utf8.RuneCountInString(c.Text) > MaxChars {
			t.Fatalf("bad chunk")
		}
	}
	docs := ChunkDoc("", []string{"page one text", "", "page three text"})
	if len(docs) != 2 || docs[0].Page != 1 || docs[1].Page != 3 {
		t.Fatalf("pages: %+v", docs)
	}
	if got := ChunkDoc("plain", nil); len(got) != 1 || got[0].Page != 0 {
		t.Fatalf("plain: %+v", got)
	}
}

func TestFTSQuery(t *testing.T) {
	cases := map[string]string{
		"":                  "",
		"?!":                "",
		"hello World":       `"hello" OR "world"`,
		"违约金":               `"违 约" OR "约 金"`,
		"金":                 `"金"`,
		"合同 term 2024":      `"合 同" OR "term" OR "2024"`,
		`say "hi" OR x*`:    `"say" OR "hi" OR "or"`,
		"a b 7":             `"7"`,
		"hello hello world": `"hello" OR "world"`,
	}
	for in, want := range cases {
		if got := ftsQuery(in); got != want {
			t.Errorf("ftsQuery(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSchemaHasNoCheck(t *testing.T) {
	st, err := openStore(filepath.Join(t.TempDir(), "x.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	rows, err := st.db.Query(`SELECT name, sql FROM sqlite_master WHERE sql IS NOT NULL`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var name, sql string
		if err := rows.Scan(&name, &sql); err != nil {
			t.Fatal(err)
		}
		n++
		if strings.Contains(strings.ToUpper(sql), "CHECK") {
			t.Errorf("%s uses CHECK: %s", name, sql)
		}
	}
	if n < 5 {
		t.Fatalf("only %d schema objects", n)
	}
	if strings.Contains(strings.ToUpper(schema), "CHECK") {
		t.Error("schema constant mentions CHECK")
	}
}

func mustIndex(t *testing.T, s *Service, id string, force bool) IndexStatus {
	t.Helper()
	if err := s.DocQAIndex(id, force); err != nil {
		t.Fatal(err)
	}
	st := s.waitIndex(id)
	if st.Phase == "error" {
		t.Fatalf("index error: %s", st.Error)
	}
	return st
}

func TestIndexAndSearchChinese(t *testing.T) {
	s := newSvc(t)
	docs := t.TempDir()
	write(t, filepath.Join(docs, "a", "合同.txt"), "本合同约定：乙方逾期交付的，应当支付违约金，违约金按合同总额的百分之五计算。\n\n付款方式为银行转账。")
	write(t, filepath.Join(docs, "b", "notes.md"), "# Meeting notes\n\nThe quarterly budget review is scheduled for Friday. Alice will present the forecast.")
	write(t, filepath.Join(docs, "c", "other.txt"), "今天天气很好，适合去公园散步。")
	write(t, filepath.Join(docs, ".hidden", "secret.txt"), "违约金 hidden")
	write(t, filepath.Join(docs, "pic.png"), "not text")

	c, err := s.DocQACreate("测试库")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DocQAAddPaths(c.ID, []string{docs}); err != nil {
		t.Fatal(err)
	}
	st := s.waitIndex(c.ID)
	if st.Phase != "done" || st.Added != 3 {
		t.Fatalf("status: %+v", st)
	}
	files, _ := s.DocQAFiles(c.ID)
	if len(files) != 3 {
		t.Fatalf("files: %+v", files)
	}

	check := func(q string, wantName string) {
		t.Helper()
		res, err := s.DocQASearch(c.ID, q, 3, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Passages) == 0 || res.Passages[0].Name != wantName {
			t.Fatalf("%q -> %+v, want %s first", q, res.Passages, wantName)
		}
		if res.Mode != "bm25" {
			t.Fatalf("mode %s", res.Mode)
		}
	}
	check("违约金是多少？", "合同.txt")
	check("违约", "合同.txt") // two characters, shorter than a trigram
	check("金", "合同.txt")  // single character
	check("quarterly budget", "notes.md")
	check("公园散步", "other.txt")
	if res, _ := s.DocQASearch(c.ID, "完全无关的火星语xyzzy", 3, false); len(res.Passages) != 0 {
		// "的" etc. are not in the query; only the unmatched words
		t.Fatalf("unexpected: %+v", res.Passages)
	}
	if res, _ := s.DocQASearch(c.ID, "   ", 3, false); len(res.Passages) != 0 {
		t.Fatal("blank query matched")
	}
	res, _ := s.DocQASearch(c.ID, "违约金", 3, false)
	for _, p := range res.Passages {
		if strings.Contains(p.Path, ".hidden") {
			t.Fatal("hidden file indexed")
		}
	}
	list, _ := s.DocQAList()
	if len(list) != 1 || list[0].Name != "测试库" || list[0].Files != 3 || len(list[0].Sources) != 1 {
		t.Fatalf("list: %+v", list)
	}
}

func TestIncrementalReindex(t *testing.T) {
	s := newSvc(t)
	docs := t.TempDir()
	a, b, c := filepath.Join(docs, "a.txt"), filepath.Join(docs, "b.txt"), filepath.Join(docs, "c.txt")
	write(t, a, "alpha apples are red")
	write(t, b, "bravo bananas are yellow")
	col, _ := s.DocQACreate("kb")
	if err := s.DocQAAddPaths(col.ID, []string{docs}); err != nil {
		t.Fatal(err)
	}
	if st := s.waitIndex(col.ID); st.Added != 2 {
		t.Fatalf("first: %+v", st)
	}
	// Nothing changed.
	if st := mustIndex(t, s, col.ID, false); st.Added+st.Updated+st.Removed != 0 || st.Skipped != 2 {
		t.Fatalf("unchanged: %+v", st)
	}
	// Change a (size differs), add c, delete b.
	write(t, a, "alpha apples are green now and also tasty")
	write(t, c, "charlie cherries are dark")
	if err := os.Remove(b); err != nil {
		t.Fatal(err)
	}
	st := mustIndex(t, s, col.ID, false)
	if st.Added != 1 || st.Updated != 1 || st.Removed != 1 || st.Skipped != 0 {
		t.Fatalf("incremental: %+v", st)
	}
	find := func(q string) int {
		res, _ := s.DocQASearch(col.ID, q, 5, false)
		return len(res.Passages)
	}
	if find("red") != 0 || find("green") != 1 || find("bananas") != 0 || find("cherries") != 1 {
		t.Fatal("index content wrong after incremental update")
	}
	// Same size, new mtime also counts as a change.
	write(t, c, "charlie cherries are dork")
	future := time.Now().Add(time.Hour)
	_ = os.Chtimes(c, future, future)
	if st := mustIndex(t, s, col.ID, false); st.Updated != 1 {
		t.Fatalf("mtime change: %+v", st)
	}
	if find("dork") != 1 || find("dark") != 0 {
		t.Fatal("mtime update not applied")
	}
	// Removing the source drops its files.
	if err := s.DocQARemoveSource(col.ID, docs); err != nil {
		t.Fatal(err)
	}
	if files, _ := s.DocQAFiles(col.ID); len(files) != 0 {
		t.Fatalf("files remain: %+v", files)
	}
	if find("green") != 0 {
		t.Fatal("chunks remain after removing source")
	}
}

func TestMissingSourceKeepsFiles(t *testing.T) {
	s := newSvc(t)
	docs := filepath.Join(t.TempDir(), "drive")
	write(t, filepath.Join(docs, "a.txt"), "persistent content")
	col, _ := s.DocQACreate("kb")
	_ = s.DocQAAddPaths(col.ID, []string{docs})
	s.waitIndex(col.ID)
	if err := os.RemoveAll(docs); err != nil {
		t.Fatal(err)
	}
	st := mustIndex(t, s, col.ID, false)
	if st.Removed != 0 || len(st.Missing) != 1 {
		t.Fatalf("status: %+v", st)
	}
	if files, _ := s.DocQAFiles(col.ID); len(files) != 1 {
		t.Fatal("files dropped although the source is missing")
	}
}

func TestFailedAndEmptyFiles(t *testing.T) {
	s := newSvc(t)
	docs := t.TempDir()
	write(t, filepath.Join(docs, "empty.txt"), "   \n")
	write(t, filepath.Join(docs, "ok.txt"), "something useful")
	col, _ := s.DocQACreate("kb")
	_ = s.DocQAAddPaths(col.ID, []string{docs})
	if st := s.waitIndex(col.ID); st.Phase != "done" || st.Added != 2 {
		t.Fatalf("%+v", st)
	}
	files, _ := s.DocQAFiles(col.ID)
	statuses := map[string]string{}
	for _, f := range files {
		statuses[filepath.Base(f.Path)] = f.Status
	}
	if statuses["empty.txt"] != statusEmpty || statuses["ok.txt"] != statusOK {
		t.Fatalf("statuses: %v", statuses)
	}
	if err := s.DocQAAddPaths(col.ID, []string{filepath.Join(docs, "missing.docx")}); err == nil {
		t.Fatal("expected an error for an unsupported/missing path")
	}
}

// fakeEmbed maps text to a 3-d "topic" vector: [fruit, law, other].
func fakeEmbed(calls *int, fail *bool) EmbedFunc {
	return func(ctx context.Context, ref settings.ModelRef, texts []string) ([][]float32, error) {
		*calls++
		if *fail {
			return nil, fmt.Errorf("boom")
		}
		out := make([][]float32, len(texts))
		for i, tx := range texts {
			v := []float32{0.01, 0.01, 0.2}
			switch {
			case strings.Contains(tx, "banana") || strings.Contains(tx, "水果") || strings.Contains(tx, "fruit"):
				v = []float32{1, 0, 0.1}
			case strings.Contains(tx, "违约") || strings.Contains(tx, "lawsuit") || strings.Contains(tx, "legal"):
				v = []float32{0, 1, 0.1}
			}
			out[i] = v
		}
		return out, nil
	}
}

func TestHybridRankingWithFakeEmbeddings(t *testing.T) {
	s := newSvc(t)
	var calls int
	var fail bool
	s.embed = fakeEmbed(&calls, &fail)
	docs := t.TempDir()
	// "Question" shares the word "tasty" with the lexical decoy, but is semantically about fruit.
	write(t, filepath.Join(docs, "decoy.txt"), "tasty tasty tasty snacks in the lawsuit cafeteria, tasty")
	write(t, filepath.Join(docs, "fruit.txt"), "banana is yellow and sweet")
	write(t, filepath.Join(docs, "law.txt"), "legal proceedings and contracts")
	col, _ := s.DocQACreate("kb")
	if err := s.DocQASetEmbedding(col.ID, settings.ModelRef{Provider: "p", Model: "emb"}); err != nil {
		t.Fatal(err)
	}
	_ = s.DocQAAddPaths(col.ID, []string{docs})
	if st := s.waitIndex(col.ID); st.Phase != "done" || st.Added != 3 {
		t.Fatalf("%+v", st)
	}
	if calls == 0 {
		t.Fatal("no embedding calls while indexing")
	}
	info, _ := s.DocQAGet(col.ID)
	if info.Embedding.Model != "emb" {
		t.Fatalf("embedding not stored: %+v", info.Embedding)
	}

	// BM25 alone puts the decoy first.
	lex, _ := s.DocQASearch(col.ID, "tasty fruit", 3, false)
	if len(lex.Passages) == 0 || lex.Passages[0].Name != "decoy.txt" {
		t.Fatalf("bm25: %+v", lex.Passages)
	}
	// Hybrid: the vector of "tasty fruit" points at fruit.txt and wins.
	hy, err := s.DocQASearch(col.ID, "tasty fruit", 3, true)
	if err != nil || hy.Mode != "hybrid" || hy.Warning != "" {
		t.Fatalf("hybrid: %+v %v", hy, err)
	}
	if hy.Passages[0].Name != "fruit.txt" {
		t.Fatalf("hybrid ranking: %+v", hy.Passages)
	}
	// A purely semantic hit (no shared words) is found too.
	sem, _ := s.DocQASearch(col.ID, "水果", 1, true)
	if len(sem.Passages) != 1 || sem.Passages[0].Name != "fruit.txt" {
		t.Fatalf("semantic: %+v", sem.Passages)
	}
	// Embedding failure at question time falls back to BM25 with a warning.
	fail = true
	fb, err := s.DocQASearch(col.ID, "tasty", 3, true)
	if err != nil || fb.Mode != "bm25" || fb.Warning == "" || len(fb.Passages) == 0 {
		t.Fatalf("fallback: %+v %v", fb, err)
	}
	fail = false

	// Changing the model clears vectors and re-embeds on the next run.
	before := calls
	if err := s.DocQASetEmbedding(col.ID, settings.ModelRef{Provider: "p", Model: "emb2"}); err != nil {
		t.Fatal(err)
	}
	if st := mustIndex(t, s, col.ID, false); st.Updated != 3 {
		t.Fatalf("re-embed: %+v", st)
	}
	if calls == before {
		t.Fatal("no new embedding calls after switching model")
	}
	// Unchanged afterwards.
	if st := mustIndex(t, s, col.ID, false); st.Updated != 0 || st.Skipped != 3 {
		t.Fatalf("stable: %+v", st)
	}
	// Dropping the model leaves local search.
	_ = s.DocQASetEmbedding(col.ID, settings.ModelRef{})
	if res, _ := s.DocQASearch(col.ID, "banana", 3, true); res.Mode != "bm25" || len(res.Passages) != 1 {
		t.Fatalf("local only: %+v", res)
	}
}

func TestEmbedErrorStopsRun(t *testing.T) {
	s := newSvc(t)
	var calls int
	s.embed = func(ctx context.Context, ref settings.ModelRef, texts []string) ([][]float32, error) {
		calls++
		return nil, &ai.Error{Code: ai.CodeAuth, Msg: "bad key"}
	}
	docs := t.TempDir()
	write(t, filepath.Join(docs, "a.txt"), "aaa")
	write(t, filepath.Join(docs, "b.txt"), "bbb")
	col, _ := s.DocQACreate("kb")
	_ = s.DocQASetEmbedding(col.ID, settings.ModelRef{Provider: "p", Model: "e"})
	_ = s.DocQAAddPaths(col.ID, []string{docs})
	st := s.waitIndex(col.ID)
	if st.Phase != "error" || calls != 1 || !strings.Contains(st.Error, "AI_AUTH") {
		t.Fatalf("status %+v calls %d", st, calls)
	}
}

func TestCancelAndDelete(t *testing.T) {
	s := newSvc(t)
	docs := t.TempDir()
	for i := 0; i < 30; i++ {
		write(t, filepath.Join(docs, fmt.Sprintf("f%02d.txt", i)), strings.Repeat("word ", 50))
	}
	col, _ := s.DocQACreate("kb")
	_ = s.DocQAAddPaths(col.ID, []string{docs})
	s.DocQACancel(col.ID)
	st := s.waitIndex(col.ID)
	if st.Running || (st.Phase != "cancelled" && st.Phase != "done") {
		t.Fatalf("%+v", st)
	}
	if err := s.DocQADelete(col.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DocQAGet(col.ID); err == nil {
		t.Fatal("collection still there")
	}
	if list, _ := s.DocQAList(); len(list) != 0 {
		t.Fatalf("list: %+v", list)
	}
	if _, err := s.DocQAGet("../etc/passwd"); err == nil {
		t.Fatal("path traversal accepted")
	}
	if _, err := s.DocQACreate("  "); err == nil {
		t.Fatal("empty name accepted")
	}
}
