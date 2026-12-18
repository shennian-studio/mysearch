package server

// HTTP handler 补测：直接调 handler 方法（fake lib + 内存 config）。

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"mysearch/internal/config"
	"mysearch/internal/logx"
	"mysearch/internal/monitor"
)

// newHandlerServer 造一个可调 handler 的 Server（fake lib + 内存配置 + 临时日志目录）。
func newHandlerServer(t *testing.T, fs libService) *Server {
	t.Helper()
	cfg := config.DefaultConfig()
	cfg.Templates["duckduckgo"] = &config.Template{Name: "duckduckgo", Type: "duckduckgo", Enabled: true, Kind: "scrape"}
	cfg.Instances = []*config.Instance{{ID: "ddg-1", Template: "duckduckgo", Enabled: true}}
	cfg.Default = "duckduckgo"
	gw := NewGateway(cfg, monitor.New("", 10, 20), nil)
	gw.lib = fs
	return New(cfg, gw, nil, logx.New(t.TempDir()+"/logs"))
}

func TestHandleLibDelete(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{stats: 5}}
	s := newHandlerServer(t, fs)
	// 无参数 → 400
	w := httptest.NewRecorder()
	s.handleLibDelete(w, httptest.NewRequest(http.MethodGet, "/api/lib/delete", nil))
	if w.Code != 400 {
		t.Errorf("无参应 400, got %d", w.Code)
	}
	// 有参数 → 200
	w = httptest.NewRecorder()
	s.handleLibDelete(w, httptest.NewRequest(http.MethodGet, "/api/lib/delete?content_hash=abc", nil))
	if w.Code != 200 {
		t.Errorf("有参应 200, got %d", w.Code)
	}
	// 用 id 参数
	w = httptest.NewRecorder()
	s.handleLibDelete(w, httptest.NewRequest(http.MethodGet, "/api/lib/delete?id=xyz", nil))
	if w.Code != 200 {
		t.Errorf("id 参应 200, got %d", w.Code)
	}
}

func TestHandleLibDedup(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{dedup: 3}}
	s := newHandlerServer(t, fs)
	w := httptest.NewRecorder()
	s.handleLibDedup(w, httptest.NewRequest(http.MethodGet, "/api/lib/dedup", nil)) // GET → 405
	if w.Code != 405 {
		t.Errorf("GET 应 405, got %d", w.Code)
	}
	w = httptest.NewRecorder()
	s.handleLibDedup(w, httptest.NewRequest(http.MethodPost, "/api/lib/dedup", nil))
	if w.Code != 200 {
		t.Errorf("POST 应 200, got %d", w.Code)
	}
}

func TestHandleLibIndexStats(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{idxStats: 10, idxFields: []string{"title"}, idxCount: 3}}
	s := newHandlerServer(t, fs)
	w := httptest.NewRecorder()
	s.handleLibIndexStats(w, httptest.NewRequest(http.MethodPost, "/api/lib/index-stats", nil)) // POST → 405
	if w.Code != 405 {
		t.Errorf("POST 应 405, got %d", w.Code)
	}
	w = httptest.NewRecorder()
	s.handleLibIndexStats(w, httptest.NewRequest(http.MethodGet, "/api/lib/index-stats", nil))
	if w.Code != 200 {
		t.Errorf("GET 应 200, got %d", w.Code)
	}
}

func TestHandleLibIndexDict(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{idxDict: []string{"go", "rust"}}}
	s := newHandlerServer(t, fs)
	w := httptest.NewRecorder()
	s.handleLibIndexDict(w, httptest.NewRequest(http.MethodGet, "/api/lib/index-dict", nil))
	if w.Code != 200 {
		t.Errorf("应 200, got %d", w.Code)
	}
	var body struct {
		Field string `json:"field"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if body.Field != "title" {
		t.Errorf("默认 field 应 title, got %q", body.Field)
	}
}

func TestHandleLibIndexDoc(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{idxDoc: map[string]interface{}{"title": "x"}}}
	s := newHandlerServer(t, fs)
	w := httptest.NewRecorder()
	s.handleLibIndexDoc(w, httptest.NewRequest(http.MethodGet, "/api/lib/index-doc", nil)) // 无 id → 400
	if w.Code != 400 {
		t.Errorf("无 id 应 400, got %d", w.Code)
	}
	w = httptest.NewRecorder()
	s.handleLibIndexDoc(w, httptest.NewRequest(http.MethodGet, "/api/lib/index-doc?id=a", nil))
	if w.Code != 200 {
		t.Errorf("有 id 应 200, got %d", w.Code)
	}
}

func TestHandleLibJournalMode(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{journal: "wal", setJm: "delete"}}
	s := newHandlerServer(t, fs)
	// GET
	w := httptest.NewRecorder()
	s.handleLibJournalMode(w, httptest.NewRequest(http.MethodGet, "/api/lib/journal-mode", nil))
	if w.Code != 200 {
		t.Errorf("GET 应 200, got %d", w.Code)
	}
	// POST 合法
	w = httptest.NewRecorder()
	s.handleLibJournalMode(w, httptest.NewRequest(http.MethodPost, "/api/lib/journal-mode", bytes.NewBufferString(`{"mode":"delete"}`)))
	if w.Code != 200 {
		t.Errorf("POST 应 200, got %d", w.Code)
	}
	// POST 空 mode → 400
	w = httptest.NewRecorder()
	s.handleLibJournalMode(w, httptest.NewRequest(http.MethodPost, "/api/lib/journal-mode", bytes.NewBufferString(`{"mode":""}`)))
	if w.Code != 400 {
		t.Errorf("空 mode 应 400, got %d", w.Code)
	}
	// POST 非法 JSON → 400
	w = httptest.NewRecorder()
	s.handleLibJournalMode(w, httptest.NewRequest(http.MethodPost, "/api/lib/journal-mode", bytes.NewBufferString(`bad`)))
	if w.Code != 400 {
		t.Errorf("非法 JSON 应 400, got %d", w.Code)
	}
	// PUT → 405
	w = httptest.NewRecorder()
	s.handleLibJournalMode(w, httptest.NewRequest(http.MethodPut, "/api/lib/journal-mode", nil))
	if w.Code != 405 {
		t.Errorf("PUT 应 405, got %d", w.Code)
	}
}

func TestHandleLibImport(t *testing.T) {
	fs := &fakeLibService{}
	s := newHandlerServer(t, fs)
	w := httptest.NewRecorder()
	s.handleLibImport(w, httptest.NewRequest(http.MethodGet, "/api/lib/import", nil)) // GET → 405
	if w.Code != 405 {
		t.Errorf("GET 应 405, got %d", w.Code)
	}
	w = httptest.NewRecorder()
	s.handleLibImport(w, httptest.NewRequest(http.MethodPost, "/api/lib/import", bytes.NewBufferString(`bad`)))
	if w.Code != 400 {
		t.Errorf("非法 JSON 应 400, got %d", w.Code)
	}
	w = httptest.NewRecorder()
	s.handleLibImport(w, httptest.NewRequest(http.MethodPost, "/api/lib/import",
		bytes.NewBufferString(`{"query":"go","provider":"ddg","results":[{"title":"a","url":"u"}]}`)))
	if w.Code != 200 {
		t.Errorf("POST 应 200, got %d, body=%s", w.Code, w.Body.String())
	}
}

func TestHandleMemoryImport(t *testing.T) {
	fs := &fakeLibService{}
	s := newHandlerServer(t, fs)
	w := httptest.NewRecorder()
	s.handleMemoryImport(w, httptest.NewRequest(http.MethodGet, "/api/lib/import-items", nil)) // GET → 405
	if w.Code != 405 {
		t.Errorf("GET 应 405, got %d", w.Code)
	}
	w = httptest.NewRecorder()
	s.handleMemoryImport(w, httptest.NewRequest(http.MethodPost, "/api/lib/import-items", bytes.NewBufferString(`bad`)))
	if w.Code != 400 {
		t.Errorf("非法 JSON 应 400, got %d", w.Code)
	}
	w = httptest.NewRecorder()
	s.handleMemoryImport(w, httptest.NewRequest(http.MethodPost, "/api/lib/import-items", bytes.NewBufferString(`{"items":[]}`)))
	if w.Code != 200 {
		t.Errorf("POST 应 200, got %d", w.Code)
	}
}

func TestHandleMonitorLib(t *testing.T) {
	fs := &fakeLibService{}
	s := newHandlerServer(t, fs)
	w := httptest.NewRecorder()
	s.handleMonitorLib(w, httptest.NewRequest(http.MethodPost, "/api/monitor/lib", nil)) // POST → 405
	if w.Code != 405 {
		t.Errorf("POST 应 405, got %d", w.Code)
	}
	w = httptest.NewRecorder()
	s.handleMonitorLib(w, httptest.NewRequest(http.MethodGet, "/api/monitor/lib", nil))
	if w.Code != 200 {
		t.Errorf("GET 应 200, got %d", w.Code)
	}
}

func TestHandleJournalModeNilLib(t *testing.T) {
	// lib 为 nil → 500
	s := newHandlerServer(t, nil)
	w := httptest.NewRecorder()
	s.handleLibJournalMode(w, httptest.NewRequest(http.MethodGet, "/api/lib/journal-mode", nil))
	if w.Code != 500 {
		t.Errorf("lib nil 应 500, got %d", w.Code)
	}
}
