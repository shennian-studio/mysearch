package server

// handleSearxngInstances 405 分支补测（GET 触发真实 Registry 拉取，真测就放）。

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHandleSearxngInstancesMethod(t *testing.T) {
	s := newHandlerServer(t, &fakeLibService{})
	w := httptest.NewRecorder()
	s.handleSearxngInstances(w, httptest.NewRequest(http.MethodPost, "/api/searxng/instances", nil))
	if w.Code != 405 {
		t.Errorf("POST 应 405, got %d", w.Code)
	}
}
