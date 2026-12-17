package config

// 默认模板生成、Apply 合并、Validate 汇总的测试。

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultTemplatesComplete(t *testing.T) {
	ts := DefaultTemplates()
	if len(ts) == 0 {
		t.Fatal("DefaultTemplates 不应为空")
	}
	seen := map[string]bool{}
	for _, d := range ts {
		if d.Name == "" || d.Kind == "" {
			t.Errorf("模板定义不完整: %+v", d)
		}
		if seen[d.Name] {
			t.Errorf("模板名重复: %q", d.Name)
		}
		seen[d.Name] = true
		// SourceKind 必须是三类之一
		switch d.SourceKind {
		case "scrape", "api", "moli":
		default:
			t.Errorf("模板 %q 的 SourceKind = %q（应为 scrape/api/moli）", d.Name, d.SourceKind)
		}
	}
}

func TestDefaultTemplatesIncludeCore(t *testing.T) {
	names := map[string]bool{}
	for _, d := range DefaultTemplates() {
		names[d.Name] = true
	}
	for _, want := range []string{"bing", "duckduckgo", "searxng", "baidu-moli", "searxng-moli", "tavily"} {
		if !names[want] {
			t.Errorf("默认模板缺少 %q", want)
		}
	}
}

func TestEnsureDefaultTemplatesAddsMissing(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "config.json")
	cfg := DefaultConfig()
	cfg.Templates = map[string]*Template{}
	cfg.Instances = nil

	EnsureDefaultTemplates(cfg, p)

	if len(cfg.Templates) == 0 {
		t.Fatal("应补齐默认模板")
	}
	// 每个模板都应有对应实例
	for name := range cfg.Templates {
		found := false
		for _, inst := range cfg.Instances {
			if inst.Template == name {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("模板 %q 没有对应实例", name)
		}
	}
	// 应已落盘
	if _, err := os.Stat(p); err != nil {
		t.Errorf("配置应已保存: %v", err)
	}
}

func TestEnsureDefaultTemplatesRefreshesKind(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "config.json")
	cfg := DefaultConfig()
	// 模拟旧版本：baidu 模板的 kind 还是 scrape
	cfg.Templates["baidu-moli"] = &Template{Name: "baidu-moli", Type: "baidu-moli", Kind: "scrape", Enabled: true}

	EnsureDefaultTemplates(cfg, p)
	if cfg.Templates["baidu-moli"].Kind != "moli" {
		t.Errorf("kind 应刷新为 moli，实际 %q", cfg.Templates["baidu-moli"].Kind)
	}
}

func TestEnsureDefaultTemplatesKeepsExisting(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "config.json")
	cfg := DefaultConfig()
	cfg.Templates["bing"] = &Template{Name: "bing", Type: "bing", Kind: "scrape", Enabled: false}

	EnsureDefaultTemplates(cfg, p)
	// 用户禁用 bing → 不应被重新启用
	if cfg.Templates["bing"].Enabled {
		t.Error("不应覆盖用户对模板的禁用设置")
	}
}

func TestApplyMergesRuntimeFields(t *testing.T) {
	c := DefaultConfig()
	next := DefaultConfig()
	next.Bind = "127.0.0.1"
	next.Port = 9999
	next.Default = "bing"
	next.Strategy = "aggregate"
	next.CooldownMs = 12345
	next.Token = "new-token"
	next.Tokens = []string{"t1", "t2"}
	next.AllowUnauthenticated = true
	next.RateLimit.RequestsPerMinute = 42

	c.Apply(next)

	if c.Bind != "127.0.0.1" || c.Port != 9999 || c.Default != "bing" {
		t.Errorf("基础字段未合并: %+v", c)
	}
	if c.Strategy != "aggregate" || c.CooldownMs != 12345 {
		t.Errorf("策略字段未合并: %+v", c)
	}
	if c.Token != "new-token" || len(c.Tokens) != 2 || !c.AllowUnauthenticated {
		t.Errorf("鉴权字段未合并: token=%q tokens=%v allow=%v", c.Token, c.Tokens, c.AllowUnauthenticated)
	}
	if c.RateLimit.RequestsPerMinute != 42 {
		t.Errorf("限流配置未合并: %+v", c.RateLimit)
	}
}

func TestApplyKeepsPointerIdentity(t *testing.T) {
	// Apply 必须就地改（Gateway 持有同一个 *Config，换指针会导致改配置不生效）
	c := DefaultConfig()
	before := c
	next := DefaultConfig()
	next.Port = 7777
	c.Apply(next)
	if before.Port != 7777 {
		t.Error("Apply 应就地修改当前配置")
	}
}

func TestValidateSummary(t *testing.T) {
	// DefaultConfig() 本身不含 duckduckgo 模板（模板由 EnsureDefaultTemplates 补齐），
	// 所以要先把默认模板补上再校验。
	cfg := DefaultConfig()
	EnsureDefaultTemplates(cfg, filepath.Join(t.TempDir(), "config.json"))
	v := cfg.Validate()
	if !v.OK() {
		t.Errorf("默认配置应合法: %v", v.Errors)
	}
	if v.Summary() == "" {
		t.Error("Summary 不应为空")
	}
}

func TestValidateReportsErrors(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Default = "ghost-template"
	v := cfg.Validate()
	if v.OK() {
		t.Error("指向不存在模板应报错")
	}
	if len(v.Errors) == 0 {
		t.Error("Errors 不应为空")
	}
	if !strings.Contains(v.Summary(), "错误") {
		t.Errorf("Summary 应包含错误提示，实际 %q", v.Summary())
	}
}

func TestSetTemplateCooldownMs(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Templates["bing"] = &Template{Name: "bing", Type: "bing", Enabled: true}
	cfg.SetTemplateCooldownMs("bing", 45678)
	if cfg.Templates["bing"].CooldownMs != 45678 {
		t.Errorf("cooldown = %d, want 45678", cfg.Templates["bing"].CooldownMs)
	}
	// 不存在的模板不应 panic
	cfg.SetTemplateCooldownMs("ghost", 1000)
}

func TestRateLimitConfigDefaults(t *testing.T) {
	rc := RateLimitConfig{}
	rc.RateLimitDefaults()
	if rc.RequestsPerMinute != 120 || rc.Burst != 20 {
		t.Errorf("默认配额异常: %+v", rc)
	}
	if rc.WebfetchPerMinute != 10 || rc.MaxConcurrentWebfetch != 2 {
		t.Errorf("默认 webfetch 配额异常: %+v", rc)
	}
	// 速率换算
	if got := rc.RatePerSecond(); got < 1.9 || got > 2.1 {
		t.Errorf("RatePerSecond = %v, want ~2", got)
	}
	if got := rc.WebfetchRatePerSecond(); got < 0.16 || got > 0.17 {
		t.Errorf("WebfetchRatePerSecond = %v, want ~0.167", got)
	}
	if rc.ConcurrencyTimeout().Milliseconds() != 5000 {
		t.Errorf("ConcurrencyTimeout = %v", rc.ConcurrencyTimeout())
	}
	if rc.EntryTTL().Seconds() != 600 {
		t.Errorf("EntryTTL = %v", rc.EntryTTL())
	}
}

func TestRateLimitConfigKeepsExplicitValues(t *testing.T) {
	rc := RateLimitConfig{RequestsPerMinute: 600, Burst: 100, WebfetchPerMinute: 60}
	rc.RateLimitDefaults()
	if rc.RequestsPerMinute != 600 || rc.Burst != 100 || rc.WebfetchPerMinute != 60 {
		t.Errorf("显式值被覆盖: %+v", rc)
	}
}

// boolPtr 测试辅助：Template.Enabled 是 *bool
func boolPtr(b bool) *bool { return &b }
