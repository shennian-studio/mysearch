package server

// proxyTest / fetchMihomoRemote 补测（httptest 本地端点）。

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProxyTest(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	defer target.Close()
	s := newHandlerServer(t, &fakeLibService{})

	// 正常目标 → 200 ok
	w := httptest.NewRecorder()
	s.proxyTest(w, httptest.NewRequest(http.MethodPost, "/api/proxy/test",
		bytes.NewBufferString(`{"proxyUrl":"","target":"`+target.URL+`","timeoutMs":3000}`)))
	if w.Code != 200 {
		t.Errorf("应 200, got %d body=%s", w.Code, w.Body.String())
	}
	// 非法 JSON → 400
	w = httptest.NewRecorder()
	s.proxyTest(w, httptest.NewRequest(http.MethodPost, "/api/proxy/test", bytes.NewBufferString(`bad`)))
	if w.Code != 400 {
		t.Errorf("非法 JSON 应 400, got %d", w.Code)
	}
	// 无效代理地址 → ok=false
	w = httptest.NewRecorder()
	s.proxyTest(w, httptest.NewRequest(http.MethodPost, "/api/proxy/test",
		bytes.NewBufferString(`{"proxyUrl":"::bad::","target":"`+target.URL+`"}`)))
	if w.Code != 200 {
		t.Errorf("无效代理应 200(ok=false), got %d", w.Code)
	}
	// 不支持协议 → ok=false
	w = httptest.NewRecorder()
	s.proxyTest(w, httptest.NewRequest(http.MethodPost, "/api/proxy/test",
		bytes.NewBufferString(`{"proxyUrl":"ftp://x","target":"`+target.URL+`"}`)))
	if w.Code != 200 {
		t.Errorf("ftp 应 200(ok=false), got %d", w.Code)
	}
	// 连接失败 → ok=false
	w = httptest.NewRecorder()
	s.proxyTest(w, httptest.NewRequest(http.MethodPost, "/api/proxy/test",
		bytes.NewBufferString(`{"proxyUrl":"","target":"http://127.0.0.1:1","timeoutMs":1000}`)))
	if w.Code != 200 {
		t.Errorf("连不上应 200(ok=false), got %d", w.Code)
	}
}

func TestFetchMihomoRemote(t *testing.T) {
	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("mixed-port: 7890"))
	}))
	defer ok.Close()
	b, err := fetchMihomoRemote(ok.URL)
	if err != nil || len(b) == 0 {
		t.Errorf("成功应返回内容: %v", err)
	}
	// 非 http(s) → 报错
	if _, err := fetchMihomoRemote("ftp://x"); err == nil {
		t.Error("非 http 应报错")
	}
	// 404 → 报错
	nf := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer nf.Close()
	if _, err := fetchMihomoRemote(nf.URL); err == nil {
		t.Error("404 应报错")
	}
	// 空响应 → 报错
	empty := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer empty.Close()
	if _, err := fetchMihomoRemote(empty.URL); err == nil {
		t.Error("空响应应报错")
	}
}
