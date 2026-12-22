package searchlib

import (
	"path/filepath"
	"testing"
)

// TestStartupDoesNotRebuild：索引缺文档时，重启**不得**自动补建（那是重建，分钟级）。
// 这是硬约束：启动路径只做增量清理，补建必须由使用者显式触发。
func TestStartupDoesNotRebuild(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "lib.db")

	a, err := New(path)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	const N = 20
	for i := 0; i < N; i++ {
		ti := "条目" + itoa(i)
		if err := a.Import(Item{
			ContentHash: ContentHash(ti, "u"+itoa(i), "s"),
			Title:       ti, URL: "u" + itoa(i), Snippet: "共同正文", CiteProvider: "t",
		}); err != nil {
			t.Fatalf("Import: %v", err)
		}
	}
	if n, _ := a.index.DocCount(); n != N {
		t.Fatalf("初始索引文档数 = %d, want %d", n, N)
	}
	// 从倒排里删掉 5 条，模拟"索引缺文档"（SQLite 里还在）
	for i := 0; i < 5; i++ {
		ti := "条目" + itoa(i)
		h := ContentHash(ti, "u"+itoa(i), "s")
		if err := a.index.Delete(h); err != nil {
			t.Fatalf("index.Delete: %v", err)
		}
	}
	if n, _ := a.index.DocCount(); n != N-5 {
		t.Fatalf("制造缺失后文档数 = %d, want %d", n, N-5)
	}
	_ = a.Close()

	// 重开：startupReconcile 只清残留，不应补建这 5 条
	b, err := New(path)
	if err != nil {
		t.Fatalf("New(重开): %v", err)
	}
	defer b.Close()
	n, _ := b.index.DocCount()
	if n != N-5 {
		t.Fatalf("启动后文档数 = %d, want %d —— 启动路径偷偷重建了索引", n, N-5)
	}
	// SQLite 里数据必须完好（缺的只是索引，不是数据）
	if total, err := b.Stats(); err != nil || total != N {
		t.Fatalf("SQLite 行数 = %d, want %d (err=%v)", total, N, err)
	}
}

// TestExplicitResyncFillsGap：显式 Resync 才补建缺失文档，且报告补了多少。
func TestExplicitResyncFillsGap(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "lib.db")

	a, err := New(path)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	const N = 12
	for i := 0; i < N; i++ {
		ti := "显式" + itoa(i)
		if err := a.Import(Item{
			ContentHash: ContentHash(ti, "u"+itoa(i), "s"),
			Title:       ti, URL: "u" + itoa(i), Snippet: "正文", CiteProvider: "t",
		}); err != nil {
			t.Fatalf("Import: %v", err)
		}
	}
	for i := 0; i < 4; i++ {
		ti := "显式" + itoa(i)
		if err := a.index.Delete(ContentHash(ti, "u"+itoa(i), "s")); err != nil {
			t.Fatalf("index.Delete: %v", err)
		}
	}

	res, err := a.Resync()
	if err != nil {
		t.Fatalf("Resync: %v", err)
	}
	if res.Added != 4 {
		t.Fatalf("Resync 补建 %d 条, want 4", res.Added)
	}
	if n, _ := a.index.DocCount(); n != N {
		t.Fatalf("Resync 后文档数 = %d, want %d", n, N)
	}
}

// TestResyncRemovesOrphans：Resync 仍要清理 bleve 里 SQLite 已无的残留。
func TestResyncRemovesOrphans(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "lib.db")

	a, err := New(path)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer a.Close()
	if err := a.Import(Item{
		ContentHash: ContentHash("保留", "u1", "s"),
		Title:       "保留", URL: "u1", Snippet: "正文", CiteProvider: "t",
	}); err != nil {
		t.Fatalf("Import: %v", err)
	}
	// 往倒排塞一条 SQLite 里没有的孤儿
	if err := a.index.Index("orphan-hash-xyz", map[string]any{"title": "孤儿", "snippet": "x"}); err != nil {
		t.Fatalf("index.Index: %v", err)
	}
	res, err := a.Resync()
	if err != nil {
		t.Fatalf("Resync: %v", err)
	}
	if res.Removed != 1 {
		t.Fatalf("Resync 清理残留 %d 条, want 1", res.Removed)
	}
	if n, _ := a.index.DocCount(); n != 1 {
		t.Fatalf("Resync 后文档数 = %d, want 1", n)
	}
}
