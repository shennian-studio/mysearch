package server

// handleLibSearchGet max 参数解析边界补测。

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHandleLibSearchGetMaxInvalid(t *testing.T) {
	s := newHandlerServer(t, &fakeLibService{})
	// max=abc（Atoi 失败）→ 默认 10，不 500
	w := httptest.NewRecorder()
	s.handleLibSearchGet(w, httptest.NewRequest(http.MethodGet, "/api/lib?q=go&max=abc", nil))
	if w.Code != 200 {
		t.Errorf("max=abc 应 200, got %d", w.Code)
	}
	// max=0 → 默认 10
	w = httptest.NewRecorder()
	s.handleLibSearchGet(w, httptest.NewRequest(http.MethodGet, "/api/lib?q=go&max=0", nil))
	if w.Code != 200 {
		t.Errorf("max=0 应 200, got %d", w.Code)
	}
	// max=-5 → 默认 10
	w = httptest.NewRecorder()
	s.handleLibSearchGet(w, httptest.NewRequest(http.MethodGet, "/api/lib?q=go&max=-5", nil))
	if w.Code != 200 {
		t.Errorf("max=-5 应 200, got %d", w.Code)
	}
}
