package server

// handleHealthz 503 + handleWebFetch 参数校验补测。

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"mysearch/internal/config"
)

func TestHandleHealthzInvalidConfig(t *testing.T) {
	s := newHandlerServer(t, &fakeLibService{})
	// 造非法 config（decayTauDays < 0，顶层 Validate 检查）
	s.cfg.Search.DecayTauDays = -1
	w := httptest.NewRecorder()
	s.handleHealthz(w, httptest.NewRequest(http.MethodGet, "/api/healthz", nil))
	if w.Code != 503 {
		t.Errorf("非法 config 应 503, got %d body=%s", w.Code, w.Body.String())
	}
}

func TestHandleWebFetchValidation(t *testing.T) {
	s := newHandlerServer(t, &fakeLibService{})
	// GET → 405
	w := httptest.NewRecorder()
	s.handleWebFetch(w, httptest.NewRequest(http.MethodGet, "/api/webfetch", nil))
	if w.Code != 405 {
		t.Errorf("GET 应 405, got %d", w.Code)
	}
	// 非法 JSON → 400
	w = httptest.NewRecorder()
	s.handleWebFetch(w, httptest.NewRequest(http.MethodPost, "/api/webfetch", bytes.NewBufferString(`bad`)))
	if w.Code != 400 {
		t.Errorf("非法 JSON 应 400, got %d", w.Code)
	}
	// 空 url → 400
	w = httptest.NewRecorder()
	s.handleWebFetch(w, httptest.NewRequest(http.MethodPost, "/api/webfetch", bytes.NewBufferString(`{"url":""}`)))
	if w.Code != 400 {
		t.Errorf("空 url 应 400, got %d", w.Code)
	}
}

var _ = config.DefaultConfig
