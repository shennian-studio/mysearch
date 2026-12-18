package provider

// rpcMCP SSE 响应 + rpc error 分支补测。

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRPCMCPSSE(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"jsonrpc\":\"2.0\",\"id\":1,\"result\":{\"ok\":true}}\n\n"))
	}))
	defer srv.Close()
	res, _, err := rpcMCP(testCtx(srv.URL), srv.URL+"/mcp", "initialize", nil, "", nil)
	if err != nil {
		t.Fatalf("SSE rpcMCP 失败: %v", err)
	}
	if res["ok"] != true {
		t.Errorf("SSE 解析结果 = %v", res)
	}
}

func TestRPCMCPRPCError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"error":{"message":"bad method"}}`))
	}))
	defer srv.Close()
	if _, _, err := rpcMCP(testCtx(srv.URL), srv.URL+"/mcp", "bogus", nil, "", nil); err == nil {
		t.Error("rpc error 应报错")
	}
}
