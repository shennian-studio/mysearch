package server

// handleLogs POST / handleServiceReload / handleMoliControl / handleMoliEnforce 补测。

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"mysearch/internal/config"
)

func TestHandleLogsPost(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")
	cfg := config.DefaultConfig()
	if err := cfg.Save(cfgPath); err != nil {
		t.Fatal(err)
	}
	s := newHandlerServer(t, &fakeLibService{})
	s.cfgPath = cfgPath
	s.cfg.Log.Dir = filepath.Join(dir, "logs")

	// POST clear
	w := httptest.NewRecorder()
	s.handleLogs(w, httptest.NewRequest(http.MethodPost, "/api/logs",
		bytes.NewBufferString(`{"action":"clear","file":"search"}`)))
	if w.Code != 200 {
		t.Errorf("clear 应 200, got %d body=%s", w.Code, w.Body.String())
	}
	// POST level
	w = httptest.NewRecorder()
	s.handleLogs(w, httptest.NewRequest(http.MethodPost, "/api/logs",
		bytes.NewBufferString(`{"action":"level","level":"debug"}`)))
	if w.Code != 200 {
		t.Errorf("level 应 200, got %d", w.Code)
	}
	// POST 未知 action
	w = httptest.NewRecorder()
	s.handleLogs(w, httptest.NewRequest(http.MethodPost, "/api/logs",
		bytes.NewBufferString(`{"action":"bogus"}`)))
	if w.Code != 400 {
		t.Errorf("未知 action 应 400, got %d", w.Code)
	}
	// POST 非法 JSON
	w = httptest.NewRecorder()
	s.handleLogs(w, httptest.NewRequest(http.MethodPost, "/api/logs", bytes.NewBufferString(`bad`)))
	if w.Code != 400 {
		t.Errorf("非法 JSON 应 400, got %d", w.Code)
	}
	// GET（默认 file=search）
	w = httptest.NewRecorder()
	s.handleLogs(w, httptest.NewRequest(http.MethodGet, "/api/logs", nil))
	if w.Code != 200 {
		t.Errorf("GET 应 200, got %d", w.Code)
	}
}

func TestHandleServiceReload(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")
	cfg := config.DefaultConfig()
	cfg.Templates["duckduckgo"] = &config.Template{Name: "duckduckgo", Type: "duckduckgo", Enabled: true, Kind: "scrape"}
	cfg.Instances = []*config.Instance{{ID: "ddg-1", Template: "duckduckgo", Enabled: true}}
	cfg.Default = "duckduckgo"
	if err := cfg.Save(cfgPath); err != nil {
		t.Fatal(err)
	}
	s := newHandlerServer(t, &fakeLibService{})
	s.cfgPath = cfgPath

	// GET → 405
	w := httptest.NewRecorder()
	s.handleServiceReload(w, httptest.NewRequest(http.MethodGet, "/api/service/reload", nil))
	if w.Code != 405 {
		t.Errorf("GET 应 405, got %d", w.Code)
	}
	// POST（config 存在）→ 200
	w = httptest.NewRecorder()
	s.handleServiceReload(w, httptest.NewRequest(http.MethodPost, "/api/service/reload", nil))
	if w.Code != 200 {
		t.Errorf("POST 应 200, got %d body=%s", w.Code, w.Body.String())
	}
	// POST（config 不存在 → 默认配置，仍 200）
	s.cfgPath = filepath.Join(dir, "missing.json")
	w = httptest.NewRecorder()
	s.handleServiceReload(w, httptest.NewRequest(http.MethodPost, "/api/service/reload", nil))
	if w.Code != 200 {
		t.Errorf("缺 config 应 200（默认配置）, got %d", w.Code)
	}
	// POST（config 非法 JSON）→ 500
	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte(`{bad`), 0o644); err != nil {
		t.Fatal(err)
	}
	s.cfgPath = bad
	w = httptest.NewRecorder()
	s.handleServiceReload(w, httptest.NewRequest(http.MethodPost, "/api/service/reload", nil))
	if w.Code != 500 {
		t.Errorf("非法 config 应 500, got %d", w.Code)
	}
}

func TestHandleMoliControlNonCDP(t *testing.T) {
	s := newHandlerServer(t, &fakeLibService{})
	s.cfg.Moli.Mode = "cli" // 非 cdp
	w := httptest.NewRecorder()
	s.handleMoliControl(w, httptest.NewRequest(http.MethodPost, "/api/moli/control?action=start", nil))
	if w.Code != 400 {
		t.Errorf("非 cdp 应 400, got %d", w.Code)
	}
	// GET → 405
	w = httptest.NewRecorder()
	s.handleMoliControl(w, httptest.NewRequest(http.MethodGet, "/api/moli/control", nil))
	if w.Code != 405 {
		t.Errorf("GET 应 405, got %d", w.Code)
	}
	// 非法 action → 400
	s.cfg.Moli.Mode = "cdp"
	w = httptest.NewRecorder()
	s.handleMoliControl(w, httptest.NewRequest(http.MethodPost, "/api/moli/control?action=bogus", nil))
	if w.Code != 400 {
		t.Errorf("非法 action 应 400, got %d", w.Code)
	}
}

func TestHandleMoliEnforceNonCDP(t *testing.T) {
	s := newHandlerServer(t, &fakeLibService{})
	s.cfg.Moli.Mode = "cli"
	w := httptest.NewRecorder()
	s.handleMoliEnforce(w, httptest.NewRequest(http.MethodPost, "/api/moli/enforce", nil))
	if w.Code != 400 {
		t.Errorf("非 cdp 应 400, got %d", w.Code)
	}
	// GET → 405
	w = httptest.NewRecorder()
	s.handleMoliEnforce(w, httptest.NewRequest(http.MethodGet, "/api/moli/enforce", nil))
	if w.Code != 405 {
		t.Errorf("GET 应 405, got %d", w.Code)
	}
}

// TestHandleMoliControlStartReal 测 Stop（真实 ServeManager 未启动 → 报错路径）。
func TestHandleMoliControlStopReal(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")
	cfg := config.DefaultConfig()
	if err := cfg.Save(cfgPath); err != nil {
		t.Fatal(err)
	}
	_ = os.MkdirAll(filepath.Join(dir, "logs"), 0o755)
	s := newHandlerServer(t, &fakeLibService{})
	s.cfgPath = cfgPath
	s.cfg.Moli.Mode = "cdp"
	// Stop 未启动的 serve → 应返回错误（500）或 ok（取决于实现）
	w := httptest.NewRecorder()
	s.handleMoliControl(w, httptest.NewRequest(http.MethodPost, "/api/moli/control?action=stop", nil))
	if w.Code != 200 && w.Code != 500 {
		t.Errorf("stop 应 200 或 500, got %d body=%s", w.Code, w.Body.String())
	}
}
