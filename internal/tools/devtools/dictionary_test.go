package devtools

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A small file in ECDICT's CSV format (columns and quoting as in the real ecdict.csv; "\n" is a literal backslash-n).
const fixtureCSV = "\xef\xbb\xbfword,phonetic,definition,translation,pos,collins,oxford,tag,bnc,frq,exchange,detail,audio\n" +
	`abandon,ә'bændәn,"n. the trait of lacking restraint\nv. forsake","vt. 放弃, 抛弃, 遗弃\nn. 放任, 无拘束",,3,1,gk cet4 cet6 ky toefl gre,2057,2182,d:abandoned/p:abandoned/i:abandoning/3:abandons,,` + "\n" +
	`go,gou,n. a time for working,"vi. 去, 走, 达到\nvt. 以...打赌",,5,1,zk gk ielts,44,35,i:going/p:went/d:gone/3:goes,,` + "\n" +
	`went,went,,"v. go 的过去式",,0,0,,0,0,0:go/1:p,,` + "\n" +
	`Monday,'mʌndei,n. the second day of the week,n. 星期一,,2,0,,900,800,s:Mondays,,` + "\n" +
	`don't,dount,,"aux. 不要(do not 的缩写)",,0,0,,0,0,,,` + "\n" +
	`hello,hә'lәu,n. an expression of greeting,"interj. 喂, 嘿
n. 你好",,3,1,zk gk,2319,2238,s:hellos,,` + "\n" +
	`helmet,'helmit,n. a protective headgear,n. 头盔,,2,0,,5000,4000,s:helmets,,` + "\n" +
	`ice cream,,,n. 冰淇淋 冰激凌,,0,0,,0,0,,,` + "\n" +
	`100%_sure,,,"adj. 100%确定",,0,0,,0,0,,,` + "\n" +
	`,,,empty word is skipped,,0,0,,0,0,,,` + "\n"

func writeFixture(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "ecdict.csv")
	if err := os.WriteFile(p, []byte(fixtureCSV), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func importedService(t *testing.T) *Service {
	t.Helper()
	s := newTestService(t)
	if err := os.MkdirAll(s.dictDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	n, err := ImportECDICT(context.Background(), writeFixture(t), s.dictDBPath(), nil)
	if err != nil || n != 9 {
		t.Fatalf("import: %d %v", n, err)
	}
	return s
}

func TestStripWord(t *testing.T) {
	for in, want := range map[string]string{"Don't": "dont", "ice cream": "icecream", "A-B_c9": "abc9", "": "", "'": "", "Café": "café"} {
		if got := StripWord(in); got != want {
			t.Errorf("%q: %q != %q", in, got, want)
		}
	}
}

func TestParseExchange(t *testing.T) {
	got := ParseExchange("p:went/d:gone/i:going/3:goes/0:go/1:p&d")
	want := []DictForm{{"p", "went"}, {"d", "gone"}, {"i", "going"}, {"3", "goes"}, {"0", "go"}}
	if len(got) != len(want) {
		t.Fatalf("%v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%v", got)
		}
	}
	if len(ParseExchange("")) != 0 || len(ParseExchange("junk")) != 0 {
		t.Fatal("empty input")
	}
}

func TestImportRejectsOtherFiles(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.csv")
	os.WriteFile(bad, []byte("a,b,c\n1,2,3\n"), 0o644)
	if _, err := ImportECDICT(context.Background(), bad, filepath.Join(dir, "x.db"), nil); err == nil {
		t.Fatal("expected error")
	}
	empty := filepath.Join(dir, "empty.csv")
	os.WriteFile(empty, nil, 0o644)
	if _, err := ImportECDICT(context.Background(), empty, filepath.Join(dir, "y.db"), nil); err == nil {
		t.Fatal("expected error")
	}
}

func TestImportCancel(t *testing.T) {
	var sb strings.Builder
	sb.WriteString("word,translation\n")
	for i := 0; i < 20000; i++ {
		sb.WriteString("w" + strings.Repeat("x", i%7) + string(rune('a'+i%26)) + ",n. 词\n")
	}
	p := filepath.Join(t.TempDir(), "big.csv")
	os.WriteFile(p, []byte(sb.String()), 0o644)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := ImportECDICT(ctx, p, filepath.Join(t.TempDir(), "x.db"), nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestDictQueries(t *testing.T) {
	s := importedService(t)
	st := s.DictStatus()
	if !st.Installed || st.Words != 9 || st.DBSize == 0 || st.License != "MIT" {
		t.Fatalf("%+v", st)
	}

	e, err := s.DictLookup("ABANDON")
	if err != nil || e == nil {
		t.Fatal(err, e)
	}
	if e.Word != "abandon" || e.Phonetic != "ә'bændәn" || e.Collins != 3 || !e.Oxford || e.Frq != 2182 || e.Bnc != 2057 {
		t.Fatalf("%+v", e)
	}
	if !strings.Contains(e.Translation, "\n") || !strings.HasPrefix(e.Translation, "vt. 放弃") {
		t.Fatalf("translation lines: %q", e.Translation)
	}
	if strings.Join(e.Tags, ",") != "gk,cet4,cet6,ky,toefl,gre" || len(e.Forms) != 4 || e.Forms[0] != (DictForm{"d", "abandoned"}) {
		t.Fatalf("%+v", e)
	}
	// Exact-case word and stripped fallback.
	if e, _ := s.DictLookup("monday"); e == nil || e.Word != "Monday" {
		t.Fatalf("%+v", e)
	}
	if e, _ := s.DictLookup("dont"); e == nil || e.Word != "don't" {
		t.Fatalf("%+v", e)
	}
	// Inflected form points to its lemma.
	if e, _ := s.DictLookup("went"); e == nil || len(e.Forms) != 1 || e.Forms[0] != (DictForm{"0", "go"}) {
		t.Fatalf("%+v", e)
	}
	for _, w := range []string{"zzzz", "", "   ", "'"} {
		if e, err := s.DictLookup(w); err != nil || e != nil {
			t.Fatalf("%q: %v %v", w, e, err)
		}
	}

	// Suggestions: prefix, most frequent first, exact stripped match first.
	sug, err := s.DictSuggest("hel", 10)
	if err != nil || len(sug) != 2 || sug[0].Word != "hello" || sug[1].Word != "helmet" {
		t.Fatalf("%+v %v", sug, err)
	}
	if sug[0].Brief != "interj. 喂, 嘿" || sug[0].Collins != 3 || !sug[0].Oxford {
		t.Fatalf("%+v", sug[0])
	}
	sug, _ = s.DictSuggest("Don'", 10)
	if len(sug) != 1 || sug[0].Word != "don't" {
		t.Fatalf("%+v", sug)
	}
	sug, _ = s.DictSuggest("icecr", 10)
	if len(sug) != 1 || sug[0].Word != "ice cream" {
		t.Fatalf("%+v", sug)
	}
	// Nothing starts with it: falls back to "contains".
	sug, _ = s.DictSuggest("elme", 10)
	if len(sug) != 1 || sug[0].Word != "helmet" {
		t.Fatalf("%+v", sug)
	}
	if sug, err = s.DictSuggest("  ", 10); err != nil || len(sug) != 0 {
		t.Fatal(sug, err)
	}
	if sug, _ = s.DictSuggest("h", 1); len(sug) != 1 {
		t.Fatalf("limit: %+v", sug)
	}

	// Chinese reverse search: frequency order first, then the rest; the matching line is shown.
	zh, err := s.DictSearchZh("放", 10)
	if err != nil || len(zh) != 1 || zh[0].Word != "abandon" || !strings.Contains(zh[0].Brief, "放任") && !strings.Contains(zh[0].Brief, "放弃") {
		t.Fatalf("%+v %v", zh, err)
	}
	zh, _ = s.DictSearchZh("你好", 10)
	if len(zh) != 1 || zh[0].Brief != "n. 你好" {
		t.Fatalf("%+v", zh)
	}
	zh, _ = s.DictSearchZh("星期", 10)
	if len(zh) != 1 || zh[0].Word != "Monday" {
		t.Fatalf("%+v", zh)
	}
	// LIKE wildcards are literal.
	if zh, _ = s.DictSearchZh("%", 10); len(zh) != 1 || zh[0].Word != "100%_sure" {
		t.Fatalf("%+v", zh)
	}
	if zh, _ = s.DictSearchZh("_", 10); len(zh) != 0 {
		t.Fatalf("%+v", zh)
	}
	if zh, _ = s.DictSearchZh("不存在的词", 10); len(zh) != 0 {
		t.Fatalf("%+v", zh)
	}
}

func TestDictNotInstalledAndDelete(t *testing.T) {
	s := newTestService(t)
	if st := s.DictStatus(); st.Installed || st.SourceURL != DictSourceURL || st.ApproxSize == 0 {
		t.Fatalf("%+v", st)
	}
	if _, err := s.DictLookup("a"); err == nil {
		t.Fatal("expected not installed")
	}
	s = importedService(t)
	if _, err := s.DictLookup("go"); err != nil {
		t.Fatal(err)
	}
	if err := s.DictDelete(); err != nil {
		t.Fatal(err)
	}
	if st := s.DictStatus(); st.Installed {
		t.Fatal("still installed")
	}
	if err := s.DictDelete(); err != nil {
		t.Fatal("deleting twice must work:", err)
	}
}

func TestDictDownloadNeedsPermission(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits++ }))
	defer srv.Close()
	s := New(Deps{DataDir: t.TempDir(), NetworkAllowed: func(id string) bool { return id != "text.dictionary" }})
	s.dictURL = srv.URL
	if err := s.DictDownload(); !errors.Is(err, ErrNetworkDisabled) || hits != 0 {
		t.Fatal(err, hits)
	}
}

func dictServer(data string, requests *[]string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*requests = append(*requests, r.Header.Get("Range")+"|"+r.Header.Get("Accept-Encoding"))
		w.Header().Set("Etag", `"v1"`)
		http.ServeContent(w, r, "ecdict.csv", time.Time{}, strings.NewReader(data))
	}))
}

func TestDictDownloadAndResume(t *testing.T) {
	var reqs []string
	srv := dictServer(fixtureCSV, &reqs)
	defer srv.Close()
	s := newTestService(t)
	s.dictURL = srv.URL
	var events []DictProgress
	s.emit = func(name string, data any) {
		if name == DictEvent {
			events = append(events, data.(DictProgress))
		}
	}

	// Pretend an earlier download stopped half way.
	half := len(fixtureCSV) / 2
	os.MkdirAll(s.dictDir(), 0o755)
	part := filepath.Join(s.dictDir(), "ecdict.csv.part")
	os.WriteFile(part, []byte(fixtureCSV[:half]), 0o644)
	os.WriteFile(part+".etag", []byte(`"v1"`), 0o644)
	if st := s.DictStatus(); st.PartialBytes != int64(half) {
		t.Fatalf("%+v", st)
	}

	if err := s.DictDownload(); err != nil {
		t.Fatal(err)
	}
	if len(reqs) != 1 || !strings.HasPrefix(reqs[0], "bytes=") || !strings.HasSuffix(reqs[0], "|identity") {
		t.Fatalf("requests %v", reqs)
	}
	st := s.DictStatus()
	if !st.Installed || st.Words != 9 || st.PartialBytes != 0 || st.Downloading {
		t.Fatalf("%+v", st)
	}
	if _, err := os.Stat(part); !os.IsNotExist(err) {
		t.Fatal("partial file should be gone")
	}
	if len(events) == 0 || events[len(events)-1].Phase != "done" {
		t.Fatalf("events %+v", events)
	}
	var sawDownload, sawImport bool
	for _, e := range events {
		sawDownload = sawDownload || e.Phase == "download"
		sawImport = sawImport || e.Phase == "import"
	}
	if !sawDownload || !sawImport {
		t.Fatalf("events %+v", events)
	}
	if e, _ := s.DictLookup("hello"); e == nil || e.Word != "hello" {
		t.Fatal("lookup after download")
	}
}

func TestDictDownloadServerIgnoresRange(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "99999999") // lie about the size → truncated body
		w.WriteHeader(200)
		w.Write([]byte(fixtureCSV))
	}))
	defer srv.Close()
	s := newTestService(t)
	s.dictURL = srv.URL
	err := s.DictDownload()
	if err == nil {
		t.Fatal("a short download must fail")
	}
	if st := s.DictStatus(); st.Installed {
		t.Fatal("must not install a bad download")
	}

	// A server that ignores Range and sends the whole file again restarts the download cleanly.
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(fixtureCSV)) }))
	defer srv2.Close()
	s.dictURL = srv2.URL
	os.MkdirAll(s.dictDir(), 0o755)
	os.WriteFile(filepath.Join(s.dictDir(), "ecdict.csv.part"), []byte("garbage"), 0o644)
	if err := s.DictDownload(); err != nil {
		t.Fatal(err)
	}
	if st := s.DictStatus(); !st.Installed || st.Words != 9 {
		t.Fatalf("%+v", st)
	}
}

func TestDictDownloadHTTPErrorAndNotECDICT(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) }))
	defer srv.Close()
	s := newTestService(t)
	s.dictURL = srv.URL
	if err := s.DictDownload(); err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatal(err)
	}
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("<html>not a csv</html>\n")) }))
	defer srv2.Close()
	s.dictURL = srv2.URL
	if err := s.DictDownload(); err == nil {
		t.Fatal("expected error")
	}
	if _, err := os.Stat(filepath.Join(s.dictDir(), "ecdict.csv.part")); !os.IsNotExist(err) {
		t.Fatal("broken file must be removed")
	}
}

func TestDictDownloadCancel(t *testing.T) {
	started := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "1000000")
		w.Write([]byte("word,translation\n"))
		w.(http.Flusher).Flush()
		close(started)
		<-r.Context().Done()
	}))
	defer srv.Close()
	s := newTestService(t)
	s.dictURL = srv.URL
	errc := make(chan error, 1)
	go func() { errc <- s.DictDownload() }()
	<-started
	time.Sleep(50 * time.Millisecond)
	s.DictCancel()
	if err := <-errc; !errors.Is(err, ErrCancelled) {
		t.Fatal(err)
	}
	if st := s.DictStatus(); st.Downloading || st.Installed || st.PartialBytes == 0 {
		t.Fatalf("partial file should stay for resume: %+v", st)
	}
}
