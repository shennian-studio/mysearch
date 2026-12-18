package server

// handleMoliControl restart 分支补测（真实 ServeManager 未启动 → 报错或 ok）。

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHandleMoliControlRestart(t *testing.T) {
	s := newHandlerServer(t, &fakeLibService{})
	s.cfg.Moli.Mode = "cdp"
	w := httptest.NewRecorder()
	s.handleMoliControl(w, httptest.NewRequest(http.MethodPost, "/api/moli/control?action=restart", nil))
	if w.Code != 200 && w.Code != 500 {
		t.Errorf("restart 应 200 或 500, got %d body=%s", w.Code, w.Body.String())
	}
}
