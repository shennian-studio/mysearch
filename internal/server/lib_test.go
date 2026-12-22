package server

// Gateway Lib* 薄封装测试：注入 fake libService/libStore，不碰真实 SQLite/bleve。

import (
	"errors"
	"testing"

	"mysearch/internal/config"
	"mysearch/internal/monitor"
	"mysearch/internal/search"
	"mysearch/internal/searchlib"
)

// fakeLibStore 实现 libStore。
type fakeLibStore struct {
	stats        int64
	statsErr     error
	deleteErr    error
	dedup        int64
	dedupErr     error
	dedupPrev    int64
	dedupPrevErr error
	purgeRes     searchlib.PurgeResult
	purgeErr     error
	purgeFilter  searchlib.PurgeFilter
	purgeDry     bool
	vacBefore    int64
	vacAfter     int64
	vacErr       error
	resyncErr    error
	idxStats     uint64
	idxFields    []string
	idxCount     int64
	idxStatsErr  error
	idxDict      []string
	idxDictErr   error
	idxDoc       map[string]interface{}
	idxDocErr    error
	journal      string
	setJm        string
	setJmErr     error

	// 规则引擎
	rules              []searchlib.Rule
	rulesErr           error
	savedRule          searchlib.Rule
	saveRuleErr        error
	deletedRule        string
	deleteRuleErr      error
	toggledRule        string
	toggledEnabled     bool
	toggleRuleErr      error
	previews           []searchlib.RulePreview
	previewErr         error
	previewOnlyEnabled bool
	appliedRule        string
	applyDry           bool
	applyRes           searchlib.PurgeResult
	applyErr           error

	// 数据观察
	facets    []searchlib.Facet
	facetsErr error
	facetOpts searchlib.FacetOpts
	shape     searchlib.Shape
	shapeErr  error
}

func (f *fakeLibStore) Stats() (int64, error) { return f.stats, f.statsErr }
func (f *fakeLibStore) DeleteByHash(h string) error {
	if f.deleteErr != nil {
		return f.deleteErr
	}
	f.stats--
	return nil
}
func (f *fakeLibStore) Dedup() (int64, error)        { return f.dedup, f.dedupErr }
func (f *fakeLibStore) DedupPreview() (int64, error) { return f.dedupPrev, f.dedupPrevErr }
func (f *fakeLibStore) Purge(flt searchlib.PurgeFilter, dryRun bool) (searchlib.PurgeResult, error) {
	f.purgeFilter = flt
	f.purgeDry = dryRun
	// 与真实 Store.Purge 一致：DryRun 由入参决定并回填到结果
	res := f.purgeRes
	res.DryRun = dryRun
	if dryRun {
		res.Deleted = 0
	}
	return res, f.purgeErr
}
func (f *fakeLibStore) Vacuum() (int64, int64, error) {
	return f.vacBefore, f.vacAfter, f.vacErr
}
func (f *fakeLibStore) Resync() (searchlib.ResyncResult, error) {
	return searchlib.ResyncResult{}, f.resyncErr
}

// ---------- 规则引擎 ----------

func (f *fakeLibStore) ListRules() ([]searchlib.Rule, error) { return f.rules, f.rulesErr }

func (f *fakeLibStore) SaveRule(r searchlib.Rule) (searchlib.Rule, error) {
	f.savedRule = r
	return r, f.saveRuleErr
}

func (f *fakeLibStore) DeleteRule(name string) error {
	f.deletedRule = name
	return f.deleteRuleErr
}

func (f *fakeLibStore) SetRuleEnabled(name string, enabled bool) error {
	f.toggledRule = name
	f.toggledEnabled = enabled
	return f.toggleRuleErr
}

func (f *fakeLibStore) PreviewRules(onlyEnabled bool) ([]searchlib.RulePreview, error) {
	f.previewOnlyEnabled = onlyEnabled
	return f.previews, f.previewErr
}

func (f *fakeLibStore) ApplyRule(name string, dryRun bool) (searchlib.PurgeResult, error) {
	f.appliedRule = name
	f.applyDry = dryRun
	res := f.applyRes
	res.DryRun = dryRun
	if dryRun {
		res.Deleted = 0
	}
	return res, f.applyErr
}

// ---------- 数据观察 ----------

func (f *fakeLibStore) Facets(o searchlib.FacetOpts) ([]searchlib.Facet, error) {
	f.facetOpts = o
	return f.facets, f.facetsErr
}

func (f *fakeLibStore) Shape() (searchlib.Shape, error) { return f.shape, f.shapeErr }
func (f *fakeLibStore) IndexStats() (uint64, []string, int64, error) {
	return f.idxStats, f.idxFields, f.idxCount, f.idxStatsErr
}
func (f *fakeLibStore) IndexDict(field string) ([]string, error) { return f.idxDict, f.idxDictErr }
func (f *fakeLibStore) IndexDoc(id string) (map[string]interface{}, error) {
	return f.idxDoc, f.idxDocErr
}
func (f *fakeLibStore) JournalMode() string { return f.journal }
func (f *fakeLibStore) SetJournalMode(mode string) (string, error) {
	if f.setJmErr != nil {
		return "", f.setJmErr
	}
	f.journal = f.setJm
	return f.setJm, nil
}
func (f *fakeLibStore) SetRanker(r searchlib.Ranker) {}

// fakeLibService 实现 libService。
type fakeLibService struct {
	store     libStore
	items     []searchlib.Item
	searchErr error
	imported  int
}

func (f *fakeLibService) Search(query string, limit int) ([]searchlib.Item, error) {
	return f.items, f.searchErr
}
func (f *fakeLibService) ImportOutcome(outcome search.Outcome, provider string) (int, error) {
	f.imported = len(outcome.Results)
	return f.imported, nil
}
func (f *fakeLibService) Store() libStore { return f.store }

func newLibGateway(fs libService) *Gateway {
	g := NewGateway(&config.Config{}, monitor.New("", 10, 20), nil)
	g.lib = fs
	return g
}

func TestLibSearch(t *testing.T) {
	fs := &fakeLibService{items: []searchlib.Item{
		{Title: "a", URL: "https://good.com/1"},
		{Title: "b", URL: "https://bad.com/x"},
	}}
	g := newLibGateway(fs)
	g.cfg.Search.BlockedDomains = []string{"bad.com"}
	res, err := g.LibSearch("go", 5)
	if err != nil {
		t.Fatalf("LibSearch 失败: %v", err)
	}
	if len(res) != 1 || res[0].URL != "https://good.com/1" {
		t.Errorf("LibSearch 应过滤垃圾域: %+v", res)
	}
}

func TestLibSearchNil(t *testing.T) {
	g := NewGateway(&config.Config{}, monitor.New("", 10, 20), nil)
	if _, err := g.LibSearch("go", 5); err == nil {
		t.Error("lib nil 应返回错误")
	}
}

func TestLibImport(t *testing.T) {
	fs := &fakeLibService{}
	g := newLibGateway(fs)
	n, err := g.LibImport("go", "ddg", []search.Result{{Title: "a", URL: "u"}}, nil, 0)
	if err != nil {
		t.Fatalf("LibImport 失败: %v", err)
	}
	if n != 1 || fs.imported != 1 {
		t.Errorf("imported = %d/%d", n, fs.imported)
	}
}

func TestDedupLib(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{dedup: 3}}
	g := newLibGateway(fs)
	if n, err := g.DedupLib(); err != nil || n != 3 {
		t.Errorf("DedupLib = %d/%v", n, err)
	}
}

func TestDeleteLibItem(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{stats: 5}}
	g := newLibGateway(fs)
	if err := g.DeleteLibItem("hash"); err != nil {
		t.Fatalf("DeleteLibItem 失败: %v", err)
	}
}

func TestIndexStats(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{idxStats: 7, idxFields: []string{"a"}, idxCount: 9}}
	g := newLibGateway(fs)
	n, fields, cnt, err := g.IndexStats()
	if err != nil || n != 7 || len(fields) != 1 || cnt != 9 {
		t.Errorf("IndexStats = %d/%v/%d/%v", n, fields, cnt, err)
	}
}

func TestIndexDict(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{idxDict: []string{"go"}}}
	g := newLibGateway(fs)
	if d, err := g.IndexDict("title"); err != nil || len(d) != 1 {
		t.Errorf("IndexDict = %v/%v", d, err)
	}
}

func TestIndexDoc(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{idxDoc: map[string]interface{}{"id": "1"}}}
	g := newLibGateway(fs)
	if d, err := g.IndexDoc("1"); err != nil || d["id"] != "1" {
		t.Errorf("IndexDoc = %v/%v", d, err)
	}
}

func TestLibJournalMode(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{journal: "wal"}}
	g := newLibGateway(fs)
	if m, err := g.LibJournalMode(); err != nil || m != "wal" {
		t.Errorf("LibJournalMode = %q/%v", m, err)
	}
}

func TestSetLibJournalMode(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{setJm: "delete"}}
	g := newLibGateway(fs)
	if m, err := g.SetLibJournalMode("delete"); err != nil || m != "delete" {
		t.Errorf("SetLibJournalMode = %q/%v", m, err)
	}
}

func TestLibStats(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{stats: 10}}
	g := newLibGateway(fs)
	_, _ = g.LibSearch("go", 5) // 触发搜索路径
	h, m := g.LibStats()
	if h != 0 || m != 0 {
		t.Errorf("LibStats = %d/%d", h, m)
	}
}

func TestLibErrors(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{statsErr: errors.New("db down")}}
	g := newLibGateway(fs)
	// LibStats 只读原子计数，不碰 store
	if h, m := g.LibStats(); h != 0 || m != 0 {
		t.Errorf("LibStats = %d/%d", h, m)
	}
	if _, _, _, err := g.IndexStats(); err != nil {
		t.Errorf("IndexStats 应正常: %v", err)
	}
}

// ---- KnowledgeSearch / MemoryCount / Monitor* ----

func TestKnowledgeSearch(t *testing.T) {
	fs := &fakeLibService{
		store: &fakeLibStore{stats: 5},
		items: []searchlib.Item{{Title: "a", URL: "https://x.com/1", ContentHash: "h1", Score: 0.5, CiteProvider: "ddg"}},
	}
	g := newLibGateway(fs)
	m, err := g.KnowledgeSearch("go")
	if err != nil {
		t.Fatalf("KnowledgeSearch 失败: %v", err)
	}
	results, _ := m["results"].([]map[string]any)
	if len(results) != 1 {
		t.Errorf("results = %d 条", len(results))
	}
	if m["total"] != int64(5) {
		t.Errorf("total = %v", m["total"])
	}
}

func TestKnowledgeSearchNil(t *testing.T) {
	g := NewGateway(&config.Config{}, monitor.New("", 10, 20), nil)
	m, err := g.KnowledgeSearch("go")
	if err != nil {
		t.Fatalf("KnowledgeSearch nil lib 应不报错: %v", err)
	}
	if _, ok := m["note"]; !ok {
		t.Errorf("应返回 note: %v", m)
	}
}

func TestMemoryCount(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{stats: 42}}
	g := newLibGateway(fs)
	if n, err := g.MemoryCount(); err != nil || n != 42 {
		t.Errorf("MemoryCount = %d/%v", n, err)
	}
}

func TestMemoryCountNil(t *testing.T) {
	g := NewGateway(&config.Config{}, monitor.New("", 10, 20), nil)
	if n, err := g.MemoryCount(); err != nil || n != 0 {
		t.Errorf("MemoryCount nil = %d/%v", n, err)
	}
}

func TestMonitorNil(t *testing.T) {
	g := NewGateway(&config.Config{}, nil, nil)
	if s := g.MonitorOverview(); s.AuthFailures != 0 {
		t.Errorf("MonitorOverview nil monitor 应返回零值: %+v", s)
	}
	if b := g.MonitorBlocks(); len(b) != 0 {
		t.Errorf("MonitorBlocks nil 应空: %v", b)
	}
	if p := g.MonitorProviders(); len(p) != 0 {
		t.Errorf("MonitorProviders nil 应空: %v", p)
	}
	if m := g.MonitorMemory(); m.AllocMB != 0 {
		t.Errorf("MonitorMemory nil 应零值: %+v", m)
	}
	if h := g.MonitorMemHistory(); len(h) != 0 {
		t.Errorf("MonitorMemHistory nil 应空: %v", h)
	}
}

// ---- Import / searchLocal ----

func TestImport(t *testing.T) {
	fs := &fakeLibService{}
	g := newLibGateway(fs)
	n, err := g.Import([]ImportItem{
		{Query: "go", Provider: "ddg", Results: []search.Result{{Title: "a", URL: "u1"}}},
		{Query: "", Provider: "x", Results: []search.Result{{Title: "b"}}}, // query 空 → 跳过
		{Query: "y", Provider: "y", Results: nil},                          // results 空 → 跳过
	})
	if err != nil {
		t.Fatalf("Import 失败: %v", err)
	}
	if n != 1 {
		t.Errorf("Import 应写 1 条, got %d", n)
	}
}

func TestImportNil(t *testing.T) {
	g := NewGateway(&config.Config{}, monitor.New("", 10, 20), nil)
	if _, err := g.Import(nil); err == nil {
		t.Error("lib nil 应返回错误")
	}
}

func TestSearchLocal(t *testing.T) {
	fs := &fakeLibService{items: []searchlib.Item{{Title: "a", URL: "https://x.com/1"}}}
	g := newLibGateway(fs)
	out, err := g.searchLocal("go", 5)
	if err != nil {
		t.Fatalf("searchLocal 失败: %v", err)
	}
	if out.Provider != "local" || len(out.Results) != 1 {
		t.Errorf("searchLocal = %+v", out)
	}
}

func TestSearchLocalEmpty(t *testing.T) {
	fs := &fakeLibService{items: nil}
	g := newLibGateway(fs)
	if _, err := g.searchLocal("go", 5); err == nil {
		t.Error("空结果应返回错误")
	}
}

func TestSearchLocalNil(t *testing.T) {
	g := NewGateway(&config.Config{}, monitor.New("", 10, 20), nil)
	if _, err := g.searchLocal("go", 5); err == nil {
		t.Error("lib nil 应返回错误")
	}
}
