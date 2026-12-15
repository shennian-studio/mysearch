// Package searchlib 测试。
package searchlib

import (
	"os"
	"path/filepath"
	"testing"

	"mysearch/internal/search"
)

func TestImportFromSearchOutcomeWithinBatchDedup(t *testing.T) {
	// 同批完全一致（同标题+URL+摘要）→ 合并为 1
	out := search.Outcome{Results: []search.Result{
		{Title: "a", URL: "https://same.com/1", Snippet: "s1"},
		{Title: "a", URL: "https://same.com/1", Snippet: "s1"},
	}}
	items := ImportFromSearchOutcome(out, "test-provider")
	if len(items) != 1 {
		t.Fatalf("exact duplicate within batch: expected 1 item, got %d", len(items))
	}
	// 同 URL 不同摘要 = 不同快照，各有信息 → 不合并
	out2 := search.Outcome{Results: []search.Result{
		{Title: "a", URL: "https://same.com/1", Snippet: "s1"},
		{Title: "a", URL: "https://same.com/1", Snippet: "s2"},
	}}
	items2 := ImportFromSearchOutcome(out2, "test-provider")
	if len(items2) != 2 {
		t.Fatalf("different snapshots must NOT collapse, got %d", len(items2))
	}
}

func TestStoreImportAndSearch(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "search_lib.db")

	store, err := New(path)
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	defer store.Close()

	it := Item{
		ContentHash:     ContentHash("测试标题", "https://example.com/a", "这是摘要"),
		Title:           "测试标题",
		URL:             "https://example.com/a",
		Snippet:         "这是摘要",
		Position:        1,
		PublishedAt:     NowMilli(),
		MetaSourceType:  "web",
		CiteProvider:    "baidu-moli",
		CiteRetrievedAt: NowMilli(),
		CiteRank:        1,
		CreatedAt:       NowMilli(),
		UpdatedAt:       NowMilli(),
	}

	if err := store.Import(it); err != nil {
		t.Fatalf("import: %v", err)
	}

	// 重复导入同一 content_hash，不去重，应插入新行
	it2 := it
	it2.Snippet = "更新后的摘要"
	if err := store.Import(it2); err != nil {
		t.Fatalf("import dup: %v", err)
	}

	// 检索：不去重，应返回 2 条
	results, err := store.Search("测试", 5)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("want 2 results, got %d", len(results))
	}
	if results[0].Title != "测试标题" {
		t.Fatalf("title mismatch: %s", results[0].Title)
	}

	// 按 hash 精确查找：不去重后可能返回多行中的任意一条
	got, err := store.GetByHash(it.ContentHash)
	if err != nil {
		t.Fatalf("get by hash: %v", err)
	}
	if got.Title != "测试标题" {
		t.Fatalf("title mismatch: %s", got.Title)
	}

	// 命中记录：按 ID 定位
	if err := store.RecordHit(results[0].ID); err != nil {
		t.Fatalf("record hit: %v", err)
	}

	// 统计：不去重，两条记录
	n, err := store.Stats()
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	if n != 2 {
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
			ContentHash:     ContentHash("标题A", "https://a.com", "摘要A"),
			Title:           "标题A",
			URL:             "https://a.com",
			Snippet:         "摘要A",
			CiteProvider:    "provider-x",
			CiteRetrievedAt: NowMilli(),
			CreatedAt:       NowMilli(),
			UpdatedAt:       NowMilli(),
		},
		{
			ContentHash:     ContentHash("标题B", "https://b.com", "摘要B"),
			Title:           "标题B",
			URL:             "https://b.com",
			Snippet:         "摘要B",
			CiteProvider:    "provider-x",
			CiteRetrievedAt: NowMilli(),
			CreatedAt:       NowMilli(),
			UpdatedAt:       NowMilli(),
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

func TestStrToMilli(t *testing.T) {
	// 各种格式都应解析出与 time.Parse 一致的时间
	parsed := []string{
		"2026-12-14T10:00:00Z",
		"2026-12-14T10:00:00+08:00",
		"2026-12-14T18:00:00",
		"2026-12-14 10:00:00",
		"2026-12-14",
	}
	for _, in := range parsed {
		if got := strToMilli(in); got == 0 {
			t.Errorf("strToMilli(%q) = 0, want non-zero", in)
		}
	}
	// 无法解析的返回 0
	for _, in := range []string{"", "not-a-date", "  "} {
		if got := strToMilli(in); got != 0 {
			t.Errorf("strToMilli(%q) = %d, want 0", in, got)
		}
	}
	// 同一天不同写法，应得到一致的结果
	if a := strToMilli("2026-12-14T10:00:00Z"); a != strToMilli("2026-12-14T10:00:00+00:00") {
		t.Errorf("same instant, different formats should parse equal")
	}
}

func TestRecordHitsBatch(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "search_lib.db")

	store, err := New(path)
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	defer store.Close()

	items := []Item{
		{ContentHash: ContentHash("标题A", "https://a.com", "摘要A"), Title: "标题A", URL: "https://a.com", Snippet: "摘要A", CiteProvider: "x", CiteRetrievedAt: NowMilli(), CreatedAt: NowMilli(), UpdatedAt: NowMilli()},
		{ContentHash: ContentHash("标题B", "https://b.com", "摘要B"), Title: "标题B", URL: "https://b.com", Snippet: "摘要B", CiteProvider: "x", CiteRetrievedAt: NowMilli(), CreatedAt: NowMilli(), UpdatedAt: NowMilli()},
	}
	if _, err := store.BatchImport(items); err != nil {
		t.Fatalf("batch import: %v", err)
	}

	// 全部命中一次
	results, _ := store.Search("标题", 10)
	ids := make([]int64, 0, len(results))
	for _, r := range results {
		ids = append(ids, r.ID)
	}
	if err := store.RecordHits(ids); err != nil {
		t.Fatalf("record hits batch: %v", err)
	}

	// 按 ID 查询验证命中计数（不去重后同一 hash 可能多行，按 ID 定位）
	if len(ids) > 0 {
		got, err := store.GetByID(ids[0])
		if err != nil {
			t.Fatalf("get by id: %v", err)
		}
		if got.HitCount != 1 {
			t.Fatalf("hit_count want 1, got %d", got.HitCount)
		}
		if got.LastHitAt == 0 {
			t.Fatalf("last_hit_at not set")
		}
	}
}
