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
		case "knowledge_search":
			if _, err := tl.call(map[string]any{"query": "q"}); err == nil {
				t.Error("knowledge_search gw nil 应错误")
			}
		case "webfetch":
			if _, err := tl.call(map[string]any{"url": "u"}); err == nil {
				t.Error("webfetch gw nil 应错误")
			}
		case "lib_search":
			if _, err := tl.call(map[string]any{"query": "q"}); err == nil {
				t.Error("lib_search gw nil 应错误")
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

func TestBuildToolsLibImportCall(t *testing.T) {
	gw := &mockSearcher{}
	tools := buildTools(gw, nil)
	for _, tl := range tools {
		if tl.Name == "lib_import" {
			_, err := tl.call(map[string]any{
				"query":    "go",
				"provider": "ddg",
				"results":  []any{map[string]any{"title": "a", "url": "u"}},
			})
			if err != nil {
				t.Errorf("lib_import call 失败: %v", err)
			}
		}
	}
}

func TestBuildToolsLocalDesc(t *testing.T) {
	gw := &mockSearcher{}
	tools := buildTools(gw, []string{"local"})
	for _, tl := range tools {
		if tl.Name == "search_local" {
			if _, err := tl.call(map[string]any{"query": "q"}); err != nil {
				t.Errorf("search_local call 失败: %v", err)
			}
		}
	}
}
