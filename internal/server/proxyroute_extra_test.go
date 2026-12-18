package server

// handleProxy 路由分发 404 补测。

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHandleProxyNotFound(t *testing.T) {
	s := newHandlerServer(t, &fakeLibService{})
	// 未知 action → 404
	w := httptest.NewRecorder()
	s.handleProxy(w, httptest.NewRequest(http.MethodPost, "/api/proxy/bogus", nil))
	if w.Code != 404 {
		t.Errorf("未知 action 应 404, got %d", w.Code)
	}
	// 已知 action 但错误方法 → 404（分发只认 POST）
	w = httptest.NewRecorder()
	s.handleProxy(w, httptest.NewRequest(http.MethodGet, "/api/proxy/test", nil))
	if w.Code != 404 {
		t.Errorf("GET test 应 404, got %d", w.Code)
	}
}
