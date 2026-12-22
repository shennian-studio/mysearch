package server

// LibFirstPolicy 采纳条件测试。
//
// 核心主张：引擎不内置"库里几条算够"。开启库优先后，够不够格完全由
// 使用者给的阈值决定；不达标就落外网，绝不拿 1 条旧结果糊弄。

import (
	"testing"

	"mysearch/internal/searchlib"
)

// libFirstOn 构造一个开启库优先、并给定策略的网关
func libFirstOn(t *testing.T, items []searchlib.Item, p interface{}) *Gateway {
	t.Helper()
	fs := &fakeLibService{store: &fakeLibStore{}, items: items}
	g := newLibGateway(fs)
	g.cfg.Search.BlockedDomains = nil
	on := true
	g.cfg.Search.LibFirst = &on
	return g
}

func itemAt(title, hash string, ageDays float64, score float64) searchlib.Item {
	created := searchlib.NowMilli()
	if ageDays > 0 {
		created -= int64(ageDays * 24 * 3600 * 1000)
	}
	return searchlib.Item{
		Title: title, URL: "https://x.test/" + hash, ContentHash: hash,
		CreatedAt: created, Score: score,
	}
}

func TestLibFirstPolicyDefaultAcceptsOne(t *testing.T) {
	// 默认策略：MinResults<=0 视为 1，不看过期、不限相关度 → 1 条也采纳
	items := []searchlib.Item{itemAt("a", "h1", 0, 0)}
	g := libFirstOn(t, items, nil)
	out, err := g.Search("go", "duckduckgo", 5, false)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if !out.FromLib {
		t.Error("默认策略下 1 条应被采纳")
	}
}

func TestLibFirstPolicyMinResultsRejects(t *testing.T) {
	// 大库场景：要求至少 3 条。库里只有 2 条 → 不采纳，落外网
	items := []searchlib.Item{itemAt("a", "h1", 0, 0), itemAt("b", "h2", 0, 0)}
	g := libFirstOn(t, items, nil)
	g.cfg.Search.LibFirstPolicy.MinResults = 3

	out, _ := g.Search("go", "duckduckgo", 5, false)
	if out.FromLib {
		t.Errorf("只有 2 条 < MinResults=3，不应采纳: %+v", out)
	}
}

func TestLibFirstPolicyMinResultsAccepts(t *testing.T) {
	items := []searchlib.Item{
		itemAt("a", "h1", 0, 0), itemAt("b", "h2", 0, 0), itemAt("c", "h3", 0, 0),
	}
	g := libFirstOn(t, items, nil)
	g.cfg.Search.LibFirstPolicy.MinResults = 3

	out, _ := g.Search("go", "duckduckgo", 5, false)
	if !out.FromLib || len(out.Results) != 3 {
		t.Errorf("3 条 >= MinResults=3，应采纳 3 条: %+v", out)
	}
}

func TestLibFirstPolicyMaxAgeDropsOld(t *testing.T) {
	// 时效：90 天前的老条目 + 1 条新的，MaxAgeDays=30 → 只剩 1 条
	items := []searchlib.Item{
		itemAt("old", "h1", 90, 0),
		itemAt("new", "h2", 1, 0),
	}
	g := libFirstOn(t, items, nil)
	g.cfg.Search.LibFirstPolicy.MaxAgeDays = 30

	out, _ := g.Search("go", "duckduckgo", 5, false)
	if !out.FromLib {
		t.Fatal("应有 1 条新条目可采纳")
	}
	if len(out.Results) != 1 {
		t.Errorf("过期条目应被剔除，只剩 1 条: %+v", out)
	}
	if out.Results[0].Title != "new" {
		t.Errorf("应保留新条目，got %q", out.Results[0].Title)
	}
}

func TestLibFirstPolicyMaxAgeRejectsAllOld(t *testing.T) {
	// 全部过期 → 一条都不采纳，落外网
	items := []searchlib.Item{itemAt("old1", "h1", 100, 0), itemAt("old2", "h2", 200, 0)}
	g := libFirstOn(t, items, nil)
	g.cfg.Search.LibFirstPolicy.MaxAgeDays = 30

	out, _ := g.Search("go", "duckduckgo", 5, false)
	if out.FromLib {
		t.Errorf("全部过期不应采纳: %+v", out)
	}
}

func TestLibFirstPolicyMinScoreDropsLow(t *testing.T) {
	items := []searchlib.Item{
		itemAt("low", "h1", 0, 0.1),
		itemAt("high", "h2", 0, 0.9),
	}
	g := libFirstOn(t, items, nil)
	g.cfg.Search.LibFirstPolicy.MinScore = 0.5

	out, _ := g.Search("go", "duckduckgo", 5, false)
	if !out.FromLib {
		t.Fatal("应有 1 条达标")
	}
	if len(out.Results) != 1 || out.Results[0].Title != "high" {
		t.Errorf("应只保留 high: %+v", out.Results)
	}
}

func TestLibFirstPolicyMaxResultsTruncates(t *testing.T) {
	items := []searchlib.Item{
		itemAt("a", "h1", 0, 0), itemAt("b", "h2", 0, 0), itemAt("c", "h3", 0, 0),
	}
	g := libFirstOn(t, items, nil)
	g.cfg.Search.LibFirstPolicy.MaxResults = 2

	out, _ := g.Search("go", "duckduckgo", 5, false)
	if len(out.Results) != 2 {
		t.Errorf("MaxResults=2 应截断到 2 条, got %d", len(out.Results))
	}
}

func TestLibFirstPolicyCombined(t *testing.T) {
	// 组合：30 天内 + 相关度 >=0.5 + 至少 2 条
	items := []searchlib.Item{
		itemAt("old-good", "h1", 100, 0.9), // 过期，剔除
		itemAt("new-low", "h2", 1, 0.2),    // 相关度低，剔除
		itemAt("new-good1", "h3", 1, 0.8),  // 留
		itemAt("new-good2", "h4", 2, 0.6),  // 留
	}
	g := libFirstOn(t, items, nil)
	g.cfg.Search.LibFirstPolicy.MaxAgeDays = 30
	g.cfg.Search.LibFirstPolicy.MinScore = 0.5
	g.cfg.Search.LibFirstPolicy.MinResults = 2

	out, _ := g.Search("go", "duckduckgo", 5, false)
	if !out.FromLib {
		t.Fatal("应采纳 2 条达标条目")
	}
	if len(out.Results) != 2 {
		t.Errorf("应剩 2 条, got %d", len(out.Results))
	}
	for _, r := range out.Results {
		if r.Title == "old-good" || r.Title == "new-low" {
			t.Errorf("不该出现 %q", r.Title)
		}
	}
}

func TestLibFirstPolicyDisablesHitCounter(t *testing.T) {
	// 不达标时记 miss，不该记 hit（命中率统计要真实）
	items := []searchlib.Item{itemAt("a", "h1", 0, 0)}
	g := libFirstOn(t, items, nil)
	g.cfg.Search.LibFirstPolicy.MinResults = 5

	_, _ = g.Search("go", "duckduckgo", 5, false)
	hits, misses := g.LibStats()
	if hits != 0 {
		t.Errorf("不达标不应计命中, got hits=%d", hits)
	}
	if misses != 1 {
		t.Errorf("应计 1 次未命中, got %d", misses)
	}
}
