package mcp

// lib_search 工具测试：语义是"只查本地库、绝不走上游"。
//
// 守住三件事：
//  1. 调用只走 LibSearch，绝不触发 Search（零额度消耗）
//  2. 空结果也返回结构化结果，不报错
//  3. max 会被钳到 1-50

import (
	"errors"
	"strings"
	"testing"

	"mysearch/internal/search"
)

// libMock 记录 lib_search 是否误触上游
type libMock struct {
	mockSearcher
	searchCalled bool
	libCalled    bool
	libQuery     string
	libMax       int
	libResults   []search.Result
	libErr       error
}

func (m *libMock) Search(q, tmpl string, max int, fresh bool) (search.Outcome, error) {
	m.searchCalled = true
	return search.Outcome{}, errors.New("lib_search 不应该调用 Search")
}

func (m *libMock) LibSearch(query string, max int) ([]search.Result, error) {
	m.libCalled = true
	m.libQuery = query
	m.libMax = max
	return m.libResults, m.libErr
}

func findTool(t *testing.T, tools []Tool, name string) *Tool {
	t.Helper()
	for i := range tools {
		if tools[i].Name == name {
			return &tools[i]
		}
	}
	t.Fatalf("缺 %s 工具", name)
	return nil
}

func TestLibSearchToolOnlyHitsLocal(t *testing.T) {
	m := &libMock{libResults: []search.Result{
		{Title: "BM25", URL: "https://x.test/1", Engine: "tavily", Query: "bm25"},
	}}
	tool := findTool(t, buildTools(m, nil), "lib_search")

	res, err := tool.call(map[string]any{"query": "BM25"})
	if err != nil {
		t.Fatalf("lib_search: %v", err)
	}
	// 关键：绝不走上游，否则就是偷额度
	if m.searchCalled {
		t.Fatal("lib_search 绝不能调用 Search（会消耗上游额度）")
	}
	if !m.libCalled || m.libQuery != "BM25" {
		t.Errorf("应调用 LibSearch 并透传 query, got called=%v q=%q", m.libCalled, m.libQuery)
	}
	m2, ok := res.(map[string]any)
	if !ok {
		t.Fatalf("应返回 map, got %T", res)
	}
	if m2["scope"] != "local_library_only" {
		t.Errorf("应标注 scope=local_library_only, got %v", m2["scope"])
	}
	if m2["total"] != 1 {
		t.Errorf("total 应为 1, got %v", m2["total"])
	}
}

func TestLibSearchEmptyReturnsStructured(t *testing.T) {
	m := &libMock{libResults: nil}
	tool := findTool(t, buildTools(m, nil), "lib_search")

	res, err := tool.call(map[string]any{"query": "不存在的东西"})
	if err != nil {
		t.Fatalf("空结果不应报错: %v", err)
	}
	m2 := res.(map[string]any)
	if m2["total"] != 0 {
		t.Errorf("total 应为 0, got %v", m2["total"])
	}
	if _, ok := m2["results"].([]search.Result); !ok {
		t.Errorf("results 应是切片而非 nil, got %T", m2["results"])
	}
}

func TestLibSearchClampsMax(t *testing.T) {
	cases := []struct{ in, want int }{
		{0, 10},
		{-5, 10},
		{3, 3},
		{50, 50},
		{999, 50},
	}
	for _, c := range cases {
		m := &libMock{}
		tool := findTool(t, buildTools(m, nil), "lib_search")
		args := map[string]any{"query": "q"}
		if c.in != 0 {
			args["max_results"] = float64(c.in)
		}
		if _, err := tool.call(args); err != nil {
			t.Fatalf("max=%d: %v", c.in, err)
		}
		if m.libMax != c.want {
			t.Errorf("max=%d 应钳到 %d, got %d", c.in, c.want, m.libMax)
		}
	}
}

func TestLibSearchNilGW(t *testing.T) {
	tool := findTool(t, buildTools(nil, nil), "lib_search")
	if _, err := tool.call(map[string]any{"query": "q"}); err == nil {
		t.Error("gw 为 nil 时应报错")
	}
}

func TestLibSearchPropagatesError(t *testing.T) {
	m := &libMock{libErr: errors.New("index broken")}
	tool := findTool(t, buildTools(m, nil), "lib_search")
	if _, err := tool.call(map[string]any{"query": "q"}); err == nil {
		t.Error("LibSearch 报错时应透传")
	}
}

func TestLibSearchRender(t *testing.T) {
	m := &libMock{libResults: []search.Result{
		{Title: "BM25 Explained", URL: "https://x.test/a", Engine: "exa", Query: "bm25"},
	}}
	tool := findTool(t, buildTools(m, nil), "lib_search")
	res, _ := tool.call(map[string]any{"query": "BM25"})

	txt, ok := tool.render(res)
	if !ok {
		t.Fatal("render 应成功")
	}
	if !strings.Contains(txt, "BM25 Explained") || !strings.Contains(txt, "未调用上游") {
		t.Errorf("render 应包含标题并声明未调上游, got %q", txt)
	}
}

func TestLibSearchRenderEmpty(t *testing.T) {
	m := &libMock{libResults: nil}
	tool := findTool(t, buildTools(m, nil), "lib_search")
	res, _ := tool.call(map[string]any{"query": "nothing"})

	txt, ok := tool.render(res)
	if !ok {
		t.Fatal("render 应成功")
	}
	if !strings.Contains(txt, "未消耗额度") {
		t.Errorf("空结果也应声明未消耗额度, got %q", txt)
	}
}
