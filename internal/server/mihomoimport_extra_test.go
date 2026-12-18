package server

// mihomoImport 非法 JSON + 无 listeners 补测。

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMihomoImportBadJSON(t *testing.T) {
	s := newHandlerServer(t, &fakeLibService{})
	w := httptest.NewRecorder()
	s.mihomoImport(w, httptest.NewRequest(http.MethodPost, "/api/proxy/mihomo/import", bytes.NewBufferString(`bad`)))
	if w.Code != 400 {
		t.Errorf("非法 JSON 应 400, got %d", w.Code)
	}
}

func TestMihomoImportNoListeners(t *testing.T) {
	s := newHandlerServer(t, &fakeLibService{})
	body := `{"content":"mixed-port: 7890\n"}`
	w := httptest.NewRecorder()
	s.mihomoImport(w, httptest.NewRequest(http.MethodPost, "/api/proxy/mihomo/import", bytes.NewBufferString(body)))
	if w.Code != 200 {
		t.Errorf("无 listeners 应 200（ok=false）, got %d", w.Code)
	}
}
