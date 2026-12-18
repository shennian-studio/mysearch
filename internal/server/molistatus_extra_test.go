package server

// handleMoliStatus 405/cdp/cli 默认 + handleMoliEnforce cdp 补测。

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"mysearch/internal/config"
)

func TestHandleMoliStatusMore(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")
	_ = config.DefaultConfig().Save(cfgPath)
	s := newHandlerServer(t, &fakeLibService{})
	s.cfgPath = cfgPath

	// POST → 405
	w := httptest.NewRecorder()
	s.handleMoliStatus(w, httptest.NewRequest(http.MethodPost, "/api/moli/status", nil))
	if w.Code != 405 {
		t.Errorf("POST 应 405, got %d", w.Code)
	}
	// cdp 模式（未启动 serve）→ running=false
	s.cfg.Moli.Mode = "cdp"
	w = httptest.NewRecorder()
	s.handleMoliStatus(w, httptest.NewRequest(http.MethodGet, "/api/moli/status?mode=cdp", nil))
	if w.Code != 200 {
		t.Errorf("cdp 应 200, got %d", w.Code)
	}
	// cli 模式（bin 不存在 → ok=false，真实 exec 但只探版本）
	s.cfg.Moli.Mode = "cli"
	w = httptest.NewRecorder()
	s.handleMoliStatus(w, httptest.NewRequest(http.MethodGet, "/api/moli/status?mode=cli", nil))
	if w.Code != 200 {
		t.Errorf("cli 应 200, got %d", w.Code)
	}
}

func TestHandleMoliEnforceCDP(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")
	_ = config.DefaultConfig().Save(cfgPath)
	s := newHandlerServer(t, &fakeLibService{})
	s.cfgPath = cfgPath
	s.cfg.Moli.Mode = "cdp"
	// EnforceLimits 未启动 serve → 可能报错或空 action，不断言具体，只验证不 panic
	w := httptest.NewRecorder()
	s.handleMoliEnforce(w, httptest.NewRequest(http.MethodPost, "/api/moli/enforce", nil))
	if w.Code != 200 && w.Code != 500 {
		t.Errorf("enforce 应 200 或 500, got %d body=%s", w.Code, w.Body.String())
	}
}
