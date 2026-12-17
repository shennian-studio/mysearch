// Package provider 的 API 型搜索供应商：Brave/Serper/Firecrawl/Diffbot/GooglePSE/Tavily/Exa/Parallel。
// 照搬 myrelay 对应 provider 的逻辑（keyless 头、字段映射、MCP 解析）。
package provider

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"mysearch/internal/search"
)

// ---- 通用辅助 ----

func apiClient(ctx search.Ctx) (*http.Client, error) { return search.NewHTTPClient(ctx) }

func doJSON(ctx search.Ctx, method, rawURL, authHeader, authValue string, headers map[string]string, payload any) (map[string]any, int, error) {
	hc, err := apiClient(ctx)
	if err != nil {
		return nil, 0, err
	}
	var body *bytes.Reader
	if payload != nil {
		b, _ := json.Marshal(payload)
		body = bytes.NewReader(b)
	} else {
		body = bytes.NewReader(nil)
	}
	req, err := http.NewRequestWithContext(ctx.Ctx, method, rawURL, body)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	if authHeader != "" && authValue != "" {
		req.Header.Set(authHeader, authValue)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	var data map[string]any
	dec := json.NewDecoder(resp.Body)
	_ = dec.Decode(&data)
	return data, resp.StatusCode, nil
}

// apiBase 返回 API 源的 base URL。
// 默认走官方端点；ctx.Extra["api_base"] 可覆盖（指向自建代理/兼容网关/测试服务器）。
// 例：{"api_base": "https://my-proxy.example.com"} → brave 请求打到
// https://my-proxy.example.com/res/v1/web/search?q=...
func apiBase(ctx search.Ctx, def string) string {
	if v := strings.TrimSpace(ctx.Extra["api_base"]); v != "" {
		return strings.TrimRight(v, "/")
	}
	return def
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

func num(v any) float64 {
	f, _ := v.(float64)
	return f
}

func arr(v any) []any {
	a, _ := v.([]any)
	return a
}

// makeOut 统一把映射后的条目转成 Outcome
func makeOut(items []any, max int, engine string, mapper func(map[string]any, int) search.Result) search.Outcome {
	out := []search.Result{}
	for i, it := range items {
		m, ok := it.(map[string]any)
		if !ok {
			continue
		}
		r := mapper(m, i)
		if r.URL == "" || r.Title == "" {
			continue
		}
		r.Engine = engine
		out = append(out, r)
		if len(out) >= max {
			break
		}
	}
	return search.Outcome{Results: out, Provider: engine}
}

// ---- Brave ----
type braveProvider struct{}

func (p *braveProvider) ID() string    { return "brave" }
func (p *braveProvider) Label() string { return "Brave Search" }
func (p *braveProvider) NoAuth() bool  { return false }
func (p *braveProvider) Search(q string, max int, ctx search.Ctx) (search.Outcome, error) {
	if ctx.APIKey == "" {
		return search.Outcome{}, fmt.Errorf("brave: missing apiKey")
	}
	u := fmt.Sprintf("%s/res/v1/web/search?q=%s&count=%d", apiBase(ctx, "https://api.search.brave.com"), url.QueryEscape(q), min(max, 20))
	data, status, err := doJSON(ctx, "GET", u, "X-Subscription-Token", ctx.APIKey, nil, nil)
	if err != nil {
		return search.Outcome{}, err
	}
	if status >= 300 {
		return search.Outcome{}, fmt.Errorf("brave: HTTP %d", status)
	}
	web, _ := data["web"].(map[string]any)
	items := arr(web["results"])
	return makeOut(items, max, "brave", func(m map[string]any, i int) search.Result {
		pub := str(m["page_age"])
		if pub == "" {
			pub = str(m["age"])
		}
		var pubp *string
		if pub != "" {
			pubp = &pub
		}
		r := search.MakeResult(str(m["title"]), str(m["url"]), str(m["description"]), "brave", i)
		r.PublishedAt = pubp
		return r
	}), nil
}

// ---- Serper ----
type serperProvider struct{}

func (p *serperProvider) ID() string    { return "serper" }
func (p *serperProvider) Label() string { return "Serper" }
func (p *serperProvider) NoAuth() bool  { return false }
func (p *serperProvider) Search(q string, max int, ctx search.Ctx) (search.Outcome, error) {
	if ctx.APIKey == "" {
		return search.Outcome{}, fmt.Errorf("serper: missing apiKey")
	}
	isNews := strings.EqualFold(ctx.Extra["search_type"], "news")
	u := apiBase(ctx, "https://google.serper.dev") + "/search"
	if isNews {
		u = apiBase(ctx, "https://google.serper.dev") + "/news"
	}
	payload := map[string]any{"q": q, "num": min(max, 10)}
	if isNews {
		payload["gl"] = "cn"
		payload["hl"] = "zh-cn"
	}
	data, status, err := doJSON(ctx, "POST", u, "X-API-KEY", ctx.APIKey, nil, payload)
	if err != nil {
		return search.Outcome{}, err
	}
	if status >= 300 {
		return search.Outcome{}, fmt.Errorf("serper: HTTP %d", status)
	}
	items := arr(data["organic"])
	if isNews {
		items = arr(data["news"])
	}
	return makeOut(items, max, "serper", func(m map[string]any, i int) search.Result {
		snip := str(m["snippet"])
		if snip == "" {
			snip = str(m["description"])
		}
		pub := str(m["date"])
		r := search.MakeResult(str(m["title"]), str(m["link"]), snip, "serper", i)
		if pub != "" {
			r.PublishedAt = &pub
		}
		return r
	}), nil
}

// ---- Firecrawl (keyless) ----
type firecrawlProvider struct{}

func (p *firecrawlProvider) ID() string    { return "firecrawl" }
func (p *firecrawlProvider) Label() string { return "Firecrawl" }
func (p *firecrawlProvider) NoAuth() bool  { return true }
func (p *firecrawlProvider) Search(q string, max int, ctx search.Ctx) (search.Outcome, error) {
	// keyless：绝不带 Authorization 头（空 Bearer 会 401）
	authKey, authVal := "", ""
	if ctx.APIKey != "" {
		authKey, authVal = "Authorization", "Bearer "+ctx.APIKey
	}
	data, status, err := doJSON(ctx, "POST", apiBase(ctx, "https://api.firecrawl.dev")+"/v2/search", authKey, authVal, nil,
		map[string]any{"query": q, "limit": min(max, 20)})
	if err != nil {
		return search.Outcome{}, err
	}
	if status >= 300 {
		return search.Outcome{}, fmt.Errorf("firecrawl: HTTP %d", status)
	}
	d, _ := data["data"].(map[string]any)
	items := arr(d["web"])
	return makeOut(items, max, "firecrawl", func(m map[string]any, i int) search.Result {
		snip := str(m["description"])
		if snip == "" {
			snip = strings.Join(strs(arr(m["highlights"])), " … ")
		}
		return search.MakeResult(str(m["title"]), str(m["url"]), snip, "firecrawl", i)
	}), nil
}

// ---- Diffbot ----
type diffbotProvider struct{}

func (p *diffbotProvider) ID() string    { return "diffbot" }
func (p *diffbotProvider) Label() string { return "Diffbot" }
func (p *diffbotProvider) NoAuth() bool  { return false }
func (p *diffbotProvider) Search(q string, max int, ctx search.Ctx) (search.Outcome, error) {
	if ctx.APIKey == "" {
		return search.Outcome{}, fmt.Errorf("diffbot: missing apiKey")
	}
	data, status, err := doJSON(ctx, "POST", apiBase(ctx, "https://llm.diffbot.com")+"/api/v1/web_search", "Authorization", "Bearer "+ctx.APIKey, nil,
		map[string]any{"text": []string{q}, "size": min(max, 10)})
	if err != nil {
		return search.Outcome{}, err
	}
	if status >= 300 {
		return search.Outcome{}, fmt.Errorf("diffbot: HTTP %d", status)
	}
	items := arr(data["search_results"])
	return makeOut(items, max, "diffbot", func(m map[string]any, i int) search.Result {
		pub := str(m["date"])
		r := search.MakeResult(str(m["title"]), str(m["pageUrl"]), str(m["content"]), "diffbot", i)
		r.Score = num(m["score"])
		if pub != "" {
			r.PublishedAt = &pub
		}
		return r
	}), nil
}

// ---- Google PSE ----
type pseProvider struct{}

func (p *pseProvider) ID() string    { return "google-pse" }
func (p *pseProvider) Label() string { return "Google PSE" }
func (p *pseProvider) NoAuth() bool  { return false }
func (p *pseProvider) Search(q string, max int, ctx search.Ctx) (search.Outcome, error) {
	if ctx.APIKey == "" || ctx.Extra["cx"] == "" {
		return search.Outcome{}, fmt.Errorf("google-pse: missing apiKey or cx")
	}
	u := fmt.Sprintf("%s/customsearch/v1?key=%s&cx=%s&q=%s&num=%d", apiBase(ctx, "https://www.googleapis.com"),
		url.QueryEscape(ctx.APIKey), url.QueryEscape(ctx.Extra["cx"]), url.QueryEscape(q), min(max, 10))
	data, status, err := doJSON(ctx, "GET", u, "", "", nil, nil)
	if err != nil {
		return search.Outcome{}, err
	}
	if status >= 300 {
		return search.Outcome{}, fmt.Errorf("google-pse: HTTP %d", status)
	}
	items := arr(data["items"])
	return makeOut(items, max, "google-pse", func(m map[string]any, i int) search.Result {
		r := search.MakeResult(str(m["title"]), str(m["link"]), str(m["snippet"]), "google-pse", i)
		if pm, ok := m["pagemap"].(map[string]any); ok {
			if imgs := arr(pm["cse_image"]); len(imgs) > 0 {
				if im := imgs[0].(map[string]any); im != nil {
					s := str(im["src"])
					r.ImageURL = &s
				}
			}
		}
		return r
	}), nil
}

// ---- Tavily (keyless + key) ----
type tavilyProvider struct{}

func (p *tavilyProvider) ID() string    { return "tavily" }
func (p *tavilyProvider) Label() string { return "Tavily" }
func (p *tavilyProvider) NoAuth() bool  { return true }
func (p *tavilyProvider) Search(q string, max int, ctx search.Ctx) (search.Outcome, error) {
	headers := map[string]string{}
	authHeader, authValue := "", ""
	if ctx.APIKey != "" {
		authHeader, authValue = "Authorization", "Bearer "+ctx.APIKey
	} else {
		headers["X-Tavily-Access-Mode"] = "keyless"
	}
	payload := map[string]any{
		"query": q, "max_results": min(max, 10),
		"include_answer": ctx.Extra["include_answer"] == "true" || ctx.Extra["include_answer"] == "1",
		"search_depth":   "basic", "topic": "general",
	}
	if ctx.Extra["search_depth"] == "advanced" {
		payload["search_depth"] = "advanced"
	}
	if ctx.Extra["topic"] == "news" {
		payload["topic"] = "news"
	}
	if ctx.Extra["include_domains"] != "" {
		payload["include_domains"] = strings.FieldsFunc(ctx.Extra["include_domains"], func(r rune) bool { return r == ',' || r == ' ' })
	}
	if ctx.Extra["exclude_domains"] != "" {
		payload["exclude_domains"] = strings.FieldsFunc(ctx.Extra["exclude_domains"], func(r rune) bool { return r == ',' || r == ' ' })
	}
	data, status, err := doJSON(ctx, "POST", apiBase(ctx, "https://api.tavily.com")+"/search", authHeader, authValue, headers, payload)
	if err != nil {
		return search.Outcome{}, err
	}
	if status >= 300 {
		return search.Outcome{}, fmt.Errorf("tavily: HTTP %d", status)
	}
	out := makeOut(arr(data["results"]), max, "tavily", func(m map[string]any, i int) search.Result {
		pub := str(m["published_date"])
		r := search.MakeResult(str(m["title"]), str(m["url"]), str(m["content"]), "tavily", i)
		r.Score = num(m["score"])
		if pub != "" {
			r.PublishedAt = &pub
		}
		return r
	})
	if a := str(data["answer"]); a != "" {
		out.Answer = a
	}
	return out, nil
}

// ---- MCP 型 provider（Exa / Parallel）----

func rpcMCP(ctx search.Ctx, mcpURL, method string, params map[string]any, session string, extraHeaders map[string]string) (map[string]any, string, error) {
	hc, err := apiClient(ctx)
	if err != nil {
		return nil, "", err
	}
	payload, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	req, err := http.NewRequestWithContext(ctx.Ctx, "POST", mcpURL, bytes.NewReader(payload))
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if session != "" {
		req.Header.Set("Mcp-Session-Id", session)
	}
	for k, v := range extraHeaders {
		req.Header.Set(k, v)
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	buf := new(bytes.Buffer)
	_, _ = buf.ReadFrom(resp.Body)
	text := buf.String()
	trimmed := strings.TrimSpace(text)
	var rpc map[string]any
	if strings.HasPrefix(trimmed, "{") {
		_ = json.Unmarshal([]byte(trimmed), &rpc)
	} else {
		// SSE: 取 data: 行拼接
		lines := []string{}
		for _, l := range strings.Split(text, "\n") {
			if strings.HasPrefix(l, "data:") {
				lines = append(lines, strings.TrimSpace(strings.TrimPrefix(l, "data:")))
			}
		}
		_ = json.Unmarshal([]byte(strings.Join(lines, "\n")), &rpc)
	}
	if e, ok := rpc["error"].(map[string]any); ok {
		return nil, "", fmt.Errorf("mcp rpc: %v", e["message"])
	}
	result, _ := rpc["result"].(map[string]any)
	return result, resp.Header.Get("Mcp-Session-Id"), nil
}

func newHexID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

var titleLine = regexp.MustCompile(`(?m)^Title: (.+)$`)
var urlLine = regexp.MustCompile(`(?m)^URL: (.+)$`)
var pubLine = regexp.MustCompile(`(?m)^Published: (.+)$`)

// Exa: 有 key REST，无 key 匿名 MCP
type exaProvider struct{}

func (p *exaProvider) ID() string    { return "exa" }
func (p *exaProvider) Label() string { return "Exa" }
func (p *exaProvider) NoAuth() bool  { return true }
func (p *exaProvider) Search(q string, max int, ctx search.Ctx) (search.Outcome, error) {
	if ctx.APIKey == "" {
		init, session, err := rpcMCP(ctx, apiBase(ctx, "https://mcp.exa.ai")+"/mcp", "initialize", map[string]any{
			"protocolVersion": "2025-06-18", "capabilities": map[string]any{},
			"clientInfo": map[string]any{"name": "mysearch", "version": "1.0"},
		}, "", nil)
		if err != nil {
			return search.Outcome{}, err
		}
		_ = init
		objective := ctx.Extra["objective"]
		if objective == "" {
			objective = "Find web pages that answer: " + q
		}
		res, _, err := rpcMCP(ctx, apiBase(ctx, "https://mcp.exa.ai")+"/mcp", "tools/call", map[string]any{
			"name": "web_search_exa", "arguments": map[string]any{"query": q, "objective": objective, "numResults": min(max, 10)},
		}, session, nil)
		if err != nil {
			return search.Outcome{}, err
		}
		text := extractText(res)
		return parseExaText(text, max), nil
	}
	data, status, err := doJSON(ctx, "POST", apiBase(ctx, "https://api.exa.ai")+"/search", "x-api-key", ctx.APIKey, nil, map[string]any{
		"query": q, "numResults": min(max, 10), "type": "auto",
		"contents": map[string]any{"text": map[string]any{"maxCharacters": 1000}},
	})
	if err != nil {
		return search.Outcome{}, err
	}
	if status >= 300 {
		return search.Outcome{}, fmt.Errorf("exa: HTTP %d", status)
	}
	return makeOut(arr(data["results"]), max, "exa", func(m map[string]any, i int) search.Result {
		snip := strings.Join(strs(arr(m["highlights"])), " … ")
		if snip == "" {
			snip = str(m["text"])
			if len(snip) > 300 {
				snip = snip[:300]
			}
		}
		r := search.MakeResult(str(m["title"]), str(m["url"]), snip, "exa", i)
		r.Score = num(m["score"])
		return r
	}), nil
}

func parseExaText(text string, max int) search.Outcome {
	out := []search.Result{}
	for _, block := range strings.Split(text, "\n\n") {
		if len(out) >= max {
			break
		}
		tm := titleLine.FindStringSubmatch(block)
		um := urlLine.FindStringSubmatch(block)
		if len(um) < 2 {
			continue
		}
		title := ""
		if len(tm) >= 2 {
			title = tm[1]
		}
		snip := ""
		if i := strings.Index(block, "Highlights:"); i >= 0 {
			snip = strings.TrimSpace(block[i+len("Highlights:"):])
		}
		pub := ""
		if pm := pubLine.FindStringSubmatch(block); len(pm) >= 2 && pm[1] != "N/A" {
			pub = pm[1]
		}
		r := search.MakeResult(title, um[1], snip, "exa", len(out))
		if pub != "" {
			r.PublishedAt = &pub
		}
		out = append(out, r)
	}
	return search.Outcome{Results: out, Provider: "exa"}
}

// Parallel: 匿名 MCP
type parallelProvider struct{}

func (p *parallelProvider) ID() string    { return "parallel" }
func (p *parallelProvider) Label() string { return "Parallel" }
func (p *parallelProvider) NoAuth() bool  { return true }
func (p *parallelProvider) Search(q string, max int, ctx search.Ctx) (search.Outcome, error) {
	hdr := map[string]string{}
	if ctx.APIKey != "" {
		hdr["x-api-key"] = ctx.APIKey
	}
	init, session, err := rpcMCP(ctx, apiBase(ctx, "https://search.parallel.ai")+"/mcp", "initialize", map[string]any{
		"protocolVersion": "2025-06-18", "capabilities": map[string]any{},
		"clientInfo": map[string]any{"name": "mysearch", "version": "1.0"},
	}, "", hdr)
	if err != nil {
		return search.Outcome{}, err
	}
	_ = init
	objective := ctx.Extra["objective"]
	if objective == "" {
		objective = q
	}
	queries := []string{q}
	if raw := ctx.Extra["search_queries"]; raw != "" {
		parts := strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ' ' })
		if len(parts) > 0 {
			queries = parts
			if len(queries) > 5 {
				queries = queries[:5]
			}
		}
	}
	res, _, err := rpcMCP(ctx, apiBase(ctx, "https://search.parallel.ai")+"/mcp", "tools/call", map[string]any{
		"name": "web_search", "arguments": map[string]any{
			"objective": objective, "search_queries": queries, "session_id": newHexID(),
		},
	}, session, hdr)
	if err != nil {
		return search.Outcome{}, err
	}
	if res["isError"] == true {
		return search.Outcome{}, fmt.Errorf("parallel: %s", extractText(res))
	}
	data, _ := res["structuredContent"].(map[string]any)
	if data == nil {
		data = map[string]any{}
		if t := extractText(res); t != "" {
			_ = json.Unmarshal([]byte(t), &data)
		}
	}
	out := makeOut(arr(data["results"]), max, "parallel", func(m map[string]any, i int) search.Result {
		snip := strings.Join(strs(arr(m["excerpts"])), " … ")
		pub := str(m["publish_date"])
		r := search.MakeResult(str(m["title"]), str(m["url"]), snip, "parallel", i)
		r.SourceType = "parallel"
		if pub != "" {
			r.PublishedAt = &pub
		}
		return r
	})
	out.Raw = map[string]any{"search_id": data["search_id"], "session_id": data["session_id"]}
	return out, nil
}

func extractText(res map[string]any) string {
	content, _ := res["content"].([]any)
	for _, c := range content {
		if m, ok := c.(map[string]any); ok && m["type"] == "text" {
			return str(m["text"])
		}
	}
	return ""
}

func strs(a []any) []string {
	out := []string{}
	for _, v := range a {
		if s := str(v); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
