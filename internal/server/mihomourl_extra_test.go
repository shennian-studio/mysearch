package server

// mihomoImport url 模式（mode=url 默认）补测。

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMihomoImportURLMode(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(listenerYAML))
	}))
	defer srv.Close()
	s := newHandlerServer(t, &fakeLibService{})
	body, _ := json.Marshal(map[string]any{"url": srv.URL + "/config", "prefix": "u-"})
	w := httptest.NewRecorder()
	s.mihomoImport(w, httptest.NewRequest(http.MethodPost, "/api/proxy/mihomo/import", strings.NewReader(string(body))))
	if w.Code != 200 {
		t.Fatalf("url import 应 200, got %d body=%s", w.Code, w.Body.String())
	}
	if s.cfg.MihomoSync.Mode != "url" {
		t.Errorf("url 模式应存 mode=url, got %q", s.cfg.MihomoSync.Mode)
	}
}
