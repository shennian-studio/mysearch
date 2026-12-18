package server

// loadListeners / mihomoPreview err 分支补测。

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLoadListenersPathErr(t *testing.T) {
	s := newHandlerServer(t, &fakeLibService{})
	// 不存在路径 → err
	_, _, err := s.loadListeners(&mihomoBody{Path: "/nonexistent/mihomo.yaml"})
	if err == nil {
		t.Error("坏路径应报错")
	}
	// content 优先 → 直接解析
	ls, source, err := s.loadListeners(&mihomoBody{Content: listenerYAML})
	if err != nil || source != "content" || len(ls) != 2 {
		t.Errorf("content 应 2 listeners: n=%d src=%q err=%v", len(ls), source, err)
	}
}

func TestMihomoPreviewBadJSON(t *testing.T) {
	s := newHandlerServer(t, &fakeLibService{})
	w := httptest.NewRecorder()
	s.mihomoPreview(w, httptest.NewRequest(http.MethodPost, "/api/proxy/mihomo/preview", bytes.NewBufferString(`bad`)))
	if w.Code != 400 {
		t.Errorf("非法 JSON 应 400, got %d", w.Code)
	}
}
