package server

// handleLibSearch 路由（GET/DELETE）补测。

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHandleLibSearchRoute(t *testing.T) {
	fs := &fakeLibService{}
	s := newHandlerServer(t, fs)
	// GET 路由 → 200
	w := httptest.NewRecorder()
	s.handleLibSearch(w, httptest.NewRequest(http.MethodGet, "/api/lib?q=go", nil))
	if w.Code != 200 {
		t.Errorf("GET 应 200, got %d", w.Code)
	}
	// DELETE 路由（无 hash → 400）
	w = httptest.NewRecorder()
	s.handleLibSearch(w, httptest.NewRequest(http.MethodDelete, "/api/lib", nil))
	if w.Code != 400 {
		t.Errorf("DELETE 无 hash 应 400, got %d", w.Code)
	}
	// PUT → 405
	w = httptest.NewRecorder()
	s.handleLibSearch(w, httptest.NewRequest(http.MethodPut, "/api/lib", nil))
	if w.Code != 405 {
		t.Errorf("PUT 应 405, got %d", w.Code)
	}
}
