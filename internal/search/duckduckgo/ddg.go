// Package duckduckgo 实现 DuckDuckGo 匿名 HTML 搜索（免 key，照搬 myrelay 两步 cookie 流程）。
//
// Cookie 池化（参考 searxng tiger.py CACHE.get/set("session")）：
//   - step1 取 vqd 前从 CookiePool 取 duckduckgo.com 的 cookie 注入请求头
//   - step2 拉结果时带同一份 cookie
//   - 响应的 Set-Cookie 写回池，避免每次搜索都重新两步获取 vqd
package duckduckgo

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"mysearch/internal/moli"
	"mysearch/internal/search"
)

type Provider struct {
	pool *moli.CookiePool // 按 host:mode 缓存 duckduckgo.com 的 cookie
}

func New() *Provider              { return &Provider{pool: moli.DefaultCookiePool} }
func (p *Provider) ID() string    { return "duckduckgo" }
func (p *Provider) Label() string { return "DuckDuckGo" }
func (p *Provider) NoAuth() bool  { return true }

var vqdRe = regexp.MustCompile(`vqd=["']?([\d-]+)`)
var resultRe = regexp.MustCompile(`(?s)<a[^>]+class="[^"]*result__a[^"]*"[^>]*href="([^"]+)"[^>]*>(.*?)</a>(.*?)(?:<a[^>]+class="[^"]*result__snippet[^"]*"[^>]*>(.*?)</a>|<a[^>]+class="[^"]*result__snippet[^"]*">(?s:.*?)</a>)?`)

func (p *Provider) Search(query string, max int, ctx search.Ctx) (search.Outcome, error) {
	hc, err := search.NewHTTPClient(ctx)
	if err != nil {
		return search.Outcome{}, err
	}

	// cookie pool key：按出口模式区分，避免直连/代理共享
	mode := "direct"
	if ctx.Egress.Proxy != "" {
		mode = "proxy"
	}
	key := "duckduckgo.com:https:" + mode

	cookie, _ := p.pool.Get(key)

	// step1: 取 vqd（POST 表单）
	form := url.Values{"q": {query}}
	req1, err := http.NewRequestWithContext(ctx.Ctx, http.MethodPost, search.SearchBase(ctx, "https://duckduckgo.com")+"/", strings.NewReader(form.Encode()))
	if err != nil {
		return search.Outcome{}, err
	}
	req1.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req1.Header.Set("User-Agent", search.DefaultUA)
	req1.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")
	if cookie != "" {
		req1.Header.Set("Cookie", cookie)
	}
	resp1, err := hc.Do(req1)
	if err != nil {
		return search.Outcome{}, err
	}
	body1, err := readLimited(resp1, 8<<20)
	if err != nil {
		resp1.Body.Close()
		return search.Outcome{}, err
	}
	resp1.Body.Close()
	if resp1.StatusCode >= 300 {
		return search.Outcome{}, fmt.Errorf("HTTP %d", resp1.StatusCode)
	}

	// step1 响应的 Set-Cookie 写回池
	if cs := resp1.Cookies(); len(cs) > 0 {
		cookie = joinCookies(cs)
		p.pool.Set(key, cookie, 0)
	}

	m := vqdRe.FindStringSubmatch(string(body1))
	if len(m) < 2 {
		return search.Outcome{}, nil
	}
	vqd := m[1]

	// step2: 拉结果（GET JSON）
	params := url.Values{"q": {query}, "o": {"json"}, "vqd": {vqd}, "kl": {"us-en"}}
	req2, err := http.NewRequestWithContext(ctx.Ctx, http.MethodGet, "https://links.duckduckgo.com/d.js?"+params.Encode(), nil)
	if err != nil {
		return search.Outcome{}, err
	}
	req2.Header.Set("User-Agent", search.DefaultUA)
	req2.Header.Set("Accept", "application/json")
	req2.Header.Set("Referer", "https://duckduckgo.com/")
	if cookie != "" {
		req2.Header.Set("Cookie", cookie)
	}
	resp2, err := hc.Do(req2)
	if err != nil {
		return search.Outcome{}, err
	}
	body2, err := readLimited(resp2, 8<<20)
	if err != nil {
		resp2.Body.Close()
		return search.Outcome{}, err
	}
	resp2.Body.Close()
	if resp2.StatusCode >= 300 {
		return search.Outcome{}, fmt.Errorf("HTTP %d", resp2.StatusCode)
	}

	// step2 响应的 Set-Cookie 也写回池
	if cs := resp2.Cookies(); len(cs) > 0 {
		p.pool.Set(key, joinCookies(cs), 0)
	}

	return parseJSONResults(string(body2), max), nil
}

// readLimited 读取响应体并限制大小（与 search.FetchText 保持一致）。
func readLimited(resp *http.Response, limit int64) ([]byte, error) {
	defer resp.Body.Close()
	return io.ReadAll(io.LimitReader(resp.Body, limit))
}

// joinCookies 把 http.Cookie 切片拼成 Cookie 头值。
func joinCookies(cs []*http.Cookie) string {
	parts := make([]string, 0, len(cs))
	for _, c := range cs {
		parts = append(parts, c.Name+"="+c.Value)
	}
	return strings.Join(parts, "; ")
}

func parseJSONResults(body string, max int) search.Outcome {
	var rows []map[string]any
	if err := json.Unmarshal([]byte(body), &rows); err != nil {
		// 退回 HTML 解析
		return parseHTMLResults(body, max)
	}
	out := []search.Result{}
	for _, r := range rows {
		u, _ := r["u"].(string)
		t, _ := r["title"].(string)
		s, _ := r["s"].(string)
		if u == "" || t == "" {
			continue
		}
		if strings.HasPrefix(u, "//duckduckgo.com/l/") || strings.Contains(u, "uddg=") {
			if parsed, err := url.Parse(u); err == nil {
				if uddg := parsed.Query().Get("uddg"); uddg != "" {
					u = uddg
				}
			}
		}
		out = append(out, search.MakeResult(search.StripTags(t), u, search.StripTags(s), "duckduckgo", len(out)))
		if len(out) >= max {
			break
		}
	}
	return search.Outcome{Results: out, Provider: "duckduckgo"}
}

func parseHTMLResults(html string, max int) search.Outcome {
	out := []search.Result{}
	for _, m := range resultRe.FindAllStringSubmatch(html, -1) {
		if len(m) < 3 {
			continue
		}
		u, _ := url.QueryUnescape(m[1])
		t := search.StripTags(m[2])
		var s string
		if len(m) >= 5 {
			s = search.StripTags(m[4])
		}
		if u == "" || t == "" {
			continue
		}
		out = append(out, search.MakeResult(t, u, s, "duckduckgo", len(out)))
		if len(out) >= max {
			break
		}
	}
	return search.Outcome{Results: out, Provider: "duckduckgo"}
}

var _ = http.MethodGet
