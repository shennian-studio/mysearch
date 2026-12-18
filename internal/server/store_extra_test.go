package server

// libServiceAdapter.Store 与 handleLibSearch 405 补测。

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"mysearch/internal/config"
	"mysearch/internal/monitor"
	"mysearch/internal/searchlib"
)

func TestLibServiceAdapterStore(t *testing.T) {
	dir := t.TempDir()
	st, err := searchlib.New(dir + "/lib.db")
	if err != nil {
		t.Fatal(err)
	}
	svc := searchlib.NewService(st)
	adapter := libServiceAdapter{LibService: svc}
	if adapter.Store() == nil {
		t.Error("Store 应非 nil")
	}
	// 真 Gateway 包装：NewGateway + lib 为真 svc（libServiceAdapter.Store）
	g := NewGateway(&config.Config{}, monitor.New("", 10, 20), svc)
	if g.lib.Store() == nil {
		t.Error("Gateway.lib.Store 应非 nil")
	}
}

func TestHandleLibSearchMethod(t *testing.T) {
	s := newHandlerServer(t, &fakeLibService{})
	// PUT → 405
	w := httptest.NewRecorder()
	s.handleLibSearch(w, httptest.NewRequest(http.MethodPut, "/api/lib", nil))
	if w.Code != 405 {
		t.Errorf("PUT 应 405, got %d", w.Code)
	}
}
