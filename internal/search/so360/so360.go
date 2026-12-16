// Package so360 实现通过 Moli 无头浏览器（CLI 一次性 fetch）抓取 360 搜索结果页。
// 360 为国内源，moli 直连即可（无需 echproxy 出口），但保留 ech_proxy 可选。
package so360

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
	return &Provider{bin: "moli", wait: 10 * time.Second, timeout: 60 * time.Second, pool: moli.DefaultCookiePool}
}

func (p *Provider) ID() string    { return "so360-moli" }
func (p *Provider) Label() string { return "360搜索 (Moli)" }
func (p *Provider) NoAuth() bool  { return true }

var (
	resListRe = regexp.MustCompile(`(?s)<li[^>]*class="[^"]*\bres-list\b[^"]*"[^>]*>(.*?)</li>`)
	h3Re      = regexp.MustCompile(`(?s)<h3[^>]*>(.*?)</h3>`)
	hrefRe    = regexp.MustCompile(`<a[^>]+href="([^"]+)"`)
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
	params := url.Values{"q": {query}}
	rawURL := "https://www.so.com/s?" + params.Encode()
	mode := "direct"
	if ctx.Extra["ech_proxy"] != "" {
		mode = "ech"
	}
	key := moli.HostOf(rawURL) + ":" + mode

	opts := moli.Opts{
		Wait: wait, Timeout: p.timeout,
		Proxy: ctx.Extra["ech_proxy"], CACert: ctx.Extra["ech_ca"],
		WaitSelector: "li.res-list",
	}
	html, challenge, err := moli.Fetch(bin, rawURL, opts, p.pool, key)
	if err != nil {
		return search.Outcome{}, fmt.Errorf("so360-moli: %w", err)
	}

	if challenge != nil && challenge.Kind == "metarefresh" {
		cookie, cerr := moli.SolveMetaRefresh(rawURL, challenge.Refresh, opts.Proxy, opts.CACert, search.DefaultUA, p.timeout)
		if cerr != nil {
			return search.Outcome{}, fmt.Errorf("so360-moli challenge(%s): %w", rawURL, cerr)
		}
		p.pool.Set(key, cookie, 0)
		opts.Header = moli.InjectOrReplaceCookie(opts.Header, "Cookie: "+cookie)
		opts.WaitScript = ""
		html2, _, err2 := moli.Fetch(bin, rawURL, opts, p.pool, key)
		if err2 == nil {
			return parse360(html2, max), nil
		}
		return search.Outcome{}, fmt.Errorf("so360-moli challenge solved but no results: %w", err2)
	}

	return parse360(html, max), nil
}

func parse360(html string, max int) search.Outcome {
	out := []search.Result{}
	for _, m := range resListRe.FindAllStringSubmatch(html, -1) {
		block := m[1]

		// 跳过360推广/广告块
		if search.IsAdBlock(block) {
			continue
		}

		hm := h3Re.FindStringSubmatch(block)
		if len(hm) < 2 {
			continue
		}
		t := search.StripTags(hm[1])
		u := ""
		if um := hrefRe.FindStringSubmatch(block); len(um) >= 2 {
			u = strings.ReplaceAll(um[1], "&amp;", "&")
		}
		// 360 跳转链接 so.com/link?m=... 携带真实地址加密参数；保留跳转链接
		// （其目标为结果页，调用方跟随即可）；过滤页内锚点
		if u == "" || t == "" || strings.HasPrefix(u, "#") {
			continue
		}
		// 跳过字典/翻译类垃圾页
		if search.IsDictionaryPage(t, u) {
			continue
		}
		snippet := ""
		if idx := strings.Index(block, "</h3>"); idx >= 0 {
			snippet = strings.TrimSpace(search.StripTags(block[idx+5:]))
			if len(snippet) > 200 {
				snippet = snippet[:200]
			}
		}
		out = append(out, search.MakeResult(t, u, snippet, "so360-moli", len(out)))
		if len(out) >= max {
			break
		}
	}
	return search.Outcome{Results: out, Provider: "so360-moli"}
}
