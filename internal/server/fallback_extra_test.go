package server

// fallbackSPA 补测（fstest 虚拟 FS）。

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

func TestFallbackSPA(t *testing.T) {
	sub := fstest.MapFS{
		"index.html":  &fstest.MapFile{Data: []byte("<html>spa</html>")},
		"assets/a.js": &fstest.MapFile{Data: []byte("js")},
	}
	fileServer := http.FileServer(http.FS(sub))
	h := fallbackSPA(fileServer, sub)

	// 命中静态文件 → 200（fileServer 服务）
	w := httptest.NewRecorder()
	h(w, httptest.NewRequest(http.MethodGet, "/assets/a.js", nil))
	if w.Code != 200 {
		t.Errorf("静态文件应 200, got %d", w.Code)
	}
	// API 未命中 → 404 JSON
	w = httptest.NewRecorder()
	h(w, httptest.NewRequest(http.MethodGet, "/api/unknown", nil))
	if w.Code != 404 {
		t.Errorf("API 未命中应 404, got %d", w.Code)
	}
	// 非 API 未命中 → index.html
	w = httptest.NewRecorder()
	h(w, httptest.NewRequest(http.MethodGet, "/some/route", nil))
	if w.Code != 200 || w.Body.String() != "<html>spa</html>" {
		t.Errorf("SPA 回退应 index.html, got %d %q", w.Code, w.Body.String())
	}
}
