// Package searchlib 测试。
package searchlib

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStoreImportAndSearch(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "search_lib.db")

	store, err := New(path)
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	defer store.Close()

	it := Item{
		ContentHash:    ContentHash("测试标题", "https://example.com/a", "这是摘要"),
		Title:          "测试标题",
		URL:            "https://example.com/a",
		DisplayURL:     "example.com/a",
		Snippet:        "这是摘要",
		Position:       1,
		Score:          0.9,
		PublishedAt:    NowMilli(),
		FaviconURL:     "https://example.com/favicon.ico",
		MetaAuthor:     "作者",
		MetaLanguage:   "zh",
		MetaSourceType: "web",
		MetaImageURL:   "https://example.com/img.png",
		CiteProvider:   "baidu-moli",
		CiteRetrievedAt: NowMilli(),
		CiteRank:       1,
		ProviderRaw:    `{"raw":true}`,
		CreatedAt:      NowMilli(),
		UpdatedAt:      NowMilli(),
	}

	if err := store.Import(it); err != nil {
		t.Fatalf("import: %v", err)
	}

	// 重复导入同一 content_hash，应更新不报错
	it2 := it
	it2.Score = 0.8
	it2.Snippet = "更新后的摘要"
	if err := store.Import(it2); err != nil {
		t.Fatalf("import dup: %v", err)
	}

	// 检索
	results, err := store.Search("测试", 5)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("want 1 result, got %d", len(results))
	}
	if results[0].Title != "测试标题" {
		t.Fatalf("title mismatch: %s", results[0].Title)
	}
	if results[0].Score != 0.8 {
		t.Fatalf("score mismatch: %f", results[0].Score)
	}

	// 按 hash 精确查找
	got, err := store.GetByHash(it.ContentHash)
	if err != nil {
		t.Fatalf("get by hash: %v", err)
	}
	if got.Snippet != "更新后的摘要" {
		t.Fatalf("snippet not updated: %s", got.Snippet)
	}

	// 命中记录
	if err := store.RecordHit(results[0].ID); err != nil {
		t.Fatalf("record hit: %v", err)
	}

	// 统计
	n, err := store.Stats()
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	if n != 1 {
		t.Fatalf("stats count: %d", n)
	}

	_ = os.Remove(path)
}

func TestStoreBatchImport(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "search_lib.db")

	store, err := New(path)
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	defer store.Close()

	items := []Item{
		{
			ContentHash:   ContentHash("标题A", "https://a.com", "摘要A"),
			Title:         "标题A",
			URL:           "https://a.com",
			DisplayURL:    "a.com",
			Snippet:       "摘要A",
			CiteProvider:  "provider-x",
			CiteRetrievedAt: NowMilli(),
			CreatedAt:     NowMilli(),
			UpdatedAt:     NowMilli(),
		},
		{
			ContentHash:   ContentHash("标题B", "https://b.com", "摘要B"),
			Title:         "标题B",
			URL:           "https://b.com",
			DisplayURL:    "b.com",
			Snippet:       "摘要B",
			CiteProvider:  "provider-x",
			CiteRetrievedAt: NowMilli(),
			CreatedAt:     NowMilli(),
			UpdatedAt:     NowMilli(),
		},
	}

	n, err := store.BatchImport(items)
	if err != nil {
		t.Fatalf("batch import: %v", err)
	}
	if n != 2 {
		t.Fatalf("want 2 imported, got %d", n)
	}

	results, err := store.Search("标题", 10)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("want 2 results, got %d", len(results))
	}
}
