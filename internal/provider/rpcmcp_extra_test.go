package provider

// rpcMCP err 分支补测。

import (
	"testing"

	"mysearch/internal/search"
)

func TestRPCMCPBadProxy(t *testing.T) {
	ctx := testCtx("http://127.0.0.1:1")
	ctx.Egress.Proxy = "ftp://bad" // 非法代理 → NewHTTPClient err
	if _, _, err := rpcMCP(ctx, "http://127.0.0.1:1/mcp", "initialize", nil, "", nil); err == nil {
		t.Error("非法代理应报错")
	}
}

func TestRPCMCPConnFail(t *testing.T) {
	ctx := testCtx("http://127.0.0.1:1")
	// 连接失败 → hc.Do err
	if _, _, err := rpcMCP(ctx, "http://127.0.0.1:1/mcp", "initialize", nil, "", nil); err == nil {
		t.Error("连接失败应报错")
	}
}

var _ = search.Ctx{}
