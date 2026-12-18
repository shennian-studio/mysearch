package searxng

// applyMode ech/direct 补测。

import (
	"testing"

	"mysearch/internal/search"
)

func TestApplyModeEch(t *testing.T) {
	p := NewWithEgress("", "https://x.example", `{"ech":"http://127.0.0.1:10091"}`)
	ctx := testCtx()
	ctx.Egress.Proxy = "http://old:1"
	out := p.applyMode("ech", ctx)
	if out.Egress.Proxy != "http://127.0.0.1:10091" {
		t.Errorf("ech 应设代理, got %q", out.Egress.Proxy)
	}
	// ech 无映射 → 保留原代理
	p2 := NewWithEgress("", "https://x.example", `{}`)
	out2 := p2.applyMode("ech", ctx)
	if out2.Egress.Proxy != "http://old:1" {
		t.Errorf("无 ech 映射应保留, got %q", out2.Egress.Proxy)
	}
	// 未知 mode → 保留
	out3 := p.applyMode("bogus", ctx)
	if out3.Egress.Proxy != "http://old:1" {
		t.Errorf("未知 mode 应保留, got %q", out3.Egress.Proxy)
	}
}

func TestApplyModeDirect(t *testing.T) {
	p := NewWithEgress("", "https://x.example", `{"mihomo":"http://127.0.0.1:10020"}`)
	ctx := testCtx()
	ctx.Egress.Proxy = "http://old:1"
	out := p.applyMode("direct", ctx)
	if out.Egress.Proxy != "" {
		t.Errorf("direct 应清代理, got %q", out.Egress.Proxy)
	}
}

// testCtx 复用现有 helper（provider_test.go 定义）。
var _ = search.Ctx{}
