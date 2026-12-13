package server

// Gateway 核心调度逻辑测试：实例选择（健康优先）、冷却隔离与退避、失败/成功计数。

import (
	"path/filepath"
	"testing"
	"time"

	"mysearch/internal/config"
	"mysearch/internal/memory"
	"mysearch/internal/monitor"
)

func newGateway(t *testing.T) (*Gateway, *config.Config) {
	t.Helper()
	dir := t.TempDir()
	cfg := config.DefaultConfig()
	cfg.CooldownMs = 1000
	cfg.Templates["bing"] = &config.Template{Name: "bing", Type: "bing", Kind: "scrape", Enabled: true, CooldownMs: 0}
	cfg.Instances = []*config.Instance{
		{ID: "bing-1", Template: "bing", Enabled: true},
		{ID: "bing-2", Template: "bing", Enabled: true},
	}
	store, err := memory.Open(filepath.Join(dir, "m.db"))
	if err != nil {
		t.Fatalf("open memory: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	mon := monitor.New(filepath.Join(dir, "counters.json"), 10, 20)
	return NewGateway(cfg, store, mon, nil), cfg
}

func TestPickHealthyPrefersHigherRate(t *testing.T) {
	g, cfg := newGateway(t)
	insts := cfg.Instances
	// 让 bing-1 健康率更差
	g.markFail("bing-1", "bing")
	g.markOk("bing-2")
	// bing-1 现在在冷却中 → 直接跳过
	picked := g.pickHealthy(insts)
	if picked == nil || picked.ID != "bing-2" {
		t.Fatalf("should pick healthy bing-2, got %+v", picked)
	}
}

func TestPickHealthyAllCoolingFallsBack(t *testing.T) {
	g, cfg := newGateway(t)
	insts := cfg.Instances
	g.markFail("bing-1", "bing")
	g.markFail("bing-2", "bing")
	picked := g.pickHealthy(insts)
	if picked == nil {
		t.Fatal("should still pick an instance when all cooling")
	}
	// 兜底应选冷却最早结束的
	h1 := g.health["bing-1"]
	h2 := g.health["bing-2"]
	if h1 != nil && h2 != nil && h2.CooldownUntil.Before(h1.CooldownUntil) && picked.ID != "bing-2" {
		t.Errorf("should pick instance cooling soonest, got %s", picked.ID)
	}
}

func TestMarkFailSetsCooldown(t *testing.T) {
	g, _ := newGateway(t)
	g.markFail("bing-1", "bing")
	h := g.health["bing-1"]
	if h == nil {
		t.Fatal("health entry should exist")
	}
	if !h.CooldownUntil.After(time.Now()) {
		t.Error("cooldown should be in the future")
	}
	if h.Failure != 1 {
		t.Errorf("failure count = %d", h.Failure)
	}
}

func TestMarkFailBackoffGrows(t *testing.T) {
	g, _ := newGateway(t)
	g.markFail("bing-1", "bing")
	first := g.health["bing-1"].CooldownUntil
	time.Sleep(5 * time.Millisecond)
	g.markFail("bing-1", "bing")
	second := g.health["bing-1"].CooldownUntil
	if !second.After(first) {
		t.Error("repeated failures should extend cooldown (backoff)")
	}
	if g.health["bing-1"].Fails != 2 {
		t.Errorf("fails = %d, want 2", g.health["bing-1"].Fails)
	}
}

func TestMarkFailUsesTemplateCooldown(t *testing.T) {
	g, cfg := newGateway(t)
	cfg.Templates["bing"].CooldownMs = 5000
	g.markFail("bing-1", "bing")
	// 模板冷却 5000ms 生效（而不是全局 1000ms）
	remaining := time.Until(g.health["bing-1"].CooldownUntil)
	if remaining < 4*time.Second {
		t.Errorf("template cooldown should apply, remaining=%v", remaining)
	}
}

func TestMarkOkResets(t *testing.T) {
	g, _ := newGateway(t)
	g.markFail("bing-1", "bing")
	g.markOk("bing-1")
	h := g.health["bing-1"]
	if h.Fails != 0 {
		t.Errorf("fails should reset, got %d", h.Fails)
	}
	if !h.CooldownUntil.IsZero() {
		t.Error("cooldown should be cleared")
	}
	if h.Success != 1 {
		t.Errorf("success = %d, want 1", h.Success)
	}
}

func TestSelectTemplatesSpecific(t *testing.T) {
	g, cfg := newGateway(t)
	cfg.Templates["baidu-moli"] = &config.Template{Name: "baidu-moli", Type: "baidu-moli", Kind: "moli", Enabled: true}
	got := g.selectTemplates("baidu-moli")
	if len(got) != 1 || got[0] != "baidu-moli" {
		t.Errorf("specific template should be selected, got %v", got)
	}
}

func TestSelectTemplatesFallsBackToAllEnabled(t *testing.T) {
	g, cfg := newGateway(t)
	cfg.Templates["baidu-moli"] = &config.Template{Name: "baidu-moli", Type: "baidu-moli", Kind: "moli", Enabled: true}
	got := g.selectTemplates("does-not-exist")
	if len(got) == 0 {
		t.Error("unknown template should fall back to enabled templates")
	}
	seen := map[string]bool{}
	for _, n := range got {
		seen[n] = true
	}
	if !seen["bing"] || !seen["baidu-moli"] {
		t.Errorf("fallback should include all enabled templates, got %v", got)
	}
}

func TestSelectTemplatesSkipsDisabled(t *testing.T) {
	g, cfg := newGateway(t)
	cfg.Templates["bing"].Enabled = false
	got := g.selectTemplates("")
	for _, n := range got {
		if n == "bing" {
			t.Error("disabled template should not be selected")
		}
	}
}
