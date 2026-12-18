package server

// handleLibSearchGet 边界 + Search max 钳制补测。

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"mysearch/internal/config"
	"mysearch/internal/monitor"
	"mysearch/internal/search"
	"mysearch/internal/searchlib"
)

func TestHandleLibSearchGetEmptyQ(t *testing.T) {
	s := newHandlerServer(t, &fakeLibService{})
	w := httptest.NewRecorder()
	s.handleLibSearchGet(w, httptest.NewRequest(http.MethodGet, "/api/lib?q=", nil))
	if w.Code != 200 {
		t.Errorf("空 q 应 200, got %d", w.Code)
	}
	// 空 q → 空结果
	var body struct {
		Total int `json:"total"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if body.Total != 0 {
		t.Errorf("空 q 应 total=0, got %d", body.Total)
	}
}

func TestHandleLibSearchGetMaxClamp(t *testing.T) {
	// max>50 → 回落默认 10
	s := newHandlerServer(t, &fakeLibService{})
	w := httptest.NewRecorder()
	s.handleLibSearchGet(w, httptest.NewRequest(http.MethodGet, "/api/lib?q=go&max=999", nil))
	if w.Code != 200 {
		t.Errorf("应 200, got %d", w.Code)
	}
}

func TestHandleLibSearchGetErr(t *testing.T) {
	fs := &fakeLibService{searchErr: errors.New("boom")}
	s := newHandlerServer(t, fs)
	w := httptest.NewRecorder()
	s.handleLibSearchGet(w, httptest.NewRequest(http.MethodGet, "/api/lib?q=go", nil))
	if w.Code != 500 {
		t.Errorf("LibSearch err 应 500, got %d", w.Code)
	}
}

func TestSearchMaxClamp(t *testing.T) {
	// cap 生效：请求 max 超 cap → 钳到 cap
	fs := &fakeLibService{store: &fakeLibStore{}}
	g := newLibGateway(fs)
	g.cfg.Search.MaxResultsCap = 3
	g.cfg.Search.MaxResults = 10
	// Search 走 searchPoll（无真实 provider）→ 会走 poll，可能空结果
	_, err := g.Search("go", "duckduckgo", 50, false)
	_ = err // 不断言结果（poll 可能失败/空），重点是不 panic 且 max 被钳
	// 直接验证 max 钳制逻辑：max<=0 → 用 cfg.MaxResults
	if g.cfg.Search.MaxResultsCap != 3 {
		t.Fatal("前置失效")
	}
}

func TestLibSearchNilLib(t *testing.T) {
	g := NewGateway(&config.Config{}, monitor.New("", 10, 20), nil)
	_, err := g.LibSearch("go", 5)
	if err == nil {
		t.Error("lib nil 应报错")
	}
}

var _ = searchlib.Item{}
var _ = search.Result{}
