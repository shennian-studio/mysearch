package main

// mcpCall / mcp-tools / mcp Run 补测：stub server + emitFn 捕获。

import (
	"net/http"
	"testing"
)

func TestMCPCallList(t *testing.T) {
	srv := httptestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/mcp" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"tools":[{"name":"search_all"}]}}`))
	})
	defer srv.Close()

	g := &global{baseURL: srv.URL, timeout: 5}
	res, err := mcpCall(g, "tools/list", nil)
	if err != nil {
		t.Fatalf("mcpCall: %v", err)
	}
	if res == nil {
		t.Fatal("应返回 result")
	}
}

func TestMCPCallErrorMore(t *testing.T) {
	srv := httptestServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"error":{"code":-32601,"message":"method not found"}}`))
	})
	defer srv.Close()

	g := &global{baseURL: srv.URL, timeout: 5}
	if _, err := mcpCall(g, "tools/call", map[string]any{"name": "x"}); err == nil {
		t.Error("MCP error 应返回错误")
	}
}

func TestMCPCallBadJSON(t *testing.T) {
	srv := httptestServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`not json`))
	})
	defer srv.Close()

	g := &global{baseURL: srv.URL, timeout: 5}
	if _, err := mcpCall(g, "tools/list", nil); err == nil {
		t.Error("坏 JSON 应返回错误")
	}
}

func TestMCPCallConnRefused(t *testing.T) {
	g := &global{baseURL: "http://127.0.0.1:1", timeout: 2} // 无服务 → 拒绝
	if _, err := mcpCall(g, "tools/list", nil); err == nil {
		t.Error("连接拒绝应返回错误")
	}
}

func TestMCPToolsRun(t *testing.T) {
	srv := httptestServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"result":{"tools":[{"name":"a"}]}}`))
	})
	defer srv.Close()

	old := emitFn
	t.Cleanup(func() { emitFn = old })
	var emitted any
	emitFn = func(g *global, v any) { emitted = v }

	g := &global{baseURL: srv.URL, timeout: 5}
	for _, c := range commands {
		if c.Name == "mcp-tools" {
			c.Run(g, nil)
			break
		}
	}
	if emitted == nil {
		t.Fatal("mcp-tools 应 emit")
	}
}

func TestMCPRunSuccess(t *testing.T) {
	srv := httptestServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"result":{"content":"ok"}}`))
	})
	defer srv.Close()

	old := emitFn
	t.Cleanup(func() { emitFn = old })
	var emitted any
	emitFn = func(g *global, v any) { emitted = v }

	g := &global{baseURL: srv.URL, timeout: 5}
	for _, c := range commands {
		if c.Name == "mcp" {
			c.Run(g, []string{"search_all", "--arg:query=go"})
			break
		}
	}
	if emitted == nil {
		t.Fatal("mcp 应 emit")
	}
}

func TestMCPRunArgJSON(t *testing.T) {
	srv := httptestServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"result":{"content":"ok"}}`))
	})
	defer srv.Close()

	old := emitFn
	t.Cleanup(func() { emitFn = old })
	var emitted any
	emitFn = func(g *global, v any) { emitted = v }

	g := &global{baseURL: srv.URL, timeout: 5}
	for _, c := range commands {
		if c.Name == "mcp" {
			c.Run(g, []string{"search_all", "--arg-json:max_results=5"})
			break
		}
	}
	if emitted == nil {
		t.Fatal("mcp arg-json 应 emit")
	}
}
