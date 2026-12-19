package mcp

// buildTools 补测：nil-GW 全分支、webfetch render、lib_* call。

import (
	"testing"

	"mysearch/internal/webfetch"
)

func TestBuildToolsNilGWMore(t *testing.T) {
	tools := buildTools(nil, []string{"x"})
	for _, tl := range tools {
		switch tl.Name {
		case "search":
			if _, err := tl.call(map[string]any{"query": "q"}); err == nil {
				t.Error("search gw nil 应错误")
			}
		case "webfetch":
			if _, err := tl.call(map[string]any{"url": "u"}); err == nil {
				t.Error("webfetch gw nil 应错误")
			}
		}
	}
}

func TestBuildToolsWebfetchCallAndRender(t *testing.T) {
	gw := &mockSearcher{}
	tools := buildTools(gw, nil)
	var fetchTool *Tool
	for i := range tools {
		if tools[i].Name == "webfetch" {
			fetchTool = &tools[i]
			break
		}
	}
	if fetchTool == nil {
		t.Fatal("缺 webfetch 工具")
	}
	// call：默认 wait_ms=0
	out, err := fetchTool.call(map[string]any{"url": "https://a.com"})
	if err != nil {
		t.Fatalf("webfetch call 失败: %v", err)
	}
	if r, ok := out.(webfetch.Result); !ok || r.URL != "https://a.com" {
		t.Errorf("webfetch 应返回 Result: %+v", out)
	}
	// render：正确类型 → 非空；错误类型 → ("",false)
	if s, ok := fetchTool.render(out); !ok || s == "" {
		t.Errorf("render 应成功: %q %v", s, ok)
	}
	if _, ok := fetchTool.render("not-a-result"); ok {
		t.Error("render 错误类型应 ok=false")
	}
}

func TestBuildToolsLocalDesc(t *testing.T) {
	gw := &mockSearcher{}
	tools := buildTools(gw, []string{"local"})
	for _, tl := range tools {
		if tl.Name == "search" {
			if _, err := tl.call(map[string]any{"query": "q"}); err != nil {
				t.Errorf("search call 失败: %v", err)
			}
		}
	}
}
