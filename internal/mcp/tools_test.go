package mcp

import (
	"testing"
)

func TestBuildToolsCalls(t *testing.T) {
	gw := &mockSearcher{}
	tools := buildTools(gw, []string{"duckduckgo", "baidu"})
	// 聚合后只暴露 search + webfetch
	names := map[string]bool{}
	for _, tl := range tools {
		names[tl.Name] = true
	}
	for _, want := range []string{"search", "webfetch"} {
		if !names[want] {
			t.Errorf("缺工具 %q，实际: %v", want, names)
		}
	}
	// 调 search 的 call（无 source/fresh，服务端控制）
	for _, tl := range tools {
		if tl.Name == "search" {
			if _, err := tl.call(map[string]any{"query": "go", "max_results": float64(5)}); err != nil {
				t.Errorf("search call 失败: %v", err)
			}
			if !gw.called {
				t.Error("search 应调用 gw.Search")
			}
		}
	}
}

func TestBuildToolsNilGW(t *testing.T) {
	tools := buildTools(nil, []string{"x"})
	for _, tl := range tools {
		if tl.Name == "search" {
			if _, err := tl.call(map[string]any{"query": "q"}); err == nil {
				t.Error("gw nil 应返回错误")
			}
		}
	}
}

func TestBuildToolsProviderCall(t *testing.T) {
	gw := &mockSearcher{}
	tools := buildTools(gw, []string{"duckduckgo"})
	for _, tl := range tools {
		if tl.Name == "search" {
			if _, err := tl.call(map[string]any{"query": "go", "max_results": float64(3)}); err != nil {
				t.Errorf("search call 失败: %v", err)
			}
		}
	}
}

func TestBuildToolsKnowledgeSearch(t *testing.T) {
	gw := &mockSearcher{}
	tools := buildTools(gw, nil)
	for _, tl := range tools {
		if tl.Name == "knowledge_search" {
			if _, err := tl.call(map[string]any{"query": "go"}); err != nil {
				t.Errorf("knowledge_search call 失败: %v", err)
			}
		}
	}
}
