package config

// Load 深层零值兜底补测。

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadFillsDeepDefaults(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	body := `{"port":0,"bind":"","default":"bing","strategy":"","templates":{"bing":{"type":"api","kind":"api"}},"instances":[{"id":"bing-1","template":"bing","enabled":true}],"moli":{},"mihomoSync":{},"memory":{"backupKeep":0},"webfetch":{}}`
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(p)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Default != "bing" {
		t.Errorf("Default = %q（显式值应保留）", cfg.Default)
	}
	if cfg.Strategy != "round-robin" {
		t.Errorf("Strategy = %q", cfg.Strategy)
	}
	if cfg.Moli.Mode != "cli" || cfg.Moli.Bin != "moli" {
		t.Errorf("moli 兜底 = %q/%q", cfg.Moli.Mode, cfg.Moli.Bin)
	}
	if cfg.Moli.WaitMs != 15000 || cfg.Moli.MaxConcurrent != 4 {
		t.Errorf("moli 数值兜底 = %d/%d", cfg.Moli.WaitMs, cfg.Moli.MaxConcurrent)
	}
	if cfg.WebFetch.DefaultMode != "direct" {
		t.Errorf("webfetch 兜底 = %q", cfg.WebFetch.DefaultMode)
	}
	if cfg.Memory.BackupKeep != 5 {
		t.Errorf("backup keep = %d", cfg.Memory.BackupKeep)
	}
	if cfg.MihomoSync.Mode != "local" || cfg.MihomoSync.Path != "/etc/mihomo/config.yaml" {
		t.Errorf("mihomo sync 兜底 = %q/%q", cfg.MihomoSync.Mode, cfg.MihomoSync.Path)
	}
}
