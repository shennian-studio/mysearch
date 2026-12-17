package provider

// API 型供应商的请求逻辑测试（用 httptest 假服务器，不打真实网络）。
// 通过 ctx.Extra["api_base"] 覆盖端点 —— 这也是自建代理/兼容网关的能力。

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"mysearch/internal/search"
)

// fakeAPI 起一个假 API 服务，返回固定 JSON
func fakeAPI(t *testing.T, body string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
}

func testCtx(base string) search.Ctx {
	return search.Ctx{
		Ctx:       context.Background(),
		APIKey:    "test-key",
		TimeoutMs: 5000,
		Extra:     map[string]string{"api_base": base, "cx": "cx123"},
	}
}

func TestBraveSearch(t *testing.T) {
	srv := fakeAPI(t, `{"web":{"results":[{"title":"T1","url":"https://a.com","description":"D1"}]}}`)
	defer srv.Close()
	p := &braveProvider{}
	out, err := p.Search("q", 5, testCtx(srv.URL))
	if err != nil {
		t.Fatalf("brave 搜索失败: %v", err)
	}
	if len(out.Results) == 0 {
		t.Fatal("应解析出结果")
	}
	if out.Results[0].Title != "T1" || out.Results[0].URL != "https://a.com" {
		t.Errorf("结果解析异常: %+v", out.Results[0])
	}
	if out.Results[0].Engine != "brave" {
		t.Errorf("engine = %q, want brave", out.Results[0].Engine)
	}
}

func TestSerperSearch(t *testing.T) {
	srv := fakeAPI(t, `{"organic":[{"title":"S1","link":"https://s.com","snippet":"SN"}]}`)
	defer srv.Close()
	p := &serperProvider{}
	out, err := p.Search("q", 5, testCtx(srv.URL))
	if err != nil {
		t.Fatalf("serper 搜索失败: %v", err)
	}
	if len(out.Results) == 0 || out.Results[0].Title != "S1" {
		t.Errorf("结果解析异常: %+v", out.Results)
	}
}

func TestSerperNewsMode(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"news":[{"title":"N1","link":"https://n.com","snippet":"NN"}]}`))
	}))
	defer srv.Close()
	ctx := testCtx(srv.URL)
	ctx.Extra["search_type"] = "news"
	p := &serperProvider{}
	out, err := p.Search("q", 5, ctx)
	if err != nil {
		t.Fatalf("serper news 失败: %v", err)
	}
	if gotPath != "/news" {
		t.Errorf("news 模式路径 = %q, want /news", gotPath)
	}
	if len(out.Results) == 0 {
		t.Error("应解析出新闻结果")
	}
}

func TestFirecrawlSearch(t *testing.T) {
	srv := fakeAPI(t, `{"data":{"web":[{"title":"F1","url":"https://f.com","description":"FD"}]}}`)
	defer srv.Close()
	p := &firecrawlProvider{}
	out, err := p.Search("q", 5, testCtx(srv.URL))
	if err != nil {
		t.Fatalf("firecrawl 搜索失败: %v", err)
	}
	if len(out.Results) == 0 || out.Results[0].Title != "F1" {
		t.Errorf("结果解析异常: %+v", out.Results)
	}
}

func TestFirecrawlNoAPIKeyStillWorks(t *testing.T) {
	// keyless：不应因缺 key 而在本地失败（也不应带 Authorization 头）
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"web":[{"title":"F1","url":"https://f.com"}]}}`))
	}))
	defer srv.Close()
	ctx := testCtx(srv.URL)
	ctx.APIKey = ""
	p := &firecrawlProvider{}
	if _, err := p.Search("q", 5, ctx); err != nil {
		t.Fatalf("firecrawl keyless 失败: %v", err)
	}
	if gotAuth != "" {
		t.Errorf("keyless 不应带 Authorization 头，实际 %q", gotAuth)
	}
}

func TestDiffbotSearch(t *testing.T) {
	srv := fakeAPI(t, `{"search_results":[{"title":"D1","pageUrl":"https://d.com","content":"body","score":0.9}]}`)
	defer srv.Close()
	p := &diffbotProvider{}
	out, err := p.Search("q", 5, testCtx(srv.URL))
	if err != nil {
		t.Fatalf("diffbot 搜索失败: %v", err)
	}
	if len(out.Results) == 0 || out.Results[0].Title != "D1" {
		t.Errorf("结果解析异常: %+v", out.Results)
	}
	if out.Results[0].URL != "https://d.com" {
		t.Errorf("URL = %q", out.Results[0].URL)
	}
}

func TestTavilySearch(t *testing.T) {
	srv := fakeAPI(t, `{"results":[{"title":"T1","url":"https://t.com","content":"c"}],"answer":"A"}`)
	defer srv.Close()
	p := &tavilyProvider{}
	out, err := p.Search("q", 5, testCtx(srv.URL))
	if err != nil {
		t.Fatalf("tavily 搜索失败: %v", err)
	}
	if len(out.Results) == 0 {
		t.Error("应解析出结果")
	}
	if out.Answer != "A" {
		t.Errorf("answer = %q, want A", out.Answer)
	}
}

func TestExaSearch(t *testing.T) {
	srv := fakeAPI(t, `{"results":[{"title":"E1","url":"https://e.com","text":"et"}]}`)
	defer srv.Close()
	p := &exaProvider{}
	out, err := p.Search("q", 5, testCtx(srv.URL))
	if err != nil {
		t.Fatalf("exa 搜索失败: %v", err)
	}
	if len(out.Results) == 0 || out.Results[0].Title != "E1" {
		t.Errorf("结果解析异常: %+v", out.Results)
	}
}

func TestGooglePSESearch(t *testing.T) {
	srv := fakeAPI(t, `{"items":[{"title":"G1","link":"https://g.com","snippet":"gs"}]}`)
	defer srv.Close()
	p := &pseProvider{}
	out, err := p.Search("q", 5, testCtx(srv.URL))
	if err != nil {
		t.Fatalf("google-pse 搜索失败: %v", err)
	}
	if len(out.Results) == 0 || out.Results[0].Title != "G1" {
		t.Errorf("结果解析异常: %+v", out.Results)
	}
}

func TestGooglePSERequiresCX(t *testing.T) {
	p := &pseProvider{}
	ctx := testCtx("http://127.0.0.1:1")
	ctx.Extra = map[string]string{} // 无 cx
	if _, err := p.Search("q", 5, ctx); err == nil {
		t.Error("缺 cx 应报错")
	}
}

// mcpServer 模拟 MCP 服务：initialize 返回 session，tools/call 返回文本结果
func mcpServer(t *testing.T, resultJSON string) *httptest.Server {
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
			payload, _ := json.Marshal(map[string]any{
				"result": map[string]any{
					"content": []any{map[string]any{"type": "text", "text": resultJSON}},
				},
			})
			_, _ = w.Write(payload)
		default:
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{}}`))
		}
	}))
}

func TestParallelSearch(t *testing.T) {
	// parallel 是 MCP 风格：initialize → tools/call
	srv := mcpServer(t, `{"results":[{"title":"P1","url":"https://p.com","snippet":"ps"}]}`)
	defer srv.Close()
	p := &parallelProvider{}
	out, err := p.Search("q", 5, testCtx(srv.URL))
	if err != nil {
		t.Fatalf("parallel 搜索失败: %v", err)
	}
	if len(out.Results) == 0 || out.Results[0].Title != "P1" {
		t.Errorf("结果解析异常: %+v", out.Results)
	}
}

func TestExaMCPOverridable(t *testing.T) {
	// exa 无 key 时走 MCP；端点可被 api_base 覆盖（自建代理/兼容网关场景）
	// exa MCP 返回的是文本格式（Title:/URL:/Highlights: 分块），不是 JSON
	text := "Title: E1\nURL: https://e.com\nPublished: 2025-01-01\nHighlights: et\n\n"
	srv := mcpServer(t, text)
	defer srv.Close()
	ctx := testCtx(srv.URL)
	ctx.APIKey = "" // 无 key → 走 MCP 分支
	p := &exaProvider{}
	out, err := p.Search("q", 5, ctx)
	if err != nil {
		t.Fatalf("exa 搜索失败: %v", err)
	}
	if len(out.Results) == 0 {
		t.Fatalf("应解析出结果，实际 %+v", out.Results)
	}
	if out.Results[0].Title != "E1" || out.Results[0].URL != "https://e.com" {
		t.Errorf("结果解析异常: %+v", out.Results[0])
	}
	if out.Results[0].PublishedAt == nil {
		t.Error("应解析出发布时间")
	}
}

func TestDoJSONReturnsStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(429)
		_, _ = w.Write([]byte(`{"error":"rate limited"}`))
	}))
	defer srv.Close()
	ctx := testCtx(srv.URL)
	data, status, err := doJSON(ctx, "GET", srv.URL+"/x", "", "", nil, nil)
	if err != nil {
		t.Fatalf("doJSON 失败: %v", err)
	}
	if status != 429 {
		t.Errorf("status = %d, want 429", status)
	}
	if data["error"] != "rate limited" {
		t.Errorf("data = %v", data)
	}
}

func TestDoJSONConnectionError(t *testing.T) {
	ctx := search.Ctx{Ctx: context.Background(), TimeoutMs: 500}
	_, _, err := doJSON(ctx, "GET", "http://127.0.0.1:1/x", "", "", nil, nil)
	if err == nil {
		t.Error("连接失败应返回错误")
	}
}

func TestAPIBaseOverride(t *testing.T) {
	// 默认值（未设置 api_base）
	ctx := search.Ctx{Extra: map[string]string{}}
	if got := apiBase(ctx, "https://official"); got != "https://official" {
		t.Errorf("apiBase = %q", got)
	}
	// 覆盖值（去尾部斜杠）
	ctx.Extra["api_base"] = "https://proxy.example.com/"
	if got := apiBase(ctx, "https://official"); got != "https://proxy.example.com" {
		t.Errorf("apiBase 覆盖 = %q", got)
	}
	// 空值回退默认
	ctx.Extra["api_base"] = "   "
	if got := apiBase(ctx, "https://official"); got != "https://official" {
		t.Errorf("apiBase 空值 = %q", got)
	}
}

func TestTimeoutRespected(t *testing.T) {
	// 超时应生效（服务端 sleep 超过 timeout）
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(500 * time.Millisecond)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	ctx := testCtx(srv.URL)
	ctx.TimeoutMs = 50
	p := &braveProvider{}
	if _, err := p.Search("q", 5, ctx); err == nil {
		t.Error("超时应返回错误")
	}
}

var _ = json.Marshal
