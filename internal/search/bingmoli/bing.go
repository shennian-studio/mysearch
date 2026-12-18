// Package bingmoli 实现通过 Moli 无头浏览器（CLI 一次性 fetch）抓取 Bing 搜索。
// 与 internal/search/bing 的 plain HTTP 路径并行：同一个 Bing 源，
// 走浏览器渲染而非原始 HTML，适合 plain HTTP 被挑战的场景。
// 不依赖 CDP serve：moli fetch 进程跑完即退（单进程 ~81MB，用完即还）。
package bingmoli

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

func (p *Provider) ID() string    { return "bing-moli" }
func (p *Provider) Label() string { return "Bing (Moli)" }
func (p *Provider) NoAuth() bool  { return true }

var (
	liRe       = regexp.MustCompile(`(?s)<li class="b_algo".*?</li>`)
	h2Block    = regexp.MustCompile(`(?s)<h2[^>]*>(.*?)</h2>`)
	headerLink = regexp.MustCompile(`(?s)class="b_algoheader"[^>]*>\s*<a[^>]+href="([^"]+)"`)
	hrefRe     = regexp.MustCompile(`(?s)<a[^>]+href="([^"]+)"[^>]*>(.*?)</a>`)
	snipRe     = regexp.MustCompile(`(?s)<p[^>]*>(.*?)</p>`)
	base64Re   = regexp.MustCompile(`u=a1([A-Za-z0-9_-]+)`)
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

	base := "https://cn.bing.com/search"
	if ctx.Egress.Proxy != "" {
		base = "https://www.bing.com/search"
	}
	params := url.Values{"q": {query}, "ensearch": {"0"}}
	rawURL := base + "?" + params.Encode()
	mode := "direct"
	if ctx.Egress.Proxy != "" {
		mode = "proxy"
	}
	key := moli.HostOf(rawURL) + ":" + mode

	opts := moli.Opts{
		Wait: wait, Timeout: p.timeout, WaitSelector: "li.b_algo",
		Proxy: ctx.Egress.Proxy, // 修复：带代理出口（走 www.bing.com 时必须走代理）
		Mode:  moli.ModeFromExtra(ctx.Extra), // 实例级 moli_mode：cli/cdp 覆盖全局
	}
	html, challenge, err := moli.FetchFn(bin, rawURL, opts, p.pool, key)
	if err != nil {
		return search.Outcome{}, fmt.Errorf("bing-moli: %w", err)
	}

	if challenge != nil && challenge.Kind == "metarefresh" {
		cookie, cerr := moli.SolveMetaRefresh(rawURL, challenge.Refresh, opts.Proxy, opts.CACert, search.DefaultUA, p.timeout)
		if cerr != nil {
			return search.Outcome{}, fmt.Errorf("bing-moli challenge(%s): %w", rawURL, cerr)
		}
		p.pool.Set(key, cookie, 0)
		opts.Header = moli.InjectOrReplaceCookie(opts.Header, "Cookie: "+cookie)
		opts.WaitScript = ""
		opts.WaitSelector = ""
		html2, _, err2 := moli.FetchFn(bin, rawURL, opts, p.pool, key)
		if err2 == nil {
			return parseBing(html2, max), nil
		}
		return search.Outcome{}, fmt.Errorf("bing-moli challenge solved but no results: %w", err2)
	}

	return parseBing(html, max), nil
}

func parseBing(html string, max int) search.Outcome {
	out := []search.Result{}
	for _, li := range liRe.FindAllString(html, -1) {
		// 跳过必应推广/广告块
		if search.IsAdBlock(li) {
			continue
		}
		hm := h2Block.FindStringSubmatch(li)
		if len(hm) < 2 {
			continue
		}
		var u, t string
		t = search.StripTags(hm[1])
		if lm := headerLink.FindStringSubmatch(li); len(lm) >= 2 {
			u = lm[1]
		} else if am := hrefRe.FindStringSubmatch(hm[1]); len(am) >= 2 {
			u = am[1]
		}
		u = decodeBingURL(u)
		if u == "" || t == "" || strings.HasPrefix(u, "#") {
			continue
		}
		// 跳过字典/翻译类垃圾页
		if search.IsDictionaryPage(t, u) {
			continue
		}
		var s string
		if sm := snipRe.FindStringSubmatch(li); len(sm) >= 2 {
			s = search.StripTags(sm[1])
		}
		out = append(out, search.MakeResult(t, u, s, "bing-moli", len(out)))
		if len(out) >= max {
			break
		}
	}
	return search.Outcome{Results: out, Provider: "bing-moli"}
}

func decodeBingURL(u string) string {
	u = strings.ReplaceAll(u, "&amp;", "&")
	if m := base64Re.FindStringSubmatch(u); len(m) >= 2 {
		if decoded, err := decodeURLBase64(m[1]); err == nil {
			return decoded
		}
	}
	return u
}

func decodeURLBase64(s string) (string, error) {
	s = strings.ReplaceAll(s, "-", "+")
	s = strings.ReplaceAll(s, "_", "/")
	for len(s)%4 != 0 {
		s += "="
	}
	b, err := search.Base64Decode(s)
	return string(b), err
}
