package mcp

// MCP 协议层测试：initialize / tools/list / tools/call / 错误分支。
// 用假的 Searcher，不触网。

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"mysearch/internal/search"
	"mysearch/internal/webfetch"
)

type fakeSearcher struct {
	lastQuery string
	lastTmpl  string
	lastMax   int
	fresh     bool
	out       search.Outcome
	err       error
	knowledge map[string]any
}

func (f *fakeSearcher) Search(query, tmpl string, max int, fresh bool) (search.Outcome, error) {
	f.lastQuery, f.lastTmpl, f.lastMax, f.fresh = query, tmpl, max, fresh
	return f.out, f.err
}

func (f *fakeSearcher) KnowledgeSearch(query string) (map[string]any, error) {
	f.lastQuery = query
	return f.knowledge, nil
}

func (f *fakeSearcher) WebFetch(rawURL string, waitMs int) (webfetch.Result, error) {
	return webfetch.Result{URL: rawURL, Title: "T", Text: "body", TextLen: 4}, nil
}

func (f *fakeSearcher) LibSearch(query string, max int) ([]search.Result, error) {
	return nil, nil
}

func (f *fakeSearcher) LibImport(query, provider string, results []search.Result, raw map[string]any, confidence int) (int, error) {
	return 0, nil
}

func (f *fakeSearcher) DedupLib() (int64, error) {
	return 0, nil
}

func rpc(t *testing.T, h http.HandlerFunc, body string) map[string]any {
	t.Helper()
	req := httptest.NewRequest("POST", "/mcp", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h(w, req)
	var m map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil {
		t.Fatalf("decode response %q: %v", w.Body.String(), err)
	}
	return m
}

func TestInitialize(t *testing.T) {
	f := &fakeSearcher{}
	h := Handler(f, []string{"bing"})
	res := rpc(t, h, `{"jsonrpc":"2.0","id":1,"method":"initialize"}`)
	result, ok := res["result"].(map[string]any)
	if !ok {
		t.Fatalf("initialize should return result: %v", res)
	}
	if result["protocolVersion"] == nil {
		t.Errorf("missing protocolVersion: %v", result)
	}
	si, _ := result["serverInfo"].(map[string]any)
	if si["name"] != "mysearch" {
		t.Errorf("serverInfo.name = %v", si["name"])
	}
}

func TestToolsList(t *testing.T) {
	f := &fakeSearcher{}
	h := Handler(f, []string{"bing", "baidu-moli"})
	res := rpc(t, h, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	result, _ := res["result"].(map[string]any)
	list, _ := result["tools"].([]any)
	if len(list) == 0 {
		t.Fatal("tools/list should return tools")
	}
	names := map[string]bool{}
	for _, raw := range list {
		tool := raw.(map[string]any)
		names[tool["name"].(string)] = true
		if tool["inputSchema"] == nil {
			t.Errorf("tool %v missing inputSchema", tool["name"])
		}
	}
	if !names["search_all"] {
		t.Error("search_all tool should exist")
	}
	if !names["search_bing"] {
		t.Error("per-template tool should exist (search_bing)")
	}
	if !names["knowledge_search"] {
		t.Error("knowledge_search tool should exist")
	}
}

func TestToolsCallSearchAll(t *testing.T) {
	f := &fakeSearcher{out: search.Outcome{
		Results:  []search.Result{{Title: "Go", URL: "https://go.dev"}},
		Provider: "bing",
	}}
	h := Handler(f, []string{"bing"})
	res := rpc(t, h, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"search_all","arguments":{"query":"go","max_results":5}}}`)
	result, _ := res["result"].(map[string]any)
	content, _ := result["content"].([]any)
	if len(content) == 0 {
		t.Fatalf("should return content: %v", res)
	}
	text := content[0].(map[string]any)["text"].(string)
	if !strings.Contains(text, "go.dev") {
		t.Errorf("content should contain result: %q", text)
	}
	if f.lastQuery != "go" {
		t.Errorf("query should pass through, got %q", f.lastQuery)
	}
	if f.lastMax != 5 {
		t.Errorf("max_results should pass through, got %d", f.lastMax)
	}
}

func TestToolsCallTemplateTool(t *testing.T) {
	f := &fakeSearcher{out: search.Outcome{Provider: "baidu-moli"}}
	h := Handler(f, []string{"baidu-moli"})
	res := rpc(t, h, `{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"search_baidu-moli","arguments":{"query":"go"}}}`)
	if res["error"] != nil {
		t.Fatalf("template tool call failed: %v", res["error"])
	}
	if f.lastTmpl != "baidu-moli" {
		t.Errorf("template should be passed as provider, got %q", f.lastTmpl)
	}
}

func TestToolsCallFreshFlag(t *testing.T) {
	f := &fakeSearcher{out: search.Outcome{}}
	h := Handler(f, []string{"bing"})
	rpc(t, h, `{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"search_all","arguments":{"query":"go","fresh":true}}}`)
	if !f.fresh {
		t.Error("fresh flag should pass through")
	}
}

func TestToolsCallUnknownTool(t *testing.T) {
	f := &fakeSearcher{}
	h := Handler(f, []string{"bing"})
	res := rpc(t, h, `{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"nope","arguments":{}}}`)
	errObj, ok := res["error"].(map[string]any)
	if !ok {
		t.Fatalf("unknown tool should error: %v", res)
	}
	if errObj["code"].(float64) != -32602 {
		t.Errorf("error code = %v, want -32602", errObj["code"])
	}
}

func TestUnknownMethod(t *testing.T) {
	f := &fakeSearcher{}
	h := Handler(f, []string{"bing"})
	res := rpc(t, h, `{"jsonrpc":"2.0","id":7,"method":"no/such/method"}`)
	errObj, ok := res["error"].(map[string]any)
	if !ok {
		t.Fatalf("unknown method should error: %v", res)
	}
	if errObj["code"].(float64) != -32601 {
		t.Errorf("error code = %v, want -32601", errObj["code"])
	}
}

func TestParseError(t *testing.T) {
	f := &fakeSearcher{}
	h := Handler(f, []string{"bing"})
	res := rpc(t, h, `{not json`)
	errObj, ok := res["error"].(map[string]any)
	if !ok {
		t.Fatalf("bad json should error: %v", res)
	}
	if errObj["code"].(float64) != -32700 {
		t.Errorf("error code = %v, want -32700", errObj["code"])
	}
}

func TestSearchErrorPropagates(t *testing.T) {
	f := &fakeSearcher{err: errSearch("boom")}
	h := Handler(f, []string{"bing"})
	res := rpc(t, h, `{"jsonrpc":"2.0","id":8,"method":"tools/call","params":{"name":"search_all","arguments":{"query":"go"}}}`)
	errObj, ok := res["error"].(map[string]any)
	if !ok {
		t.Fatalf("search error should surface: %v", res)
	}
	if !strings.Contains(errObj["message"].(string), "boom") {
		t.Errorf("error message should carry cause: %v", errObj["message"])
	}
}

func TestKnowledgeSearchTool(t *testing.T) {
	f := &fakeSearcher{knowledge: map[string]any{"hits": []any{"x"}}}
	h := Handler(f, []string{"bing"})
	res := rpc(t, h, `{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"knowledge_search","arguments":{"query":"旧搜索"}}}`)
	if res["error"] != nil {
		t.Fatalf("knowledge_search failed: %v", res["error"])
	}
	if f.lastQuery != "旧搜索" {
		t.Errorf("query should pass through, got %q", f.lastQuery)
	}
}

type errSearch string

func (e errSearch) Error() string { return string(e) }
