package server

// logDir 相对路径/空 补测。

import (
	"path/filepath"
	"testing"

	"mysearch/internal/config"
)

func TestLogDir(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")
	cfg := config.DefaultConfig()
	_ = cfg.Save(cfgPath)
	s := newHandlerServer(t, &fakeLibService{})
	s.cfgPath = cfgPath

	// 相对路径 → 拼到 cfgPath 目录
	s.cfg.Log.Dir = "rel/logs"
	if got := s.logDir(); got != filepath.Join(dir, "rel", "logs") {
		t.Errorf("相对路径应拼 cfg 目录, got %q", got)
	}
	// 绝对路径 → 原样
	s.cfg.Log.Dir = "/abs/logs"
	if got := s.logDir(); got != "/abs/logs" {
		t.Errorf("绝对路径应原样, got %q", got)
	}
	// 空 → data/logs
	s.cfg.Log.Dir = ""
	if got := s.logDir(); got != "data/logs" {
		t.Errorf("空应 data/logs, got %q", got)
	}
}
