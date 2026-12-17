package mcp

// MCP 协议边界测试：JSON-RPC 错误码、通知（无响应）、非法请求、参数边界。
// 覆盖已有测试未触及的协议分支。

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"mysearch/internal/search"
	"mysearch/internal/webfetch"
)

// mockSearcher 测试用 Searcher 实现
type mockSearcher struct {
	called bool
}

func (m *mockSearcher) Search(query, tmpl string, max int, fresh bool) (search.Outcome, error) {
	m.called = true
	return search.Outcome{Query: query, Provider: tmpl}, nil
}
func (m *mockSearcher) KnowledgeSearch(query string) (map[string]any, error) {
	return map[string]any{"query": query}, nil
}
func (m *mockSearcher) WebFetch(rawURL string, waitMs int) (webfetch.Result, error) {
	return webfetch.Result{URL: rawURL}, nil
}
func (m *mockSearcher) LibSearch(query string, max int) ([]search.Result, error) {
	return []search.Result{}, nil
}
func (m *mockSearcher) LibImport(query, provider string, results []search.Result, raw map[string]any, confidence int) (int, error) {
	return len(results), nil
}
func (m *mockSearcher) DedupLib() (int64, error) { return 0, nil }

func post(t *testing.T, h http.HandlerFunc, body string) map[string]any {
	t.Helper()
	req := httptest.NewRequest("POST", "/mcp", strings.NewReader(body))
	rec := httptest.NewRecorder()
	h(rec, req)
	var out map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
		t.Fatalf("响应不是 JSON（status=%d body=%q）: %v", rec.Code, rec.Body.String(), err)
	}
	return out
}

func TestInvalidJSONReturnsParseError(t *testing.T) {
	h := Handler(&mockSearcher{}, []string{"bing"})
	out := post(t, h, "{not json")
	if out == nil {
		t.Fatal("应返回错误响应")
	}
	if out["error"] == nil {
		t.Errorf("非法 JSON 应返回 error，实际 %v", out)
	}
}

func TestUnknownMethodReturnsMethodNotFound(t *testing.T) {
	h := Handler(&mockSearcher{}, []string{"bing"})
	out := post(t, h, `{"jsonrpc":"2.0","id":1,"method":"no/such/method"}`)
	errObj, ok := out["error"].(map[string]any)
	if !ok {
		t.Fatalf("未知方法应返回 error 对象，实际 %v", out)
	}
	if errObj["code"] != float64(-32601) {
		t.Errorf("错误码 = %v, want -32601（method not found）", errObj["code"])
	}
}

func TestNotificationReturnsAccepted(t *testing.T) {
	h := Handler(&mockSearcher{}, []string{"bing"})
	req := httptest.NewRequest("POST", "/mcp", strings.NewReader(`{"jsonrpc":"2.0","method":"notifications/initialized"}`))
	rec := httptest.NewRecorder()
	h(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Errorf("通知应返回 202，实际 %d", rec.Code)
	}
}

func TestInitializeHasProtocolVersion(t *testing.T) {
	h := Handler(&mockSearcher{}, []string{"bing"})
	out := post(t, h, `{"jsonrpc":"2.0","id":1,"method":"initialize"}`)
	res, ok := out["result"].(map[string]any)
	if !ok {
		t.Fatalf("initialize 应返回 result，实际 %v", out)
	}
	if res["protocolVersion"] == nil {
		t.Error("缺少 protocolVersion")
	}
	caps, ok := res["capabilities"].(map[string]any)
	if !ok {
		t.Fatalf("缺少 capabilities，实际 %v", res["capabilities"])
	}
	if _, ok := caps["tools"]; !ok {
		t.Error("capabilities 应声明 tools")
	}
	srv, ok := res["serverInfo"].(map[string]any)
	if !ok {
		t.Fatalf("缺少 serverInfo，实际 %v", res["serverInfo"])
	}
	if srv["name"] != "mysearch" {
		t.Errorf("serverInfo.name = %v", srv["name"])
	}
}

func TestToolsListIncludesSchemas(t *testing.T) {
	h := Handler(&mockSearcher{}, []string{"bing", "duckduckgo"})
	out := post(t, h, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	res, ok := out["result"].(map[string]any)
	if !ok {
		t.Fatal("tools/list 应返回 result")
	}
	tools, ok := res["tools"].([]any)
	if !ok {
		t.Fatalf("result.tools 应为数组，实际 %v", res["tools"])
	}
	names := map[string]bool{}
	for _, raw := range tools {
		tool := raw.(map[string]any)
		name := tool["name"].(string)
		names[name] = true
		if tool["inputSchema"] == nil {
			t.Errorf("工具 %q 缺 inputSchema", name)
		}
		if tool["description"] == nil {
			t.Errorf("工具 %q 缺 description", name)
		}
	}
	for _, want := range []string{"search_all", "search_bing", "search_duckduckgo", "knowledge_search", "webfetch"} {
		if !names[want] {
			t.Errorf("工具列表缺少 %q", want)
		}
	}
}

func TestUnknownToolReturnsInvalidParams(t *testing.T) {
	h := Handler(&mockSearcher{}, []string{"bing"})
	out := post(t, h, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"no_such_tool"}}`)
	errObj, ok := out["error"].(map[string]any)
	if !ok {
		t.Fatalf("未知工具应返回 error，实际 %v", out)
	}
	if errObj["code"] != float64(-32602) {
		t.Errorf("错误码 = %v, want -32602（invalid params）", errObj["code"])
	}
}

func TestToolCallWithoutArguments(t *testing.T) {
	// 不传 arguments 应按空参数处理（不 panic）
	h := Handler(&mockSearcher{}, []string{"bing"})
	out := post(t, h, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"search_bing"}}`)
	if out == nil {
		t.Fatal("应返回响应")
	}
	// 允许成功或参数错误，但不应无响应
	if out["result"] == nil && out["error"] == nil {
		t.Errorf("应返回 result 或 error，实际 %v", out)
	}
}

func TestJSONRPCIDEchoed(t *testing.T) {
	h := Handler(&mockSearcher{}, []string{"bing"})
	out := post(t, h, `{"jsonrpc":"2.0","id":"custom-id-123","method":"initialize"}`)
	if out["id"] != "custom-id-123" {
		t.Errorf("id 应原样回传，实际 %v", out["id"])
	}
}

func TestGetMethodNotAllowed(t *testing.T) {
	h := Handler(&mockSearcher{}, []string{"bing"})
	req := httptest.NewRequest("GET", "/mcp", nil)
	rec := httptest.NewRecorder()
	h(rec, req)
	if rec.Code == http.StatusOK {
		t.Error("GET /mcp 不应返回 200")
	}
}
