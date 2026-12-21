package config

import (
	"os"
	"path/filepath"
	"testing"
)

// TestConfigGlobalAccessors 覆盖配置全局访问器（Set/Get/Snapshot）与模板/实例/池查询。
func TestConfigGlobalAccessors(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	body := `{
  "port": 8899,
  "default": "duckduckgo",
  "templates": {
    "bing": {"name":"bing","type":"bing","enabled":true},
    "duckduckgo": {"name":"duckduckgo","type":"duckduckgo","enabled":true}
  },
  "instances": [
    {"id":"bing-1","template":"bing","name":"B1","enabled":true},
    {"id":"bing-2","template":"bing","name":"B2","enabled":false}
  ],
  "proxyPools": {"p1": {"proxyUrl":"http://127.0.0.1:1"}}
}`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	Set(cfg)
	if Get() == nil {
		t.Fatal("Get() 应返回已 Set 的配置")
	}

	// TemplateNames：列出全部模板名（排序）
	names := cfg.TemplateNames()
	if len(names) != 2 || names[0] != "bing" || names[1] != "duckduckgo" {
		t.Errorf("TemplateNames = %v, want [bing duckduckgo]", names)
	}

	// Template：存在 / 不存在
	if tmpl := cfg.Template("bing"); tmpl == nil {
		t.Error("Template(bing) 应非 nil")
	}
	if tmpl := cfg.Template("ghost"); tmpl != nil {
		t.Error("Template(ghost) 应为 nil")
	}

	// InstancesFor：只返回启用的实例
	insts := cfg.InstancesFor("bing")
	if len(insts) != 1 || insts[0].ID != "bing-1" {
		t.Errorf("InstancesFor(bing) = %v", insts)
	}
	if len(cfg.InstancesFor("duckduckgo")) != 0 {
		t.Error("InstancesFor(duckduckgo) 应为空（无该模板实例）")
	}

	// Pool：存在 / 不存在 / 空名
	if cfg.Pool("p1") == nil {
		t.Error("Pool(p1) 应非 nil")
	}
	if cfg.Pool("ghost") != nil {
		t.Error("Pool(ghost) 应为 nil")
	}
	if cfg.Pool("") != nil {
		t.Error("Pool(\"\") 应为 nil")
	}

	// MemoryBackup / MemoryDedup 读取配置值
	cfg.Memory.BackupIntervalSec = 60
	cfg.Memory.BackupKeep = 7
	cfg.Memory.DedupIntervalSec = 120
	if sec, keep := cfg.MemoryBackup(); sec != 60 || keep != 7 {
		t.Errorf("MemoryBackup = (%d,%d), want (60,7)", sec, keep)
	}
	if d := cfg.MemoryDedup(); d != 120 {
		t.Errorf("MemoryDedup = %d, want 120", d)
	}

	// isLocal：本地出口标记（空 / local: 前缀 / 本机 前缀）
	if !isLocal("") {
		t.Error("isLocal(\"\") 应为 true")
	}
	if !isLocal("local:1234") {
		t.Error("isLocal(local:...) 应为 true")
	}
	if !isLocal("本机") {
		t.Error("isLocal(本机) 应为 true")
	}
	if isLocal("http://example.com:8080") {
		t.Error("isLocal(http://example.com) 应为 false")
	}
}

// TestEgressOf 覆盖出口解析（代理池引用 / 空配置）。
func TestEgressOf(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	body := `{
  "default": "duckduckgo",
  "templates": {"bing": {"name":"bing","type":"bing","enabled":true}, "duckduckgo": {"name":"duckduckgo","type":"duckduckgo","enabled":true}},
  "instances": [{"id":"b1","template":"bing","enabled":true,"proxyPool":"p1"}],
  "proxyPools": {"p1": {"proxyUrl":"http://127.0.0.1:8080"}}
}`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	insts := cfg.InstancesFor("bing")
	if len(insts) == 0 {
		t.Fatal("应有 1 个实例")
	}
	proxy, noProxy, family, _ := cfg.EgressOf(insts[0])
	if proxy == "" {
		t.Error("引用代理池时应解析出 proxy")
	}
	_ = noProxy
	_ = family

	// nil 实例不应 panic
	if p, _, _, _ := cfg.EgressOf(nil); p != "" {
		t.Errorf("EgressOf(nil).proxy = %q, want 空", p)
	}
}

// TestSaveAndApply 覆盖配置持久化（Save/Apply 往返）。
func TestSaveAndApply(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(`{"port":8899,"default":"duckduckgo","templates":{"duckduckgo":{"name":"duckduckgo","type":"duckduckgo","enabled":true}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	cfg.Port = 9123
	if err := cfg.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	again, err := Load(path)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if again.Port != 9123 {
		t.Errorf("Save/Load 往返 port = %d, want 9123", again.Port)
	}
}
