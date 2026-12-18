package server

// handleSearxngTest 参数校验分支补测（不触发真实 moli 网络调用）。

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHandleSearxngTestValidation(t *testing.T) {
	s := newHandlerServer(t, &fakeLibService{})
	// GET → 405
	w := httptest.NewRecorder()
	s.handleSearxngTest(w, httptest.NewRequest(http.MethodGet, "/api/searxng/test", nil))
	if w.Code != 405 {
		t.Errorf("GET 应 405, got %d", w.Code)
	}
	// 非法 JSON → 400
	w = httptest.NewRecorder()
	s.handleSearxngTest(w, httptest.NewRequest(http.MethodPost, "/api/searxng/test", bytes.NewBufferString(`bad`)))
	if w.Code != 400 {
		t.Errorf("非法 JSON 应 400, got %d", w.Code)
	}
	// 空 url → 400
	w = httptest.NewRecorder()
	s.handleSearxngTest(w, httptest.NewRequest(http.MethodPost, "/api/searxng/test", bytes.NewBufferString(`{"url":""}`)))
	if w.Code != 400 {
		t.Errorf("空 url 应 400, got %d", w.Code)
	}
	// bad url → 400
	w = httptest.NewRecorder()
	s.handleSearxngTest(w, httptest.NewRequest(http.MethodPost, "/api/searxng/test", bytes.NewBufferString(`{"url":"::bad::"}`)))
	if w.Code != 400 {
		t.Errorf("bad url 应 400, got %d", w.Code)
	}
	// unknown mode → 400
	w = httptest.NewRecorder()
	s.handleSearxngTest(w, httptest.NewRequest(http.MethodPost, "/api/searxng/test", bytes.NewBufferString(`{"url":"https://searx.be","mode":"bogus"}`)))
	if w.Code != 400 {
		t.Errorf("unknown mode 应 400, got %d body=%s", w.Code, w.Body.String())
	}
}
