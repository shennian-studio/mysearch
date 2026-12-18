package server

// handleKnowledge / handleSettings 补测。

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"mysearch/internal/config"
)

func TestHandleKnowledge(t *testing.T) {
	s := newHandlerServer(t, &fakeLibService{store: &fakeLibStore{}})
	// GET q → 200（lib 非 nil，KnowledgeSearch 走 fake）
	w := httptest.NewRecorder()
	s.handleKnowledge(w, httptest.NewRequest(http.MethodGet, "/api/knowledge?q=go", nil))
	if w.Code != 200 {
		t.Errorf("GET 应 200, got %d body=%s", w.Code, w.Body.String())
	}
	// POST body query → 200
	w = httptest.NewRecorder()
	s.handleKnowledge(w, httptest.NewRequest(http.MethodPost, "/api/knowledge",
		bytes.NewBufferString(`{"query":"rust"}`)))
	if w.Code != 200 {
		t.Errorf("POST 应 200, got %d", w.Code)
	}
}

func TestHandleKnowledgeNilLib(t *testing.T) {
	// lib nil → KnowledgeSearch 返回 note（不报错）→ 200
	g := NewGateway(&config.Config{}, nil, nil)
	s := newHandlerServer(t, &fakeLibService{})
	s.gw = g
	w := httptest.NewRecorder()
	s.handleKnowledge(w, httptest.NewRequest(http.MethodGet, "/api/knowledge?q=go", nil))
	if w.Code != 200 {
		t.Errorf("nil lib 应 200（note）, got %d body=%s", w.Code, w.Body.String())
	}
}

func TestHandleSettings(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")
	cfg := config.DefaultConfig()
	_ = cfg.Save(cfgPath)
	s := newHandlerServer(t, &fakeLibService{store: &fakeLibStore{}})
	s.cfgPath = cfgPath

	// GET → 200
	w := httptest.NewRecorder()
	s.handleSettings(w, httptest.NewRequest(http.MethodGet, "/api/settings", nil))
	if w.Code != 200 {
		t.Errorf("GET 应 200, got %d", w.Code)
	}
	// POST 非法 JSON → 400
	w = httptest.NewRecorder()
	s.handleSettings(w, httptest.NewRequest(http.MethodPost, "/api/settings", bytes.NewBufferString(`bad`)))
	if w.Code != 400 {
		t.Errorf("非法 JSON 应 400, got %d", w.Code)
	}
	// POST aggregateTimeoutMs<0 → 400
	w = httptest.NewRecorder()
	s.handleSettings(w, httptest.NewRequest(http.MethodPost, "/api/settings",
		bytes.NewBufferString(`{"aggregateTimeoutMs":-1}`)))
	if w.Code != 400 {
		t.Errorf("aggregate 负应 400, got %d body=%s", w.Code, w.Body.String())
	}
	// POST search 校验失败 → 400
	w = httptest.NewRecorder()
	s.handleSettings(w, httptest.NewRequest(http.MethodPost, "/api/settings",
		bytes.NewBufferString(`{"search":{"decayTauDays":-1}}`)))
	if w.Code != 400 {
		t.Errorf("search 校验应 400, got %d", w.Code)
	}
	// POST 合法 → 200
	w = httptest.NewRecorder()
	s.handleSettings(w, httptest.NewRequest(http.MethodPost, "/api/settings",
		bytes.NewBufferString(`{"port":8789}`)))
	if w.Code != 200 {
		t.Errorf("合法 POST 应 200, got %d body=%s", w.Code, w.Body.String())
	}
	// PUT → 405
	w = httptest.NewRecorder()
	s.handleSettings(w, httptest.NewRequest(http.MethodPut, "/api/settings", nil))
	if w.Code != 405 {
		t.Errorf("PUT 应 405, got %d", w.Code)
	}
}
