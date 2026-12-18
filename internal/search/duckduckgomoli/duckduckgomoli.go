// Package duckduckgomoli 实现通过 Moli 无头浏览器（CLI 一次性 fetch）抓取 DuckDuckGo HTML 结果页。
//
// 与 internal/search/duckduckgo 的 plain HTTP 路径并行：同一个 DDG 源，
// 走浏览器渲染而非 curl 式抓取，适合 plain HTTP 被 202/Anomaly 挑战的场景。
// DDG 的 d.js JSON 接口已被反爬，moli 渲染走 html.duckduckgo.com/html/?q=（无 JS 端点）。
//
// 出口：实例 proxyPool 经 ctx.Egress.Proxy 注入（mihomo 代理节点），
// cookie 池化（moli.DefaultCookiePool）按"域名+出口模式"缓存，避免每次重新过挑战。
// 见 internal/moli/fetcher.go 的 CookiePool 说明。
package duckduckgomoli

import (
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"mysearch/internal/moli"
	"mysearch/internal/search"
)

type Provider struct {
	bin     string
	wait    time.Duration
	timeout time.Duration
	pool    *moli.CookiePool // 按 key（域名+出口模式）缓存 cookie，避免每次重新过挑战
}

func New() *Provider {
	return &Provider{
		bin:     "moli",
		wait:    10 * time.Second,
		timeout: 30 * time.Second,
		pool:    moli.DefaultCookiePool,
	}
}

func (p *Provider) ID() string    { return "duckduckgo-moli" }
func (p *Provider) Label() string { return "DuckDuckGo (Moli)" }
func (p *Provider) NoAuth() bool  { return true }

var (
	resultARe = regexp.MustCompile(`(?s)<a[^>]+class="[^"]*\bresult__a\b[^"]*"[^>]*href="([^"]+)"[^>]*>(.*?)</a>`)
	snippetRe = regexp.MustCompile(`(?s)<a[^>]+class="[^"]*\bresult__snippet\b[^"]*"[^>]*>(.*?)</a>`)
	uddgRe    = regexp.MustCompile(`[?&]uddg=([^&]+)`)
)

func (p *Provider) Search(query string, max int, ctx search.Ctx) (search.Outcome, error) {
	bin := p.bin
	if v := ctx.Extra["moli_bin"]; v != "" {
		bin = v
	}
	wait := p.wait
	if v := ctx.Extra["moli_wait_ms"]; v != "" {
		if ms, err := strconv.Atoi(v); err == nil && ms > 0 {
			wait = time.Duration(ms) * time.Millisecond
		}
	}

	base := search.SearchBase(ctx, "https://duckduckgo.com")
	params := url.Values{"q": {query}}
	rawURL := strings.TrimRight(base, "/") + "/html/?" + params.Encode()

	mode := "direct"
	if ctx.Egress.Proxy != "" {
		mode = "proxy"
	}
	key := moli.HostOf(rawURL) + ":" + mode

	opts := moli.Opts{
		Wait:         wait,
		Timeout:      p.timeout,
		Proxy:        ctx.Egress.Proxy,
		WaitSelector: ".result__a",
		Mode:         moli.ModeFromExtra(ctx.Extra), // 实例级 moli_mode：cli/cdp 覆盖全局
	}
	html, challenge, err := moli.FetchFn(bin, rawURL, opts, p.pool, key)
	if err != nil {
		return search.Outcome{}, fmt.Errorf("duckduckgo-moli: %w", err)
	}

	// 挑战页（metarefresh / Anubis）：纯 HTTP 过挑战拿 cookie，写回池，再带 cookie 重取。
	if challenge != nil && challenge.Kind == "metarefresh" {
		cookie, cerr := moli.SolveMetaRefresh(rawURL, challenge.Refresh, opts.Proxy, opts.CACert, search.DefaultUA, p.timeout)
		if cerr != nil {
			return search.Outcome{}, fmt.Errorf("duckduckgo-moli challenge(%s): %w", rawURL, cerr)
		}
		p.pool.Set(key, cookie, 0)
		opts.Header = moli.InjectOrReplaceCookie(opts.Header, "Cookie: "+cookie)
		opts.WaitSelector = ""
		opts.WaitScript = ""
		html2, _, err2 := moli.FetchFn(bin, rawURL, opts, p.pool, key)
		if err2 == nil {
			if out := parseDDG(html2, max); len(out.Results) > 0 {
				return out, nil
			}
		}
		return search.Outcome{}, fmt.Errorf("duckduckgo-moli challenge solved but no results: %w", err2)
	}

	out := parseDDG(html, max)
	if len(out.Results) > 0 {
		return out, nil
	}
	// 结果为空：换普通等待重试一次（不依赖 .result__a 出现）
	opts2 := opts
	opts2.WaitSelector = ""
	opts2.WaitScript = ""
	html2, _, err2 := moli.FetchFn(bin, rawURL, opts2, p.pool, key)
	if err2 != nil {
		return search.Outcome{}, fmt.Errorf("duckduckgo-moli: %w", err2)
	}
	out2 := parseDDG(html2, max)
	if len(out2.Results) > 0 {
		return out2, nil
	}
	return search.Outcome{}, fmt.Errorf("duckduckgo-moli: 页面无解析结果")
}

// parseDDG 解析 DuckDuckGo html 端点结果页（result__a + result__snippet）。
func parseDDG(html string, max int) search.Outcome {
	out := []search.Result{}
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
		snippet := ""
		if idx := strings.Index(html, m[0]); idx >= 0 {
			next := len(html)
			if nm := resultARe.FindStringIndex(html[idx+len(m[0]):]); nm != nil {
				next = idx + len(m[0]) + nm[0]
			}
			block := html[idx:next]
			if sm := snippetRe.FindStringSubmatch(block); len(sm) >= 2 {
				snippet = strings.TrimSpace(search.StripTags(sm[1]))
			}
		}
		res := search.MakeResult(title, u, snippet, "duckduckgo-moli", len(out))
		out = append(out, res)
		if len(out) >= max {
			break
		}
	}
	return search.Outcome{Results: out, Provider: "duckduckgo-moli"}
}

// decodeRedirect 解 DuckDuckGo 跳转链接（uddg 参数 / 协议相对）。
func decodeRedirect(href string) string {
	href = strings.ReplaceAll(href, "&amp;", "&")
	if m := uddgRe.FindStringSubmatch(href); len(m) >= 2 {
		if u, err := url.QueryUnescape(m[1]); err == nil && u != "" {
			return u
		}
	}
	if strings.HasPrefix(href, "//") {
		return "https:" + href
	}
	return href
}
