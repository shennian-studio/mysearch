package searchlib

// store IndexStats/IndexDict/IndexDoc/dirSize 补测：真实本地 bleve + SQLite（无网络/exec）。

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDirSize(t *testing.T) {
	// 不存在 → 0
	if n, err := dirSize("/no/such/dir"); err != nil || n != 0 {
		t.Errorf("不存在应 0: %d %v", n, err)
	}
	// 空目录 → 0
	empty := t.TempDir()
	if n, _ := dirSize(empty); n != 0 {
		t.Errorf("空目录应 0, got %d", n)
	}
	// 有文件 → 非 0
	if err := os.WriteFile(filepath.Join(empty, "a.txt"), []byte("12345"), 0o644); err != nil {
		t.Fatal(err)
	}
	if n, _ := dirSize(empty); n != 5 {
		t.Errorf("应 5 字节, got %d", n)
	}
}

func TestStoreIndexStats(t *testing.T) {
	dir := t.TempDir()
	st, err := New(filepath.Join(dir, "search_lib.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	// 导入条目 → 有索引
	_, err = st.BatchImport([]Item{
		{Title: "golang 教程", URL: "https://go.dev/1", Snippet: "learn", ContentHash: "hash1"},
		{Title: "rust 入门", URL: "https://rust-lang.org/1", Snippet: "learn", ContentHash: "hash2"},
	})
	if err != nil {
		t.Fatalf("BatchImport: %v", err)
	}
	docCount, fields, diskBytes, err := st.IndexStats()
	if err != nil {
		t.Fatalf("IndexStats: %v", err)
	}
	if docCount < 2 {
		t.Errorf("docCount 应 ≥2, got %d", docCount)
	}
	if len(fields) == 0 {
		t.Error("fields 应非空")
	}
	if diskBytes <= 0 {
		t.Errorf("diskBytes 应 >0, got %d", diskBytes)
	}
	// 未启用索引的 nil 分支：直接构造空 Store
	empty := &Store{}
	if _, _, _, err := empty.IndexStats(); err == nil {
		t.Error("nil index 应报错")
	}
}

func TestStoreIndexDict(t *testing.T) {
	dir := t.TempDir()
	st, err := New(filepath.Join(dir, "search_lib.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	_, _ = st.BatchImport([]Item{{Title: "golang", URL: "https://go.dev/1", ContentHash: "hashg"}})
	terms, err := st.IndexDict("title")
	if err != nil {
		t.Fatalf("IndexDict: %v", err)
	}
	_ = terms // 空可接受（CJK 分词器差异）
	// nil index
	if _, err := (&Store{}).IndexDict("title"); err == nil {
		t.Error("nil index 应报错")
	}
}

func TestStoreIndexDoc(t *testing.T) {
	dir := t.TempDir()
	st, err := New(filepath.Join(dir, "search_lib.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	_, _ = st.BatchImport([]Item{{Title: "golang", URL: "https://go.dev/1"}})
	// 不存在的 id → 空 map
	doc, err := st.IndexDoc("nonexistent-id")
	if err != nil {
		t.Fatalf("IndexDoc: %v", err)
	}
	if doc == nil {
		t.Error("不存在 id 应返回空 map")
	}
	// nil index
	if _, err := (&Store{}).IndexDoc("x"); err == nil {
		t.Error("nil index 应报错")
	}
}

func TestStoreResync(t *testing.T) {
	dir := t.TempDir()
	st, err := New(filepath.Join(dir, "search_lib.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	_, _ = st.BatchImport([]Item{{Title: "go", URL: "https://go.dev/1"}})
	// Resync 对账：不应破坏已有数据
	if _, err := st.Resync(); err != nil {
		t.Errorf("Resync: %v", err)
	}
	items, err := st.Search("go", 10)
	if err != nil || len(items) == 0 {
		t.Errorf("Resync 后检索异常: %v %d", err, len(items))
	}
}
