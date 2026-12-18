package provider

// pse/tavily Search 分支补测（apiBase 用 httptest）。

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func decodeJSONBody(t *testing.T, r *http.Request, v any) {
	t.Helper()
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		t.Fatalf("decode json: %v", err)
	}
}

func TestGooglePSERequiresAPIKey(t *testing.T) {
	p := &pseProvider{}
	ctx := testCtx("http://127.0.0.1:1")
	ctx.APIKey = ""
	ctx.Extra = map[string]string{"cx": "cx123"}
	if _, err := p.Search("q", 5, ctx); err == nil {
		t.Error("缺 apiKey 应报错")
	}
}

func TestTavilyKeylessAndExtras(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Tavily-Access-Mode") != "keyless" {
			t.Errorf("keyless 应设 X-Tavily-Access-Mode")
		}
		decodeJSONBody(t, r, &gotBody)
		_, _ = w.Write([]byte(`{"results":[{"title":"T1","url":"https://t.com","content":"c"}]}`))
	}))
	defer srv.Close()

	p := &tavilyProvider{}
	ctx := testCtx(srv.URL)
	ctx.APIKey = "" // keyless
	ctx.Extra = map[string]string{
		"api_base":        srv.URL,
		"include_answer":  "true",
		"search_depth":    "advanced",
		"topic":           "news",
		"include_domains": "a.com,b.com",
		"exclude_domains": "x.com",
	}
	out, err := p.Search("q", 5, ctx)
	if err != nil || len(out.Results) == 0 {
		t.Fatalf("keyless 搜索失败: %v", err)
	}
	if gotBody["search_depth"] != "advanced" || gotBody["topic"] != "news" {
		t.Errorf("extra 未生效: %v", gotBody)
	}
	if gotBody["include_answer"] != true {
		t.Errorf("include_answer 应为 true: %v", gotBody)
	}
}

func TestTavilyWithKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("应带 Bearer")
		}
		_, _ = w.Write([]byte(`{"results":[]}`))
	}))
	defer srv.Close()
	p := &tavilyProvider{}
	_, err := p.Search("q", 5, testCtx(srv.URL))
	if err != nil {
		t.Fatalf("带 key 搜索失败: %v", err)
	}
}

var _ = context.Background
