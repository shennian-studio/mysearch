package searchlib

// LookupRanker 注册/回落分支 + Import 补测。

import (
	"testing"

	"mysearch/internal/search"
)

func TestLookupRankerRegistered(t *testing.T) {
	RegisterRanker("my-test-ranker", func(p RankParams) Ranker { return &defaultRanker{p: p} })
	r := LookupRanker("my-test-ranker", DefaultRankParams())
	if r == nil {
		t.Fatal("注册的 ranker 应返回")
	}
	// 未注册名字 → 回落 default
	if r2 := LookupRanker("nope", DefaultRankParams()); r2 == nil {
		t.Fatal("未注册应回落 default")
	}
}

func TestImport(t *testing.T) {
	dir := t.TempDir()
	st, err := New(dir + "/lib.db")
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(st)
	items := []Item{{Title: "T1", URL: "https://a.com/", ContentHash: "h1"}}
	n, err := svc.Import(items)
	if err != nil || n != 1 {
		t.Fatalf("Import: n=%d err=%v", n, err)
	}
	// ImportOutcome
	o := search.Outcome{Results: []search.Result{{Title: "T2", URL: "https://b.com/"}}}
	if n2, err := svc.ImportOutcome(o, "test"); err != nil || n2 == 0 {
		t.Fatalf("ImportOutcome: n=%d err=%v", n2, err)
	}
}
