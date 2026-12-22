package searchlib

import (
	"path/filepath"
	"testing"
)

// Dedup 后，保留的那一条必须仍然能搜到。
// 回归用例：曾经的 bug 是按 content_hash 无脑删索引文档，
// 而幸存行用的是同一个 hash，导致去重后该条搜不到。
func TestDedupKeepsIndexEntryForSurvivor(t *testing.T) {
	s, err := New(filepath.Join(t.TempDir(), "lib.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	it := Item{ContentHash: ContentHash("去重标题", "https://ex.com/d", "去重正文"),
		Title: "去重标题", URL: "https://ex.com/d", Snippet: "去重正文", CiteProvider: "t"}
	// 两次独立 Import，同 content_hash → 两行（纯插入不做全库去重）
	if err := s.Import(it); err != nil {
		t.Fatalf("Import1: %v", err)
	}
	if err := s.Import(it); err != nil {
		t.Fatalf("Import2: %v", err)
	}

	rows0, _ := s.Stats()
	docs0, _ := s.index.DocCount()
	pre, _ := s.Search("去重标题", 5)
	t.Logf("dedup 前: 行=%d 索引=%d 可搜=%d", rows0, docs0, len(pre))

	n, err := s.Dedup()
	if err != nil {
		t.Fatalf("Dedup: %v", err)
	}
	rows, _ := s.Stats()
	docs, _ := s.index.DocCount()
	post, _ := s.Search("去重标题", 5)
	t.Logf("Dedup 删 %d 行 → 行=%d 索引=%d 可搜=%d", n, rows, docs, len(post))

	if rows != 1 {
		t.Fatalf("行数=%d, want 1", rows)
	}
	if docs != 1 {
		t.Fatalf("索引文档=%d, want 1 —— 幸存行索引被误删", docs)
	}
	if len(post) == 0 {
		t.Fatal("dedup 后搜不到保留下来的那一条")
	}
}
