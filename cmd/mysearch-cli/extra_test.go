package main

// CLI 纯逻辑补测：apiError.Error / fail/failHint（panic）/ newClient / mcpCall（mock server）。
// 全部无实战路径，不启动服务。

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAPIErrorString(t *testing.T) {
	e := &apiError{Status: 404, Msg: "not found"}
	if e.Error() != "not found" {
		t.Errorf("Error() = %q", e.Error())
	}
}

// recoverExit 捕获 fail/failHint 抛出的 exitError。
func recoverExit(t *testing.T, fn func()) (code int, msg, hint string) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			e, ok := r.(*exitError)
			if !ok {
				t.Fatalf("panic 不是 exitError: %v", r)
			}
			code, msg, hint = e.Code, e.Err, e.Hint
		}
	}()
	fn()
	t.Fatal("应 panic")
	return
}

func TestFailPanics(t *testing.T) {
	code, msg, hint := recoverExit(t, func() { fail(42, "错误 %d", 7) })
	if code != 42 || msg != "错误 7" || hint != "" {
		t.Errorf("fail 结果 = %d/%q/%q", code, msg, hint)
	}
}

func TestFailHintPanics(t *testing.T) {
	code, msg, hint := recoverExit(t, func() { failHint(1, "查询失败", "用 --provider 指定") })
	if code != 1 || msg != "查询失败" || hint != "用 --provider 指定" {
		t.Errorf("failHint 结果 = %d/%q/%q", code, msg, hint)
	}
}

func TestNewClient(t *testing.T) {
	g := &global{baseURL: "http://x:8788/", token: "tok", timeout: 5}
	c := newClient(g)
	if c.baseURL != "http://x:8788" { // 尾部 / 被去除
		t.Errorf("baseURL = %q", c.baseURL)
	}
	if c.token != "tok" || c.timeout != 5 {
		t.Errorf("token/timeout 透传异常: %+v", c)
	}
	if c.http == nil {
		t.Error("http client 应创建")
	}
}

func TestMCPCallSuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/mcp" {
			t.Errorf("路径 = %q, want /mcp", r.URL.Path)
		}
		if r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("Content-Type = %q", r.Header.Get("Content-Type"))
		}
		if r.Header.Get("Authorization") != "Bearer tok" {
			t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
		}
		w.WriteHeader(200)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"jsonrpc": "2.0", "id": 1,
			"result": map[string]any{"content": "ok"},
		})
	}))
	defer srv.Close()
	g := &global{baseURL: srv.URL, token: "tok", timeout: 5}
	res, err := mcpCall(g, "tools/list", nil)
	if err != nil {
		t.Fatalf("mcpCall 失败: %v", err)
	}
	if res["content"] != "ok" {
		t.Errorf("result = %v", res)
	}
}

func TestMCPCallError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "method not found"})
	}))
	defer srv.Close()
	g := &global{baseURL: srv.URL, timeout: 5}
	if _, err := mcpCall(g, "bad/method", nil); err == nil {
		t.Error("MCP error 响应应返回错误")
	} else if !strings.Contains(err.Error(), "method not found") {
		t.Errorf("错误信息 = %q", err.Error())
	}
}

func TestMCPCallUnreachable(t *testing.T) {
	g := &global{baseURL: "http://127.0.0.1:1", timeout: 1} // 无监听
	if _, err := mcpCall(g, "tools/list", nil); err == nil {
		t.Error("服务不可达应返回错误")
	}
}
