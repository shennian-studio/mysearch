package memory

import (
	"path/filepath"
	"strings"
	"testing"
)

func newStore(t *testing.T) *Store {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "m.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func TestSemanticKeyStable(t *testing.T) {
	a := SemanticKey("Go 语言", nil)
	b := SemanticKey("  go 语言  ", nil)
	if a != b {
		t.Errorf("same query should give same key: %s vs %s", a, b)
	}
	if len(a) != 64 {
		t.Errorf("key should be sha256 hex (64), got %d", len(a))
	}
}

func TestSemanticKeyNormalizesPunctuation(t *testing.T) {
	a := SemanticKey("go语言教程", nil)
	b := SemanticKey("go语言教程。", nil)
	if a != b {
		t.Error("trailing punctuation should be ignored")
	}
}

func TestSemanticKeyDiffersByProvider(t *testing.T) {
	a := SemanticKey("go", map[string]string{"t": "bing"})
	b := SemanticKey("go", map[string]string{"t": "baidu"})
	if a == b {
		t.Error("different provider should produce different key")
	}
}

func TestSemanticKeyExtraOrderIndependent(t *testing.T) {
	a := SemanticKey("go", map[string]string{"x": "1", "y": "2"})
	b := SemanticKey("go", map[string]string{"y": "2", "x": "1"})
	if a != b {
		t.Error("extra map order should not affect key")
	}
}

func TestTokenizeCJK(t *testing.T) {
	got := tokenizeCJK("Go语言教程")
	if !strings.Contains(got, "语言") && !strings.Contains(got, "语") {
		t.Errorf("CJK should be split per char, got %q", got)
	}
	if !strings.Contains(got, "go") {
		t.Errorf("ascii words kept whole, got %q", got)
	}
}

func TestSaveAndLookup(t *testing.T) {
	st := newStore(t)
	key := SemanticKey("go 语言", nil)
	payload := `{"results":[{"title":"Go 官网","url":"https://go.dev"}],"provider":"bing"}`
	if err := st.Save(key, "go 语言", "bing", payload, `{"raw":1}`, 90); err != nil {
		t.Fatalf("save: %v", err)
	}
	got, ok := st.Lookup(key)
	if !ok {
		t.Fatal("lookup should hit")
	}
	if len(got.Results) != 1 || got.Results[0].URL != "https://go.dev" {
		t.Errorf("unexpected outcome: %+v", got)
	}
}

func TestLookupMiss(t *testing.T) {
	st := newStore(t)
	if _, ok := st.Lookup(SemanticKey("never saved", nil)); ok {
		t.Error("lookup on empty store should miss")
	}
}

func TestLookupUpdatesHitCount(t *testing.T) {
	st := newStore(t)
	key := SemanticKey("go", nil)
	_ = st.Save(key, "go", "bing", `{"results":[]}`, "{}", 80)
	for i := 0; i < 3; i++ {
		st.Lookup(key)
	}
	hits := st.SearchFTS("go", 10)
	if len(hits) == 0 {
		t.Fatal("should find saved entry")
	}
	if hits[0].HitCount < 3 {
		t.Errorf("hit_count should increase, got %d", hits[0].HitCount)
	}
}

func TestSearchFTS(t *testing.T) {
	st := newStore(t)
	_ = st.Save(SemanticKey("golang 教程", nil), "golang 教程", "bing", `{"results":[]}`, "{}", 90)
	_ = st.Save(SemanticKey("rust 教程", nil), "rust 教程", "bing", `{"results":[]}`, "{}", 90)
	hits := st.SearchFTS("golang", 10)
	if len(hits) == 0 {
		t.Fatal("FTS should find golang entry")
	}
	out, _, _ := st.ByID(hits[0].ID)
	if out == nil {
		t.Errorf("hit should resolve to an outcome: %+v", hits[0])
	}
}

func TestSearchFTSChinese(t *testing.T) {
	st := newStore(t)
	_ = st.Save(SemanticKey("语言教程", nil), "语言教程", "bing", `{"results":[]}`, "{}", 90)
	if hits := st.SearchFTS("语言", 10); len(hits) == 0 {
		t.Error("FTS should support CJK query")
	}
}

func TestStatsAndRecent(t *testing.T) {
	st := newStore(t)
	_ = st.Save(SemanticKey("a", nil), "a", "bing", `{"results":[]}`, "{}", 80)
	_ = st.Save(SemanticKey("b", nil), "b", "bing", `{"results":[]}`, "{}", 80)
	n, err := st.Stats()
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	if n != 2 {
		t.Errorf("stats count = %d, want 2", n)
	}
	recent, err := st.Recent(10)
	if err != nil {
		t.Fatalf("recent: %v", err)
	}
	if len(recent) != 2 {
		t.Errorf("recent len = %d, want 2", len(recent))
	}
}
