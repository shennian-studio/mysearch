package provider

// parallel Search 分支补测（structuredContent/isError/extractText）。

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func parallelServer(t *testing.T, toolsCallJSON string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var rpc map[string]any
		_ = json.NewDecoder(r.Body).Decode(&rpc)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Mcp-Session-Id", "sess-1")
		switch rpc["method"] {
		case "initialize":
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-06-18"}}`))
		case "tools/call":
			_, _ = w.Write([]byte(toolsCallJSON))
		default:
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{}}`))
		}
	}))
}

func TestParallelStructuredContent(t *testing.T) {
	srv := parallelServer(t, `{"jsonrpc":"2.0","id":1,"result":{
		"structuredContent":{"results":[{"title":"P1","url":"https://p.com","excerpts":["e1","e2"],"publish_date":"2025-01-01"}],
		"search_id":"sid-1","session_id":"sess-1"},
		"content":[{"type":"text","text":"ignored"}]}}`)
	defer srv.Close()
	p := &parallelProvider{}
	out, err := p.Search("q", 5, testCtx(srv.URL))
	if err != nil || len(out.Results) == 0 {
		t.Fatalf("structuredContent 搜索失败: %v", err)
	}
	if out.Results[0].Title != "P1" {
		t.Errorf("Title = %q", out.Results[0].Title)
	}
	if out.Raw["search_id"] != "sid-1" {
		t.Errorf("search_id = %v", out.Raw["search_id"])
	}
}

func TestParallelIsError(t *testing.T) {
	srv := parallelServer(t, `{"jsonrpc":"2.0","id":1,"result":{"isError":true,"content":[{"type":"text","text":"boom"}]}}`)
	defer srv.Close()
	p := &parallelProvider{}
	if _, err := p.Search("q", 5, testCtx(srv.URL)); err == nil {
		t.Error("isError 应报错")
	} else if !strings.Contains(err.Error(), "boom") {
		t.Errorf("err = %v", err)
	}
}

func TestParallelSearchQueries(t *testing.T) {
	// search_queries extra → 多查询
	srv := parallelServer(t, `{"jsonrpc":"2.0","id":1,"result":{
		"structuredContent":{"results":[{"title":"P1","url":"https://p.com"}]}}}`)
	defer srv.Close()
	p := &parallelProvider{}
	ctx := testCtx(srv.URL)
	ctx.Extra["objective"] = "目标"
	ctx.Extra["search_queries"] = "a,b,c"
	out, err := p.Search("q", 5, ctx)
	if err != nil || len(out.Results) == 0 {
		t.Fatalf("search_queries 搜索失败: %v", err)
	}
}
