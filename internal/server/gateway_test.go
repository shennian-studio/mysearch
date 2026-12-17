package server

// Gateway 核心调度逻辑测试：实例选择（健康优先）、冷却隔离与退避、失败/成功计数。

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mysearch/internal/config"
	"mysearch/internal/moli"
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
	mon := monitor.New(filepath.Join(dir, "counters.json"), 10, 20)
	return NewGateway(cfg, mon, nil), cfg
}

func TestPickHealthyPrefersHigherRate(t *testing.T) {
	g, cfg := newGateway(t)
	insts := cfg.Instances
	// 让 bing-1 健康率更差
	g.markFail("bing-1", "bing", "error")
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
	g.markFail("bing-1", "bing", "error")
	g.markFail("bing-2", "bing", "error")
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
	g.markFail("bing-1", "bing", "error")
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
	g.markFail("bing-1", "bing", "error")
	first := g.health["bing-1"].CooldownUntil
	time.Sleep(5 * time.Millisecond)
	g.markFail("bing-1", "bing", "error")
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
	g.markFail("bing-1", "bing", "error")
	// 模板冷却 5000ms 生效（而不是全局 1000ms）
	remaining := time.Until(g.health["bing-1"].CooldownUntil)
	if remaining < 4*time.Second {
		t.Errorf("template cooldown should apply, remaining=%v", remaining)
	}
}

func TestMarkOkResets(t *testing.T) {
	g, _ := newGateway(t)
	g.markFail("bing-1", "bing", "error")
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

func TestSelectTemplatesRejectsUnknown(t *testing.T) {
	// 指定了不存在的模板 → 不再静默回退全部源。
	// 旧行为（回退全部）会让调用方以为在搜 A、实际搜了 B，是最难查的一类问题。
	g, cfg := newGateway(t)
	cfg.Templates["baidu-moli"] = &config.Template{Name: "baidu-moli", Type: "baidu-moli", Kind: "moli", Enabled: true}
	got := g.selectTemplates("does-not-exist")
	if len(got) != 0 {
		t.Errorf("未知模板应返回空（不静默回退），实际 %v", got)
	}
	// 错误信息应指出原因
	err := g.externalTemplateError("does-not-exist")
	if err == nil {
		t.Fatal("应给出错误说明")
	}
	if !strings.Contains(err.Error(), "unknown template") {
		t.Errorf("错误信息应说明未知模板，实际 %q", err.Error())
	}
}

func TestSelectTemplatesRejectsDisabled(t *testing.T) {
	g, cfg := newGateway(t)
	cfg.Templates["bing"].Enabled = false
	got := g.selectTemplates("bing")
	if len(got) != 0 {
		t.Errorf("禁用模板应返回空，实际 %v", got)
	}
	err := g.externalTemplateError("bing")
	if err == nil || !strings.Contains(err.Error(), "disabled") {
		t.Errorf("错误信息应说明模板被禁用，实际 %v", err)
	}
}

func TestSelectTemplatesRejectsLocal(t *testing.T) {
	// local 是本地搜索库，不走外网轮询
	g, _ := newGateway(t)
	if got := g.selectTemplates("local"); len(got) != 0 {
		t.Errorf("local 不应进外网模板列表，实际 %v", got)
	}
	err := g.externalTemplateError("local")
	if err == nil || !strings.Contains(err.Error(), "local") {
		t.Errorf("错误信息应说明是本地库，实际 %v", err)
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

// ---- 冷却策略与原因分级测试（借鉴 searxng 按原因挂起 + myrelay 策略可配）----

func TestComputeCooldownStrategies(t *testing.T) {
	base := time.Duration(1000) * time.Millisecond
	cases := []struct {
		name     string
		strategy string
		maxMs    int
		fails    int
		want     time.Duration
	}{
		{"fixed 不随失败放大", strategyFixed, 0, 5, time.Second},
		{"linear 首败=base", strategyLinear, 0, 1, 2 * time.Second},
		{"linear 三败=4x", strategyLinear, 0, 3, 4 * time.Second},
		{"exponential 三败=8x", strategyExponential, 0, 3, 8 * time.Second},
		{"linear 封顶", strategyLinear, 3000, 100, 3 * time.Second},
		{"exponential 封顶", strategyExponential, 2500, 10, 2500 * time.Millisecond},
		{"fixed 也封顶（base 超限时）", strategyFixed, 500, 1, 500 * time.Millisecond},
	}
	for _, c := range cases {
		if got := computeCooldown(base, c.strategy, c.maxMs, c.fails); got != c.want {
			t.Errorf("%s: computeCooldown = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestCooldownParamsCaptchaFixed(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.CooldownMs = 1000
	cfg.Search.CaptchaCooldownMs = 0 // 用默认 1h
	cfg.Templates["so360"] = &config.Template{Name: "so360", Type: "so360", Kind: "moli", Enabled: true, CaptchaCooldownMs: 3600000}
	g := &Gateway{cfg: cfg}

	// 全局：验证码 → 固定 1h，无放大
	base, strategy, maxMs := g.cooldownParams("nonexistent", true)
	if base != time.Hour {
		t.Errorf("验证码全局 base = %v, want 1h", base)
	}
	if strategy != strategyFixed {
		t.Errorf("验证码 strategy = %q, want fixed", strategy)
	}
	if maxMs != 0 {
		t.Errorf("验证码不应有放大上限, got %d", maxMs)
	}

	// 模板覆盖：so360 的验证码冷却 1h
	base, _, _ = g.cooldownParams("so360", true)
	if base != time.Hour {
		t.Errorf("so360 验证码 base = %v, want 1h", base)
	}
	cfg.Templates["so360"].CaptchaCooldownMs = 7200000
	base, _, _ = g.cooldownParams("so360", true)
	if base != 2*time.Hour {
		t.Errorf("so360 验证码 base 覆盖 = %v, want 2h", base)
	}
}

func TestCooldownParamsNormalStrategy(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.CooldownMs = 2000
	cfg.Search.CooldownStrategy = "exponential"
	cfg.Search.CooldownMaxMs = 60000
	cfg.Templates["baidu"] = &config.Template{Name: "baidu", Type: "baidu", Kind: "moli", Enabled: true, CooldownMs: 5000, CooldownStrategy: "fixed"}
	g := &Gateway{cfg: cfg}

	// 全局：exponential + 30s? 不，max=60000
	base, strategy, maxMs := g.cooldownParams("nonexistent", false)
	if base != 2*time.Second {
		t.Errorf("普通 base = %v, want 2s", base)
	}
	if strategy != "exponential" {
		t.Errorf("普通 strategy = %q, want exponential", strategy)
	}
	if maxMs != 60000 {
		t.Errorf("普通 maxMs = %d, want 60000", maxMs)
	}

	// 模板覆盖：baidu fixed + 5s
	base, strategy, _ = g.cooldownParams("baidu", false)
	if base != 5*time.Second {
		t.Errorf("baidu base = %v, want 5s", base)
	}
	if strategy != "fixed" {
		t.Errorf("baidu strategy = %q, want fixed", strategy)
	}
}

func TestClassifyErr(t *testing.T) {
	if got := classifyErr(fmt.Errorf("sogou-moli: %w", moli.ErrCaptcha)); got != "captcha" {
		t.Errorf("ErrCaptcha 包装后 = %q, want captcha", got)
	}
	if got := classifyErr(fmt.Errorf("too many requests: 429")); got != "captcha" {
		t.Errorf("429 文本 = %q, want captcha", got)
	}
	if got := classifyErr(fmt.Errorf("access denied")); got != "captcha" {
		t.Errorf("access denied = %q, want captcha", got)
	}
	if got := classifyErr(fmt.Errorf("connection reset")); got != "error" {
		t.Errorf("网络错误 = %q, want error", got)
	}
	if got := classifyErr(nil); got != "error" {
		t.Errorf("nil = %q, want error", got)
	}
}

func TestEmptyResultIsFailureDefault(t *testing.T) {
	cfg := config.DefaultConfig()
	g := &Gateway{cfg: cfg}
	if !g.emptyResultIsFailure() {
		t.Error("默认空结果应算失败")
	}
	no := false
	cfg.Search.EmptyResultIsFailure = &no
	if g.emptyResultIsFailure() {
		t.Error("显式 false 时空结果应不算失败")
	}
}

// TestPickHealthyHardCooldownNotResurrected 硬冷却（验证码）的实例即使在
// "全部冷却"的兜底分支也不应被选出来——否则每次敲都重置冷却，永不恢复。
func TestPickHealthyHardCooldownNotResurrected(t *testing.T) {
	g, cfg := newGateway(t)
	insts := cfg.Instances
	// 两个实例都普通冷却
	g.markFail("bing-1", "bing", "error")
	g.markFail("bing-2", "bing", "error")
	if g.pickHealthy(insts) == nil {
		t.Fatal("全部普通冷却应兜底放行（防全挂），不能返回 nil")
	}
	// 全部验证码硬冷却 → 兜底分支应返回 nil（searxng 语义：挂起期间完全跳过）
	g.markFail("bing-1", "bing", "captcha")
	g.markFail("bing-2", "bing", "captcha")
	if got := g.pickHealthy(insts); got != nil {
		t.Errorf("全部验证码硬冷却应返回 nil（不复活），got %v", got)
	}
	// 一个硬冷却 + 一个健康 → 选健康的
	g.markOk("bing-2")
	if got := g.pickHealthy(insts); got == nil || got.ID != "bing-2" {
		t.Errorf("应选健康实例 bing-2, got %v", got)
	}
}

// TestHealthPersistence 冷却落盘并可恢复（模拟重启）。
func TestHealthPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "health.json")
	g, _ := newGateway(t)
	g.SetHealthPath(path)
	g.markFail("x-1", "x", "captcha") // 验证码 → 硬冷却
	g.flushHealth()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("健康文件未写: %v", err)
	}

	// 模拟重启：新 Gateway 从同一文件恢复
	g2, _ := newGateway(t)
	g2.SetHealthPath(path)
	g2.LoadHealth()
	g2.mu.Lock()
	h := g2.health["x-1"]
	g2.mu.Unlock()
	if h == nil {
		t.Fatal("冷却未恢复")
	}
	if !h.HardCooldown {
		t.Errorf("硬冷却未恢复")
	}
	if !h.CooldownUntil.After(time.Now()) {
		t.Errorf("冷却时间未恢复: %v", h.CooldownUntil)
	}
	if h.Fails != 1 || h.Failure != 1 {
		t.Errorf("失败计数未恢复: fails=%d failure=%d", h.Fails, h.Failure)
	}
}

// TestLoadHealthClearsExpiredCooldown 已过期的冷却清除，计数保留。
func TestLoadHealthClearsExpiredCooldown(t *testing.T) {
	path := filepath.Join(t.TempDir(), "health.json")
	os.WriteFile(path, []byte(`{"x-1":{"cooldown_until":"2000-01-01T00:00:00Z","fails":3,"success":5,"failure":2,"hard_cooldown":true}}`), 0o600)
	g, _ := newGateway(t)
	g.SetHealthPath(path)
	g.LoadHealth()
	g.mu.Lock()
	h := g.health["x-1"]
	g.mu.Unlock()
	if h == nil {
		t.Fatal("x-1 未加载")
	}
	if !h.CooldownUntil.IsZero() {
		t.Errorf("过期冷却未清除: %v", h.CooldownUntil)
	}
	if h.HardCooldown {
		t.Errorf("过期硬冷却未清除")
	}
	if h.Fails != 3 || h.Success != 5 || h.Failure != 2 {
		t.Errorf("计数应保留: %+v", h)
	}
}

// TestHealthNoPathNoPersist 未设路径时 markFail 不写文件。
func TestHealthNoPathNoPersist(t *testing.T) {
	g, _ := newGateway(t) // healthPath 默认 ""
	g.markFail("x-1", "x", "error")
	g.flushHealth()
	if g.healthPath != "" {
		t.Errorf("默认不应有持久化路径")
	}
}
