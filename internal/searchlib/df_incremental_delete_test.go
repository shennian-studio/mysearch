package searchlib

import (
	"path/filepath"
	"testing"
)

// 删除只扣减相关词，不让整张词频表失效。
// 依据：df 是"多少条内容含这个词"，删掉 N 条只该把这些词的计数减 N。
func TestDeleteDecrementsDFInPlace(t *testing.T) {
	s := newStoreAt(t, filepath.Join(t.TempDir(), "lib.db"))
	importOne(t, s, "shared keepword", "common body", "https://a.example/1")
	importOne(t, s, "shared goneword", "common body", "https://a.example/2")

	if got := s.DF("shared"); got != 2 {
		t.Fatalf("DF(shared) = %d, want 2", got)
	}
	if got := s.DF("goneword"); got != 1 {
		t.Fatalf("DF(goneword) = %d, want 1", got)
	}

	// 表已就绪；删一条后必须当场扣减，而不是标记失效等下次重算
	if err := s.DeleteByHash(ContentHash("shared goneword", "https://a.example/2", "common body")); err != nil {
		t.Fatalf("DeleteByHash: %v", err)
	}
	s.dfMu.Lock()
	dirty := s.dfDirty
	s.dfMu.Unlock()
	if dirty {
		t.Fatal("删除把词频表标记为失效了 —— 应为增量扣减")
	}
	if got := s.DF("shared"); got != 1 {
		t.Fatalf("删除后 DF(shared) = %d, want 1", got)
	}
	if got := s.DF("goneword"); got != 0 {
		t.Fatalf("删除后 DF(goneword) = %d, want 0", got)
	}
	if got := s.DF("keepword"); got != 1 {
		t.Fatalf("删除后 DF(keepword) = %d, want 1（不该误伤）", got)
	}
}

// 增量扣减后缓存要跟着更新，重启不得因此全量重算。
func TestIncrementalDeleteCacheStaysValid(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lib.db")

	a := newStoreAt(t, path)
	importOne(t, a, "alpha keep", "body", "https://a.example/1")
	importOne(t, a, "beta gone", "body", "https://a.example/2")
	if got := a.DF("beta"); got != 1 {
		t.Fatalf("DF(beta) = %d, want 1", got)
	}
	if err := a.DeleteByHash(ContentHash("beta gone", "https://a.example/2", "body")); err != nil {
		t.Fatalf("DeleteByHash: %v", err)
	}
	_ = a.Close()

	// 重开：缓存 Count 已随删除下调，应直接加载而不是重建
	b := newStoreAt(t, path)
	b.dfMu.Lock()
	dirty, haveDF := b.dfDirty, b.df != nil
	b.dfMu.Unlock()
	if dirty {
		t.Fatal("重开时词频表被判为失效，走了全量重算")
	}
	if !haveDF {
		t.Fatal("重开时没有加载到词频表")
	}
	if got := b.DF("beta"); got != 0 {
		t.Fatalf("重开后 DF(beta) = %d, want 0", got)
	}
	if got := b.DF("alpha"); got != 1 {
		t.Fatalf("重开后 DF(alpha) = %d, want 1", got)
	}
}
