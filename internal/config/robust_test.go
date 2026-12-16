package config

import (
	"os"
	"path/filepath"
	"testing"
)

// Load 兜底零值字段（0=默认 语义），且坏配置拒绝启动。
func TestLoadFillsDefaults(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "c.json")
	body := `"port":0,"bind":"","default":"bing","strategy":"","aggregateTimeoutMs":0,"cooldownMs":0,"search":{"algorithm":"","decayTauDays":0,"decayWeight":0,"providerTimeoutMs":0,"maxResults":0,"maxResultsCap":0,"retryCount":0,"retrySleepMs":0,"confidence":{"base":0,"max":0}}`
	os.WriteFile(p, []byte(`{`+body+`,"default":"bing","templates":{"bing":{"type":"api","kind":"api"}},"instances":[{"id":"bing-1","template":"bing","enabled":true}]}`), 0o600)
	cfg, err := Load(p)
	if err != nil {
		t.Fatalf("Load err: %v", err)
	}
	if cfg.Port != 8788 || cfg.Bind != "0.0.0.0" || cfg.Strategy != "round-robin" ||
		cfg.AggregateTimeoutMs != 8000 || cfg.CooldownMs != 30000 {
		t.Errorf("顶层未兜底: port=%d bind=%q strategy=%q agg=%d cool=%d",
			cfg.Port, cfg.Bind, cfg.Strategy, cfg.AggregateTimeoutMs, cfg.CooldownMs)
	}
	s := cfg.Search
	if s.Algorithm != "default" || s.DecayTauDays != 30 || s.DecayWeight != 0.1 ||
		s.ProviderTimeoutMs != 20000 || s.MaxResults != 5 || s.MaxResultsCap != 50 ||
		s.RetryCount != 1 || s.RetrySleepMs != 500 || s.Confidence.Base != 40 || s.Confidence.Max != 100 {
		t.Errorf("search 未兜底: %+v conf=%+v", s, s.Confidence)
	}
}

// bool 显式 false 必须尊重（不被兜底翻转）。
func TestLoadPreservesExplicitFalse(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "c.json")
	os.WriteFile(p, []byte(`{"default":"bing","templates":{"bing":{"type":"api","kind":"api"}},"instances":[{"id":"bing-1","template":"bing","enabled":true}],"cacheFill":false,"search":{"emptyResultIsFailure":false}}`), 0o600)
	cfg, err := Load(p)
	if err != nil {
		t.Fatalf("Load err: %v", err)
	}
	if cfg.CacheFill {
		t.Errorf("cacheFill=false 应保留，被翻转")
	}
	if cfg.Search.EmptyResultIsFailure == nil || *cfg.Search.EmptyResultIsFailure {
		t.Errorf("emptyResultIsFailure=false 应保留")
	}
}

// 坏配置拒绝启动：Load 返回 error，而非带病运行。
func TestLoadRejectsInvalid(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "c.json")
	os.WriteFile(p, []byte(`{"default":"bing","templates":{"bing":{"type":"api","kind":"api"}},"instances":[{"id":"bing-1","template":"bing","enabled":true}],"search":{"confidence":{"max":200}}}`), 0o600)
	if _, err := Load(p); err == nil {
		t.Fatal("非法配置应拒绝启动（Load 返回 err）")
	}
}

// Snapshot 独立深拷贝：改副本不影响原值。
func TestSnapshotIsDeepCopy(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Templates["t1"] = &Template{Label: "orig"}
	snap := cfg.Snapshot()
	snap.Templates["t1"].Label = "changed"
	snap.CooldownMs = 999
	if cfg.Templates["t1"].Label != "orig" {
		t.Errorf("Snapshot 共享 map：改副本影响原值")
	}
	if cfg.CooldownMs == 999 {
		t.Errorf("Snapshot 共享标量")
	}
}
