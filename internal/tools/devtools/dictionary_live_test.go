package devtools

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Imports the real ecdict.csv when OMNIKIT_ECDICT_CSV points at it (skipped otherwise):
//
//	OMNIKIT_ECDICT_CSV=/path/to/ecdict.csv go test -run TestLiveECDICT -v ./internal/tools/devtools/
func TestLiveECDICT(t *testing.T) {
	csvPath := os.Getenv("OMNIKIT_ECDICT_CSV")
	if csvPath == "" {
		t.Skip("OMNIKIT_ECDICT_CSV not set")
	}
	s := newTestService(t)
	os.MkdirAll(s.dictDir(), 0o755)
	start := time.Now()
	n, err := ImportECDICT(context.Background(), csvPath, s.dictDBPath(), nil)
	if err != nil || n < dictMinWords {
		t.Fatal(n, err)
	}
	st, _ := os.Stat(filepath.Join(s.dictDir(), "ecdict.db"))
	t.Logf("imported %d words in %v, db %d bytes", n, time.Since(start), st.Size())
	t0 := time.Now()
	sug, _ := s.DictSuggest("abando", 8)
	t.Logf("suggest %v: %d", time.Since(t0), len(sug))
	t0 = time.Now()
	e, _ := s.DictLookup("abandon")
	t.Logf("lookup %v: %+v", time.Since(t0), e)
	t0 = time.Now()
	zh, _ := s.DictSearchZh("放弃", 30)
	t.Logf("zh %v: %d first=%+v", time.Since(t0), len(zh), zh[:3])
	t0 = time.Now()
	zh, _ = s.DictSearchZh("很少人知道的词汇", 30)
	t.Logf("zh-miss %v: %d", time.Since(t0), len(zh))
	t0 = time.Now()
	sug, _ = s.DictSuggest("a", 12)
	t.Logf("suggest a %v: %d %+v", time.Since(t0), len(sug), sug[:3])
}
