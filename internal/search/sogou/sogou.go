// Package sogou 实现通过 Moli 无头浏览器（CLI 一次性 fetch）抓取搜狗搜索结果页。
// 搜狗为国内源，moli 直连即可（无需 echproxy 出口），但保留 ech_proxy 可选。
package sogou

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

func (p *Provider) ID() string    { return "sogou-moli" }
func (p *Provider) Label() string { return "搜狗搜索 (Moli)" }
func (p *Provider) NoAuth() bool  { return true }

var (
	vrwrapRe = regexp.MustCompile(`(?s)<div[^>]*class="[^"]*\bvrwrap\b[^"]*"[^>]*>(.*?)</div>`)
	h3Re     = regexp.MustCompile(`(?s)<h3[^>]*>(.*?)</h3>`)
	hrefRe   = regexp.MustCompile(`<a[^>]+href="([^"]+)"`)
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
	params := url.Values{"query": {query}}
	rawURL := "https://www.sogou.com/web?" + params.Encode()
	mode := "direct"
	if ctx.Extra["ech_proxy"] != "" {
		mode = "ech"
	}
	key := moli.HostOf(rawURL) + ":" + mode

	opts := moli.Opts{
		Wait: wait, Timeout: p.timeout,
		Proxy: ctx.Extra["ech_proxy"], CACert: ctx.Extra["ech_ca"],
		WaitSelector: ".vrwrap",
	}
	html, challenge, err := moli.Fetch(bin, rawURL, opts, p.pool, key)
	if err != nil {
		return search.Outcome{}, fmt.Errorf("sogou-moli: %w", err)
	}

	if challenge != nil && challenge.Kind == "metarefresh" {
		cookie, cerr := moli.SolveMetaRefresh(rawURL, challenge.Refresh, opts.Proxy, opts.CACert, search.DefaultUA, p.timeout)
		if cerr != nil {
			return search.Outcome{}, fmt.Errorf("sogou-moli challenge(%s): %w", rawURL, cerr)
		}
		p.pool.Set(key, cookie, 0)
		opts.Header = moli.InjectOrReplaceCookie(opts.Header, "Cookie: "+cookie)
		opts.WaitScript = ""
		html2, _, err2 := moli.Fetch(bin, rawURL, opts, p.pool, key)
		if err2 == nil {
			return parseSogou(html2, max), nil
		}
		return search.Outcome{}, fmt.Errorf("sogou-moli challenge solved but no results: %w", err2)
	}

	return parseSogou(html, max), nil
}

func parseSogou(html string, max int) search.Outcome {
	out := []search.Result{}
	// 优先按 vrwrap 块切分；若正则不中则回退到全页 h3 扫描
	blocks := vrwrapRe.FindAllStringSubmatch(html, -1)
	if len(blocks) == 0 {
		return parseByH3(html, max)
	}
	for _, m := range blocks {
		block := m[1]

		// 跳过搜狗推广/广告块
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
		if u == "" || t == "" {
			continue
		}
		if strings.HasPrefix(u, "#") {
			continue
		}
		// 搜狗跳转链接 /link?url=<加密串>：拼成绝对 URL 保证可点（目标由搜狗跳转）
		if strings.HasPrefix(u, "/link?") {
			u = "https://www.sogou.com" + u
		}
		snippet := ""
		if idx := strings.Index(block, "</h3>"); idx >= 0 {
			snippet = strings.TrimSpace(search.StripTags(block[idx+5:]))
			if len(snippet) > 200 {
				snippet = snippet[:200]
			}
		}
		out = append(out, search.MakeResult(t, u, snippet, "sogou-moli", len(out)))
		if len(out) >= max {
			break
		}
	}
	return search.Outcome{Results: out, Provider: "sogou-moli"}
}

func parseByH3(html string, max int) search.Outcome {
	out := []search.Result{}
	for _, m := range h3Re.FindAllStringSubmatch(html, -1) {
		inner := m[1]
		um := hrefRe.FindStringSubmatch(inner)
		if len(um) < 2 {
			continue
		}
		t := search.StripTags(inner)
		u := strings.ReplaceAll(um[1], "&amp;", "&")
		if u == "" || t == "" {
			continue
		}
		// 跳过标题含推广/广告的块
		if strings.Contains(t, "推广") || strings.Contains(t, "广告") || strings.Contains(t, "赞助") {
			continue
		}
		if strings.HasPrefix(u, "#") {
			continue
		}
		if strings.HasPrefix(u, "/link?") {
			u = "https://www.sogou.com" + u
		}
		out = append(out, search.MakeResult(t, u, "", "sogou-moli", len(out)))
		if len(out) >= max {
			break
		}
	}
	return search.Outcome{Results: out, Provider: "sogou-moli"}
}
