// Package duckduckgo 实现 DuckDuckGo 匿名 HTML 搜索 provider。
//
// 通道：html.duckduckgo.com/html/?q=（无 JS 的 HTML 端点）。
// 旧版 links.duckduckgo.com/d.js（JSON 接口）已被 DDG 反爬（202+JS challenge，
// 或节点对该子域名不通），实测 html 端点在低频下可稳定拿到结果块（result__a/snippet）。
//
// 202/Anomaly 是 DDG 的限流响应：短睡后重试（次数有限），仍失败则返回可读错误，
// 由调用方（网关）决定是否换实例/重试。cookie 池按"域名+出口模式"区分，避免直连/代理共享。
package duckduckgo

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"mysearch/internal/moli"
	"mysearch/internal/search"
)

// vqdRe 已废弃（d.js 通道不再使用），保留注释说明。
// resultAResultRe 匹配一条完整结果：<a class="result__a" href="URL">标题</a> 后续 snippet。
var (
	// resultARe 匹配结果标题+链接块
	resultARe = regexp.MustCompile(`(?s)<a[^>]+class="[^"]*\bresult__a\b[^"]*"[^>]*href="([^"]+)"[^>]*>(.*?)</a>`)
	// snippetRe 匹配摘要块（result__snippet）
	snippetRe = regexp.MustCompile(`(?s)<a[^>]+class="[^"]*\bresult__snippet\b[^"]*"[^>]*>(.*?)</a>`)
	// uddgRe 匹配 DDG 跳转链接的 uddg 参数（真实 URL 的 base64/URL 编码）
	uddgRe = regexp.MustCompile(`[?&]uddg=([^&]+)`)
)

// Provider DuckDuckGo HTML 搜索 provider
type Provider struct {
	pool *moli.CookiePool // 按 host:mode 缓存 duckduckgo.com 的 cookie
}

func New() *Provider {
	return &Provider{pool: moli.DefaultCookiePool}
}

func (p *Provider) ID() string    { return "duckduckgo" }
func (p *Provider) Label() string { return "DuckDuckGo" }
func (p *Provider) NoAuth() bool  { return true }

// Search 通过 html 端点抓取 DuckDuckGo 结果页并解析。
// 出口走 ctx.Egress.Proxy（实例 proxyPool）；202（限流）短睡重试。
func (p *Provider) Search(query string, max int, ctx search.Ctx) (search.Outcome, error) {
	hc, err := search.NewHTTPClient(ctx)
	if err != nil {
		return search.Outcome{}, err
	}

	// cookie 池 key：按出口模式区分（直连/代理 cookie 不共享）
	mode := "direct"
	if ctx.Egress.Proxy != "" {
		mode = "proxy"
	}
	key := "duckduckgo.com:https:" + mode

	base := search.SearchBase(ctx, "https://duckduckgo.com")
	params := url.Values{"q": {query}}
	rawURL := strings.TrimRight(base, "/") + "/html/?" + params.Encode()

	// 202 是 DDG 的限流/Anomaly 响应：短睡后重试，最多 2 次。
	var lastStatus int
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(attempt) * 1500 * time.Millisecond)
		}
		body, status, ferr := p.fetchHTML(hc, ctx, rawURL, key)
		if ferr != nil {
			return search.Outcome{}, ferr
		}
		lastStatus = status
		if status == 202 {
			continue // 限流：重试
		}
		if status >= 300 {
			return search.Outcome{}, fmt.Errorf("duckduckgo: HTTP %d", status)
		}
		out := parseHTMLResults(body, max)
		if len(out.Results) > 0 {
			return out, nil
		}
		// 拿到 200 但无结果：可能是空结果页或解析规则失效，不再重试
		return search.Outcome{}, fmt.Errorf("duckduckgo: 页面无解析结果 (HTTP %d)", status)
	}
	if lastStatus == 202 {
		return search.Outcome{}, fmt.Errorf("duckduckgo: 被限流 (HTTP 202) after retries")
	}
	return search.Outcome{}, fmt.Errorf("duckduckgo: 无结果 (HTTP %d)", lastStatus)
}

// fetchHTML 取 html 端点正文（带 cookie 池注入；返回 body 与 status）
func (p *Provider) fetchHTML(hc *http.Client, ctx search.Ctx, rawURL, key string) (string, int, error) {
	req, err := http.NewRequestWithContext(ctx.Ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", 0, err
	}
	req.Header.Set("User-Agent", search.DefaultUA)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")
	req.Header.Set("Referer", "https://duckduckgo.com/")
	if cookie, _ := p.pool.Get(key); cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	resp, err := hc.Do(req)
	if err != nil {
		return "", 0, err
	}
	defer resp.Body.Close()
	body, err := readLimited(resp, 8<<20)
	if err != nil {
		return "", 0, err
	}
	// Set-Cookie 写回池
	if cs := resp.Cookies(); len(cs) > 0 {
		p.pool.Set(key, joinCookies(cs), 0)
	}
	return string(body), resp.StatusCode, nil
}

// parseHTMLResults 解析 DuckDuckGo html 端点结果页（result__a + result__snippet）。
// 返回的 URL 会解出 DDG 跳转（uddg）后的真实地址；跳过空标题/空 URL/锚点。
func parseHTMLResults(html string, max int) search.Outcome {
	out := []search.Result{}
	// 按 result__a 位置切块，再在每块内找 snippet。
	for _, m := range resultARe.FindAllStringSubmatch(html, -1) {
		href := strings.TrimSpace(m[1])
		title := strings.TrimSpace(search.StripTags(m[2]))
		if href == "" || title == "" {
			continue
		}
		u := decodeRedirect(href)
		if u == "" || strings.HasPrefix(u, "#") {
			continue
		}
		// 摘要：在标题块之后、下一个 result__a 之前的 snippet（简化：全局找最近的一个）
		snippet := ""
		if idx := strings.Index(html, m[0]); idx >= 0 {
			// 取当前块到下一个 result__a 之间的文本，匹配 snippet
			next := len(html)
			if nm := resultARe.FindStringIndex(html[idx+len(m[0]):]); nm != nil {
				next = idx + len(m[0]) + nm[0]
			}
			block := html[idx : next]
			if sm := snippetRe.FindStringSubmatch(block); len(sm) >= 2 {
				snippet = strings.TrimSpace(search.StripTags(sm[1]))
			}
		}
		res := search.MakeResult(title, u, snippet, "duckduckgo", len(out))
		out = append(out, res)
		if len(out) >= max {
			break
		}
	}
	return search.Outcome{Results: out, Provider: "duckduckgo"}
}

// decodeRedirect 解 DuckDuckGo 跳转链接：
//
//	//duckduckgo.com/l/?uddg=<urlencoded>&rut=...  → 解出 uddg 真实 URL
//	https://duckduckgo.com/l/?uddg=...             → 同上
//	其他                                 → 原样返回（&amp; 还原为 &）
func decodeRedirect(href string) string {
	href = strings.ReplaceAll(href, "&amp;", "&")
	if m := uddgRe.FindStringSubmatch(href); len(m) >= 2 {
		if u, err := url.QueryUnescape(m[1]); err == nil && u != "" {
			return u
		}
	}
	// 协议相对链接补 https:
	if strings.HasPrefix(href, "//") {
		return "https:" + href
	}
	return href
}

// readLimited 读取响应体（限长）。
func readLimited(resp *http.Response, limit int64) ([]byte, error) {
	defer resp.Body.Close()
	return io.ReadAll(io.LimitReader(resp.Body, limit))
}

// joinCookies 把 http.Cookie 切片拼成 Cookie 头值。
func joinCookies(cs []*http.Cookie) string {
	if len(cs) == 0 {
		return ""
	}
	var b strings.Builder
	for i, c := range cs {
		if i > 0 {
			b.WriteString("; ")
		}
		b.WriteString(c.Name)
		b.WriteString("=")
		b.WriteString(c.Value)
	}
	return b.String()
}
