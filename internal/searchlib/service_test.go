package searchlib

// LibService 门面层测试（Import/Search/GetByHash/Stats/ToResult）+ Store 关键操作。
// 用真实 SQLite（临时目录），不依赖网络。

import (
	"path/filepath"
	"strings"
	"testing"

	"mysearch/internal/search"
)

// rankerFunc 用函数实现 Ranker 接口（测试便捷）
type rankerFunc func(items []Item, now int64) []Item

func (f rankerFunc) Rank(items []Item, now int64) []Item { return f(items, now) }

func newSvc(t *testing.T) (*LibService, *Store) {
	t.Helper()
	dir := t.TempDir()
	st, err := New(filepath.Join(dir, "search_lib.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	return NewService(st), st
}

func sampleOutcome() search.Outcome {
	return search.Outcome{
		Query: "golang",
		Results: []search.Result{
			{Title: "Go 官方文档", URL: "https://go.dev/doc", Snippet: "教程", Engine: "bing", Position: 1},
			{Title: "Go 博客", URL: "https://go.dev/blog", Snippet: "新闻", Engine: "bing", Position: 2},
		},
	}
}

func TestServiceImportAndSearch(t *testing.T) {
	svc, _ := newSvc(t)
	n, err := svc.ImportOutcome(sampleOutcome(), "bing")
	if err != nil {
		t.Fatalf("导入失败: %v", err)
	}
	if n != 2 {
		t.Errorf("导入条数 = %d, want 2", n)
	}
	// 检索（bleve 不可用时退回 LIKE）
	items, err := svc.Search("Go", 10)
	if err != nil {
		t.Fatalf("检索失败: %v", err)
	}
	if len(items) == 0 {
		t.Fatal("应能检索到刚导入的条目")
	}
}

func TestServiceImportSkipsEmpty(t *testing.T) {
	svc, _ := newSvc(t)
	// 无标题的结果应被跳过
	out := search.Outcome{Query: "q", Results: []search.Result{
		{Title: "", URL: "https://x.com"},
		{Title: "有标题", URL: "https://y.com"},
	}}
	n, err := svc.ImportOutcome(out, "bing")
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("应只导入 1 条（无标题的跳过），实际 %d", n)
	}
}

func TestServiceImportSkipsInvalidURL(t *testing.T) {
	svc, _ := newSvc(t)
	// URL 为字符串 "null" 的脏数据应被跳过（不入库）
	out := search.Outcome{Query: "q", Results: []search.Result{
		{Title: "脏数据", URL: "null"},
		{Title: "正常", URL: "https://ok.com"},
	}}
	n, err := svc.ImportOutcome(out, "bing")
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("脏 URL 应被跳过，实际导入 %d", n)
	}
}

func TestServiceGetByHash(t *testing.T) {
	svc, _ := newSvc(t)
	if _, err := svc.ImportOutcome(sampleOutcome(), "bing"); err != nil {
		t.Fatal(err)
	}
	hash := ContentHash("Go 官方文档", "https://go.dev/doc", "教程")
	it, err := svc.GetByHash(hash)
	if err != nil {
		t.Fatalf("GetByHash 失败: %v", err)
	}
	if it == nil {
		t.Fatal("应找到条目")
	}
	if it.Title != "Go 官方文档" {
		t.Errorf("title = %q", it.Title)
	}
	// 不存在的 hash
	if got, err := svc.GetByHash("nonexistent-hash"); err == nil && got != nil {
		t.Error("不存在的 hash 应返回 nil")
	}
}

func TestServiceStats(t *testing.T) {
	svc, _ := newSvc(t)
	if _, err := svc.ImportOutcome(sampleOutcome(), "bing"); err != nil {
		t.Fatal(err)
	}
	n, err := svc.Stats()
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Errorf("条目数 = %d, want 2", n)
	}
}

func TestServiceStoreAccessor(t *testing.T) {
	svc, st := newSvc(t)
	if svc.Store() != st {
		t.Error("Store() 应返回底层 store")
	}
}

func TestItemToResult(t *testing.T) {
	it := Item{
		ContentHash: "h1", Title: "标题", URL: "https://x.com",
		Snippet: "摘要", Position: 3, CiteProvider: "bing",
	}
	r := it.ToResult(0)
	if r.Title != "标题" || r.URL != "https://x.com" || r.Snippet != "摘要" {
		t.Errorf("ToResult 字段异常: %+v", r)
	}
	if r.Engine != "bing" {
		t.Errorf("engine = %q（应取自 CiteProvider）", r.Engine)
	}
	if r.Position != 3 {
		t.Errorf("position = %d, want 3", r.Position)
	}
}

func TestStoreJournalMode(t *testing.T) {
	_, st := newSvc(t)
	mode := st.JournalMode()
	if mode == "" {
		t.Error("journal 模式不应为空")
	}
	// 切到 wal 再切回
	if _, err := st.SetJournalMode("wal"); err != nil {
		t.Fatalf("切 WAL 失败: %v", err)
	}
	if got := st.JournalMode(); got != "wal" {
		t.Errorf("journal = %q, want wal", got)
	}
	// 非法模式应报错
	if _, err := st.SetJournalMode("bogus-mode"); err == nil {
		t.Error("非法 journal 模式应报错")
	}
}

func TestStoreDeleteByHash(t *testing.T) {
	_, st := newSvc(t)
	if _, err := st.BatchImport(ImportFromSearchOutcome(sampleOutcome(), "bing")); err != nil {
		t.Fatal(err)
	}
	hash := ContentHash("Go 官方文档", "https://go.dev/doc", "教程")
	if err := st.DeleteByHash(hash); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	// 条目应减少
	after, _ := st.Stats()
	if after != 1 {
		t.Errorf("删除后应剩 1 条，实际 %d", after)
	}
	// 删不存在的 hash 不应报错
	if err := st.DeleteByHash("no-such-hash"); err != nil {
		t.Errorf("删不存在的 hash 不应报错: %v", err)
	}
	// 空 hash 应报错
	if err := st.DeleteByHash("  "); err == nil {
		t.Error("空 hash 应报错")
	}
}

func TestStoreDedup(t *testing.T) {
	_, st := newSvc(t)
	// 导入完全相同的两条（content_hash 相同）
	out := sampleOutcome()
	if _, err := st.BatchImport(ImportFromSearchOutcome(out, "bing")); err != nil {
		t.Fatal(err)
	}
	if _, err := st.BatchImport(ImportFromSearchOutcome(out, "bing")); err != nil {
		t.Fatal(err)
	}
	// 设计：导入"只追加不覆盖"（同 hash 可重复入库），去重是独立的手动操作
	total, _ := st.Stats()
	if total != 4 {
		t.Fatalf("导入两次后应有 4 条（只追加），实际 %d", total)
	}
	removed, err := st.Dedup()
	if err != nil {
		t.Fatalf("去重失败: %v", err)
	}
	if removed == 0 {
		t.Error("应去重至少 1 条")
	}
	after, _ := st.Stats()
	if after != 2 {
		t.Errorf("去重后应剩 2 条（每个 hash 保留最早一条），实际 %d", after)
	}
}

func TestStoreGetByID(t *testing.T) {
	_, st := newSvc(t)
	if _, err := st.BatchImport(ImportFromSearchOutcome(sampleOutcome(), "bing")); err != nil {
		t.Fatal(err)
	}
	items, err := st.Search("Go", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) == 0 {
		t.Fatal("应有条目")
	}
	got, err := st.GetByID(items[0].ID)
	if err != nil {
		t.Fatalf("GetByID 失败: %v", err)
	}
	if got == nil {
		t.Error("应找到条目")
	}
}

func TestRegisterRanker(t *testing.T) {
	// 注册自定义排序器并使用
	name := "test-ranker-xyz"
	calls := 0
	RegisterRanker(name, func(p RankParams) Ranker {
		return rankerFunc(func(items []Item, now int64) []Item {
			calls++
			// 打标记（明确证明自定义 ranker 被调用；不依赖顺序假设）
			for i := range items {
				items[i].Title = "RANKED:" + items[i].Title
			}
			return items
		})
	})
	dir := t.TempDir()
	st, err := New(filepath.Join(dir, "rank.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	r, ok := rankerRegistry[name]
	if !ok {
		t.Fatal("自定义 ranker 未注册")
	}
	st.SetRanker(r(RankParams{}))
	t.Logf("ranker 类型 = %T", st.ranker)
	t.Logf("store.index == nil ? %v", st.index == nil)
	if _, err := st.BatchImport(ImportFromSearchOutcome(sampleOutcome(), "bing")); err != nil {
		t.Fatal(err)
	}
	items, err := st.Search("Go", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) < 2 {
		t.Skip("结果不足 2 条，无法验证顺序")
	}
	t.Logf("ranker 被调用次数 = %d", calls)
	t.Logf("结果数=%d 顺序=%v", len(items), func() []string {
		out := []string{}
		for _, it := range items {
			out = append(out, it.Title)
		}
		return out
	}())
	if !strings.HasPrefix(items[0].Title, "RANKED:") {
		t.Errorf("自定义排序器应生效，首条标题 = %q", items[0].Title)
	}
	if calls == 0 {
		t.Error("自定义排序器未被调用")
	}
}
