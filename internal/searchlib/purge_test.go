package searchlib

import (
	"testing"
)

// newTestStore 建一个临时库，测试结束自动关闭清理。
func newTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := New(t.TempDir() + "/lib.db")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// seed 插入 n 条指定 query 的条目，返回写入条数。
func seed(t *testing.T, s *Store, query string, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		it := Item{
			ContentHash:  ContentHash(query+"title"+itoa(i), "https://ex.com/"+query+"/"+itoa(i), "snip"),
			Title:        query + " title " + itoa(i),
			URL:          "https://ex.com/" + query + "/" + itoa(i),
			Snippet:      "snip",
			CiteProvider: "test",
			Query:        query,
		}
		if err := s.Import(it); err != nil {
			t.Fatalf("Import: %v", err)
		}
	}
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var b []byte
	for i > 0 {
		b = append([]byte{byte('0' + i%10)}, b...)
		i /= 10
	}
	return string(b)
}

func countAll(t *testing.T, s *Store) int64 {
	t.Helper()
	n, err := s.Stats()
	if err != nil {
		t.Fatalf("Stats: %v", err)
	}
	return n
}

func TestPurgeFilterEmptyRejected(t *testing.T) {
	s := newTestStore(t)
	seed(t, s, "test", 3)
	if _, err := s.Purge(PurgeFilter{}, false); err == nil {
		t.Fatal("空条件应报错，不能无差别清库")
	}
	if got := countAll(t, s); got != 3 {
		t.Errorf("拒绝后条数不应变化，got %d", got)
	}
}

func TestPurgeDryRunDoesNotDelete(t *testing.T) {
	s := newTestStore(t)
	seed(t, s, "test", 5)
	seed(t, s, "keep", 2)

	res, err := s.Purge(PurgeFilter{Query: "test"}, true)
	if err != nil {
		t.Fatalf("Purge dry: %v", err)
	}
	if res.Matched != 5 {
		t.Errorf("命中数应为 5, got %d", res.Matched)
	}
	if res.Deleted != 0 {
		t.Errorf("dry-run 不应删除, got %d", res.Deleted)
	}
	if !res.DryRun {
		t.Error("DryRun 标记应为 true")
	}
	if len(res.Sample) == 0 {
		t.Error("应返回样本供确认")
	}
	if got := countAll(t, s); got != 7 {
		t.Errorf("dry-run 后条数应仍为 7, got %d", got)
	}
}

func TestPurgeByQuery(t *testing.T) {
	s := newTestStore(t)
	seed(t, s, "test", 5)
	seed(t, s, "keep", 2)

	res, err := s.Purge(PurgeFilter{Query: "test"}, false)
	if err != nil {
		t.Fatalf("Purge: %v", err)
	}
	if res.Deleted != 5 {
		t.Errorf("应删 5 条, got %d", res.Deleted)
	}
	if got := countAll(t, s); got != 2 {
		t.Errorf("剩余应为 2, got %d", got)
	}
}

func TestPurgeByProvider(t *testing.T) {
	s := newTestStore(t)
	for i := 0; i < 3; i++ {
		_ = s.Import(Item{
			ContentHash: ContentHash("a"+itoa(i), "https://a/"+itoa(i), "s"),
			Title:       "a" + itoa(i), URL: "https://a/" + itoa(i),
			Snippet: "s", CiteProvider: "duckduckgo", Query: "q1",
		})
	}
	for i := 0; i < 2; i++ {
		_ = s.Import(Item{
			ContentHash: ContentHash("b"+itoa(i), "https://b/"+itoa(i), "s"),
			Title:       "b" + itoa(i), URL: "https://b/" + itoa(i),
			Snippet: "s", CiteProvider: "bing", Query: "q2",
		})
	}
	res, err := s.Purge(PurgeFilter{Provider: "duckduckgo"}, false)
	if err != nil {
		t.Fatalf("Purge: %v", err)
	}
	if res.Deleted != 3 {
		t.Errorf("应删 3 条, got %d", res.Deleted)
	}
	if got := countAll(t, s); got != 2 {
		t.Errorf("剩余应为 2, got %d", got)
	}
}

func TestPurgeTimeRange(t *testing.T) {
	s := newTestStore(t)
	seed(t, s, "old", 2)
	// 把这两条的时间改到很久以前
	old := NowMilli() - 10*24*3600*1000
	if _, err := s.db.Exec(`UPDATE search_lib SET created_at=?`, old); err != nil {
		t.Fatalf("update: %v", err)
	}
	seed(t, s, "new", 3)

	res, err := s.Purge(PurgeFilter{BeforeMilli: NowMilli() - 24*3600*1000}, false)
	if err != nil {
		t.Fatalf("Purge: %v", err)
	}
	if res.Deleted != 2 {
		t.Errorf("应删 2 条旧数据, got %d", res.Deleted)
	}
	if got := countAll(t, s); got != 3 {
		t.Errorf("剩余应为 3, got %d", got)
	}
}

func TestPurgePartialHashKeepsIndex(t *testing.T) {
	// 同一内容 hash 有两行（同标题/URL/摘要），只按 query 删其中一行，
	// 索引文档必须保留，否则剩下的那行搜不到。
	s := newTestStore(t)
	common := Item{
		ContentHash: ContentHash("same", "https://same.com/", "snip"),
		Title:       "same title", URL: "https://same.com/", Snippet: "snip",
		CiteProvider: "test",
	}
	a := common
	a.Query = "q-del"
	b := common
	b.Query = "q-keep"
	if err := s.Import(a); err != nil {
		t.Fatal(err)
	}
	if err := s.Import(b); err != nil {
		t.Fatal(err)
	}
	res, err := s.Purge(PurgeFilter{Query: "q-del"}, false)
	if err != nil {
		t.Fatalf("Purge: %v", err)
	}
	if res.Deleted != 1 {
		t.Errorf("应删 1 条, got %d", res.Deleted)
	}
	if res.Kept != 1 {
		t.Errorf("应有 1 个 hash 索引被保留, got %d", res.Kept)
	}
	// 剩下的那行应仍可检索
	items, err := s.Search("same", 10)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(items) == 0 {
		t.Error("剩余行应仍可被检索到（索引未被误删）")
	}
}

func TestPurgeRemovesIndexWhenHashGone(t *testing.T) {
	s := newTestStore(t)
	seed(t, s, "gone", 3)
	res, err := s.Purge(PurgeFilter{Query: "gone"}, false)
	if err != nil {
		t.Fatalf("Purge: %v", err)
	}
	if res.Deleted != 3 {
		t.Errorf("应删 3 条, got %d", res.Deleted)
	}
	if res.Kept != 0 {
		t.Errorf("hash 全部消失，不应有保留索引, got %d", res.Kept)
	}
	items, err := s.Search("gone", 10)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(items) != 0 {
		t.Errorf("删净后不应再检索到, got %d", len(items))
	}
}

func TestDedupPreviewDoesNotDelete(t *testing.T) {
	s := newTestStore(t)
	it := Item{
		ContentHash: ContentHash("dup", "https://dup.com/", "s"),
		Title:       "dup", URL: "https://dup.com/", Snippet: "s",
		CiteProvider: "test", Query: "q",
	}
	for i := 0; i < 3; i++ {
		if err := s.Import(it); err != nil {
			t.Fatal(err)
		}
	}
	n, err := s.DedupPreview()
	if err != nil {
		t.Fatalf("DedupPreview: %v", err)
	}
	if n != 2 {
		t.Errorf("应预览出 2 条重复, got %d", n)
	}
	if got := countAll(t, s); got != 3 {
		t.Errorf("预览不应删除, got %d", got)
	}
	// 真正去重
	deleted, err := s.Dedup()
	if err != nil {
		t.Fatalf("Dedup: %v", err)
	}
	if deleted != 2 {
		t.Errorf("应删 2 条, got %d", deleted)
	}
	if got := countAll(t, s); got != 1 {
		t.Errorf("去重后应剩 1 条, got %d", got)
	}
}

func TestVacuumReturnsSizes(t *testing.T) {
	s := newTestStore(t)
	seed(t, s, "bulk", 50)
	before, after, err := s.Vacuum()
	if err != nil {
		t.Fatalf("Vacuum: %v", err)
	}
	if before <= 0 {
		t.Errorf("before 应大于 0, got %d", before)
	}
	if after <= 0 {
		t.Errorf("after 应大于 0, got %d", after)
	}
	// 数据不应受影响
	if got := countAll(t, s); got != 50 {
		t.Errorf("Vacuum 不应改变数据, got %d", got)
	}
}

func TestVacuumAfterPurgeShrinks(t *testing.T) {
	s := newTestStore(t)
	seed(t, s, "big", 200)
	beforePurge := s.fileSize()
	if _, err := s.Purge(PurgeFilter{Query: "big"}, false); err != nil {
		t.Fatalf("Purge: %v", err)
	}
	before, after, err := s.Vacuum()
	if err != nil {
		t.Fatalf("Vacuum: %v", err)
	}
	if before != beforePurge && before <= 0 {
		t.Errorf("Vacuum before 应反映当前文件大小, got %d", before)
	}
	if after > before {
		t.Errorf("Vacuum 后不应变大: before=%d after=%d", before, after)
	}
}

func TestResyncRestoresIndex(t *testing.T) {
	s := newTestStore(t)
	seed(t, s, "resync", 3)
	// 手动删掉 bleve 索引文档，模拟索引丢失
	for i := 0; i < 3; i++ {
		h := ContentHash("resync"+"title"+itoa(i), "https://ex.com/resync/"+itoa(i), "snip")
		if err := s.index.Delete(h); err != nil {
			t.Fatalf("delete index: %v", err)
		}
	}
	if _, err := s.Resync(); err != nil {
		t.Fatalf("Resync: %v", err)
	}
	items, err := s.Search("resync", 10)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(items) == 0 {
		t.Error("Resync 后应能重新检索到")
	}
}
