package server

// handleConfig POST 分支 + healthEntry.Rate 边界补测。

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"mysearch/internal/config"
)

func TestHandleConfigPost(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")
	cfg := config.DefaultConfig()
	_ = cfg.Save(cfgPath)
	s := newHandlerServer(t, &fakeLibService{})
	s.cfgPath = cfgPath

	// GET → 200
	w := httptest.NewRecorder()
	s.handleConfig(w, httptest.NewRequest(http.MethodGet, "/api/config", nil))
	if w.Code != 200 {
		t.Errorf("GET 应 200, got %d", w.Code)
	}
	// POST 非法 JSON → 400
	w = httptest.NewRecorder()
	s.handleConfig(w, httptest.NewRequest(http.MethodPost, "/api/config", bytes.NewBufferString(`bad`)))
	if w.Code != 400 {
		t.Errorf("非法 JSON 应 400, got %d", w.Code)
	}
	// POST 校验失败（decayTauDays<0）→ 400
	w = httptest.NewRecorder()
	s.handleConfig(w, httptest.NewRequest(http.MethodPost, "/api/config",
		bytes.NewBufferString(`{"search":{"decayTauDays":-1}}`)))
	if w.Code != 400 {
		t.Errorf("校验失败应 400, got %d body=%s", w.Code, w.Body.String())
	}
	// POST 合法（改 port）→ 200
	w = httptest.NewRecorder()
	s.handleConfig(w, httptest.NewRequest(http.MethodPost, "/api/config",
		bytes.NewBufferString(`{"port":8789}`)))
	if w.Code != 200 {
		t.Errorf("合法 POST 应 200, got %d body=%s", w.Code, w.Body.String())
	}
	// PUT → 405
	w = httptest.NewRecorder()
	s.handleConfig(w, httptest.NewRequest(http.MethodPut, "/api/config", nil))
	if w.Code != 405 {
		t.Errorf("PUT 应 405, got %d", w.Code)
	}
}

func TestHealthEntryRate(t *testing.T) {
	// nil → 100
	if r := (*healthEntry)(nil).Rate(); r != 100 {
		t.Errorf("nil 应 100, got %d", r)
	}
	// 全零 → 100
	if r := (&healthEntry{}).Rate(); r != 100 {
		t.Errorf("全零应 100, got %d", r)
	}
	// 正常
	if r := (&healthEntry{Success: 3, Failure: 1}).Rate(); r != 75 {
		t.Errorf("3/1 应 75, got %d", r)
	}
	// 全成功 → 100
	if r := (&healthEntry{Success: 5}).Rate(); r != 100 {
		t.Errorf("全成功应 100, got %d", r)
	}
	// r<0 clamp → 0（负成功率，和不为 0）
	if r := (&healthEntry{Success: -1, Failure: 2}).Rate(); r != 0 {
		t.Errorf("负成功率应 0, got %d", r)
	}
	// r>100 clamp → 100（异常健康）
	if r := (&healthEntry{Success: 200, Failure: 0}).Rate(); r != 100 {
		t.Errorf(">100 应钳 100, got %d", r)
	}
}
