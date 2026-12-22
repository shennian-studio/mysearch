package searchlib

import (
	"testing"
)

func TestSaveRuleRequiresNameAndFilter(t *testing.T) {
	s := newTestStore(t)
	if _, err := s.SaveRule(Rule{Filter: PurgeFilter{Query: "x"}}); err == nil {
		t.Error("无名字应报错")
	}
	if _, err := s.SaveRule(Rule{Name: "r1"}); err == nil {
		t.Error("无过滤条件应报错（引擎不做无差别清理）")
	}
}

func TestSaveRuleRoundTrip(t *testing.T) {
	s := newTestStore(t)
	r, err := s.SaveRule(Rule{
		Name:    "清掉 test 查询",
		Filter:  PurgeFilter{Query: "test"},
		Enabled: true,
		Note:    "我自己判断这些是探针",
	})
	if err != nil {
		t.Fatalf("SaveRule: %v", err)
	}
	if r.ID == 0 {
		t.Error("应回填 id")
	}
	if r.CreatedAt == 0 || r.UpdatedAt == 0 {
		t.Error("应回填时间戳")
	}

	list, err := s.ListRules()
	if err != nil {
		t.Fatalf("ListRules: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("应有 1 条规则, got %d", len(list))
	}
	got := list[0]
	if got.Name != "清掉 test 查询" || got.Filter.Query != "test" || !got.Enabled || got.Note != "我自己判断这些是探针" {
		t.Errorf("规则内容往返不一致: %+v", got)
	}
}

func TestSaveRuleSameNameOverwrites(t *testing.T) {
	s := newTestStore(t)
	r1, err := s.SaveRule(Rule{Name: "r", Filter: PurgeFilter{Query: "a"}, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	r2, err := s.SaveRule(Rule{Name: "r", Filter: PurgeFilter{Query: "b"}, Enabled: false, Note: "改了"})
	if err != nil {
		t.Fatal(err)
	}
	if r1.ID != r2.ID {
		t.Error("同名覆盖应保留同一个 id")
	}
	if r1.CreatedAt != r2.CreatedAt {
		t.Error("同名覆盖不应改变 created_at")
	}
	list, _ := s.ListRules()
	if len(list) != 1 {
		t.Fatalf("同名应只有 1 条, got %d", len(list))
	}
	if list[0].Filter.Query != "b" || list[0].Enabled {
		t.Errorf("覆盖后应为新条件且停用: %+v", list[0])
	}
}

func TestDeleteRule(t *testing.T) {
	s := newTestStore(t)
	if _, err := s.SaveRule(Rule{Name: "r", Filter: PurgeFilter{Query: "a"}}); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteRule("r"); err != nil {
		t.Fatalf("DeleteRule: %v", err)
	}
	if err := s.DeleteRule("r"); err == nil {
		t.Error("删不存在的规则应报错")
	}
	list, _ := s.ListRules()
	if len(list) != 0 {
		t.Errorf("应已删空, got %d", len(list))
	}
}

func TestSetRuleEnabled(t *testing.T) {
	s := newTestStore(t)
	if _, err := s.SaveRule(Rule{Name: "r", Filter: PurgeFilter{Query: "a"}, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetRuleEnabled("r", false); err != nil {
		t.Fatalf("SetRuleEnabled: %v", err)
	}
	list, _ := s.ListRules()
	if list[0].Enabled {
		t.Error("应已停用")
	}
	if err := s.SetRuleEnabled("nope", false); err == nil {
		t.Error("开关不存在的规则应报错")
	}
}

func TestPreviewRulesNeverDeletes(t *testing.T) {
	s := newTestStore(t)
	seed(t, s, "test", 5)
	seed(t, s, "keep", 3)
	if _, err := s.SaveRule(Rule{Name: "清 test", Filter: PurgeFilter{Query: "test"}, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	previews, err := s.PreviewRules(true)
	if err != nil {
		t.Fatalf("PreviewRules: %v", err)
	}
	if len(previews) != 1 {
		t.Fatalf("应有 1 条预演, got %d", len(previews))
	}
	if previews[0].Matched != 5 {
		t.Errorf("应命中 5 条, got %d", previews[0].Matched)
	}
	if len(previews[0].Sample) == 0 {
		t.Error("应返回样本供确认")
	}
	// 关键：预演绝不删数据
	if got := countAll(t, s); got != 8 {
		t.Errorf("预演后条数应仍为 8, got %d", got)
	}
}

func TestPreviewRulesOnlyEnabled(t *testing.T) {
	s := newTestStore(t)
	seed(t, s, "a", 2)
	if _, err := s.SaveRule(Rule{Name: "on", Filter: PurgeFilter{Query: "a"}, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveRule(Rule{Name: "off", Filter: PurgeFilter{Query: "a"}, Enabled: false}); err != nil {
		t.Fatal(err)
	}
	enabled, _ := s.PreviewRules(true)
	if len(enabled) != 1 || enabled[0].Name != "on" {
		t.Errorf("只看启用规则时应有 1 条 on, got %+v", enabled)
	}
	all, _ := s.PreviewRules(false)
	if len(all) != 2 {
		t.Errorf("全量预演应有 2 条, got %d", len(all))
	}
}

func TestApplyRuleDryRunThenReal(t *testing.T) {
	s := newTestStore(t)
	seed(t, s, "test", 4)
	seed(t, s, "keep", 2)
	if _, err := s.SaveRule(Rule{Name: "r", Filter: PurgeFilter{Query: "test"}, Enabled: true}); err != nil {
		t.Fatal(err)
	}

	res, err := s.ApplyRule("r", true)
	if err != nil {
		t.Fatalf("ApplyRule dry: %v", err)
	}
	if res.Matched != 4 || res.Deleted != 0 {
		t.Errorf("dry-run 应命中4删0: %+v", res)
	}
	if got := countAll(t, s); got != 6 {
		t.Errorf("dry-run 后应仍 6 条, got %d", got)
	}

	res, err = s.ApplyRule("r", false)
	if err != nil {
		t.Fatalf("ApplyRule: %v", err)
	}
	if res.Deleted != 4 {
		t.Errorf("应删 4 条, got %d", res.Deleted)
	}
	if got := countAll(t, s); got != 2 {
		t.Errorf("应剩 2 条, got %d", got)
	}
}

func TestApplyRuleNotFound(t *testing.T) {
	s := newTestStore(t)
	if _, err := s.ApplyRule("nope", true); err == nil {
		t.Error("执行不存在的规则应报错")
	}
}

func TestFacets(t *testing.T) {
	s := newTestStore(t)
	seed(t, s, "alpha", 3)
	seed(t, s, "beta", 2)

	fs, err := s.Facets(FacetOpts{Limit: 10})
	if err != nil {
		t.Fatalf("Facets: %v", err)
	}
	if len(fs) != 4 {
		t.Fatalf("应有 4 个维度, got %d", len(fs))
	}
	// query 维度
	var qf *Facet
	for i := range fs {
		if fs[i].Dimension == "query" {
			qf = &fs[i]
		}
	}
	if qf == nil {
		t.Fatal("缺少 query 维度")
	}
	if qf.Total != 5 {
		t.Errorf("total 应为 5, got %d", qf.Total)
	}
	if qf.Distinct != 2 {
		t.Errorf("distinct 应为 2, got %d", qf.Distinct)
	}
	if len(qf.Buckets) != 2 {
		t.Fatalf("应有 2 个桶, got %d", len(qf.Buckets))
	}
	if qf.Buckets[0].Value != "alpha" || qf.Buckets[0].Count != 3 {
		t.Errorf("最大桶应为 alpha=3, got %+v", qf.Buckets[0])
	}
}

func TestFacetsLimitAndFilter(t *testing.T) {
	s := newTestStore(t)
	seed(t, s, "alpha", 3)
	seed(t, s, "beta", 2)
	seed(t, s, "gamma", 1)

	fs, err := s.Facets(FacetOpts{Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range fs {
		if f.Dimension == "query" {
			if len(f.Buckets) != 2 {
				t.Errorf("limit=2 应只返回 2 个桶, got %d", len(f.Buckets))
			}
			if f.Distinct != 3 {
				t.Errorf("distinct 不受 limit 影响，应为 3, got %d", f.Distinct)
			}
		}
	}
}

func TestShape(t *testing.T) {
	s := newTestStore(t)
	seed(t, s, "alpha", 3)
	sh, err := s.Shape()
	if err != nil {
		t.Fatalf("Shape: %v", err)
	}
	if sh.Total != 3 {
		t.Errorf("total 应为 3, got %d", sh.Total)
	}
	if sh.DistinctHash != 3 {
		t.Errorf("distinct_hash 应为 3, got %d", sh.DistinctHash)
	}
	if sh.DistinctQuery != 1 {
		t.Errorf("distinct_query 应为 1, got %d", sh.DistinctQuery)
	}
	if sh.DuplicateRows != 0 {
		t.Errorf("无重复时 duplicate_rows 应为 0, got %d", sh.DuplicateRows)
	}
	if sh.OldestMilli == 0 || sh.NewestMilli == 0 {
		t.Error("应返回时间范围")
	}
}

func TestShapeCountsDuplicates(t *testing.T) {
	s := newTestStore(t)
	it := Item{
		ContentHash: ContentHash("d", "https://d.com/", "s"),
		Title:       "d", URL: "https://d.com/", Snippet: "s",
		CiteProvider: "test", Query: "q",
	}
	for i := 0; i < 3; i++ {
		if err := s.Import(it); err != nil {
			t.Fatal(err)
		}
	}
	sh, err := s.Shape()
	if err != nil {
		t.Fatal(err)
	}
	if sh.Total != 3 || sh.DistinctHash != 1 {
		t.Errorf("total=3 distinct_hash=1, got %d/%d", sh.Total, sh.DistinctHash)
	}
	if sh.DuplicateRows != 2 {
		t.Errorf("duplicate_rows 应为 2, got %d", sh.DuplicateRows)
	}
	if sh.SharedHashGroups != 1 {
		t.Errorf("shared_hash_groups 应为 1, got %d", sh.SharedHashGroups)
	}
}
