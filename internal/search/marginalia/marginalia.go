// Package marginalia 实现通过 Moli 无头浏览器（CLI 一次性 fetch）抓取 Marginalia Search 结果页。
//
// Marginalia 有一道"等 2 秒"的人机墙（Wait A Moment）：首次访问只显示等待页，
// 等够时间（JS 计时）后自动跳转到真实结果。moli 用 --wait-script 等墙消失再 dump。
// 走 echproxy 出口（DoH 解析）或 mihomo 代理均可（实例 extra.ech_proxy 可配任一）。
package marginalia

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
	return &Provider{bin: "moli", wait: 15 * time.Second, timeout: 120 * time.Second, pool: moli.DefaultCookiePool}
}

func (p *Provider) ID() string    { return "marginalia-moli" }
func (p *Provider) Label() string { return "Marginalia (Moli)" }
func (p *Provider) NoAuth() bool  { return true }

var (
	blockRe = regexp.MustCompile(`(?s)<div class="bg-white dark:bg-gray-800[^"]*"[^>]*>(.*?)</div>\s*</div>`)
	linkRe  = regexp.MustCompile(`<a[^>]+href="(https?://[^"]+)"[^>]*>(.*?)</a>`)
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
	rawURL := "https://search.marginalia.nu/search?" + params.Encode()
	mode := "direct"
	if ctx.Extra["ech_proxy"] != "" {
		mode = "ech"
	}
	key := moli.HostOf(rawURL) + ":" + mode

	// "Wait A Moment" 墙：脚本等到外链足够多（真实结果已渲染）再 dump；
	// 墙消失的条件是等待页被替换，这里用外链计数近似（结果页有几十个外链，等待页只有 ~个位数）。
	opts := moli.Opts{
		Wait: wait, Timeout: p.timeout,
		Proxy: ctx.Extra["ech_proxy"], CACert: ctx.Extra["ech_ca"],
		WaitScript: "document.querySelectorAll('a[href^=\"https://\"]').length > 20",
		Mode:       moli.ModeFromExtra(ctx.Extra), // 实例级 moli_mode：cli/cdp 覆盖全局
	}
	html, challenge, err := moli.FetchFn(bin, rawURL, opts, p.pool, key)
	if err != nil {
		return search.Outcome{}, fmt.Errorf("marginalia-moli: %w", err)
	}

	if challenge != nil && challenge.Kind == "metarefresh" {
		cookie, cerr := moli.SolveMetaRefresh(rawURL, challenge.Refresh, opts.Proxy, opts.CACert, search.DefaultUA, p.timeout)
		if cerr != nil {
			return search.Outcome{}, fmt.Errorf("marginalia-moli challenge(%s): %w", rawURL, cerr)
		}
		p.pool.Set(key, cookie, 0)
		opts.Header = moli.InjectOrReplaceCookie(opts.Header, "Cookie: "+cookie)
		opts.WaitScript = ""
		opts.WaitSelector = ""
		html2, _, err2 := moli.FetchFn(bin, rawURL, opts, p.pool, key)
		if err2 == nil {
			return parseMarginalia(html2, max), nil
		}
		return search.Outcome{}, fmt.Errorf("marginalia-moli challenge solved but no results: %w", err2)
	}

	return parseMarginalia(html, max), nil
}

func parseMarginalia(html string, max int) search.Outcome {
	out := []search.Result{}
	seen := map[string]bool{}
	for _, m := range blockRe.FindAllStringSubmatch(html, -1) {
		block := m[1]
		// 跳过 Filter 侧栏块（标题为 Filter 的块不是结果）
		if strings.Contains(block, "fa-filter") {
			continue
		}
		// 跳过 Marginalia 推广/广告块
		if search.IsAdBlock(block) {
			continue
		}
		lm := linkRe.FindStringSubmatch(block)
		if len(lm) < 3 {
			continue
		}
		u := strings.ReplaceAll(lm[1], "&amp;", "&")
		t := strings.TrimSpace(search.StripTags(lm[2]))
		if t == "" || u == "" || seen[u] {
			continue
		}
		// 过滤 Marginalia 站内/归档链接
		if strings.Contains(u, "marginalia.nu") || strings.Contains(u, "web.archive.org") {
			continue
		}
		seen[u] = true
		out = append(out, search.MakeResult(t, u, "", "marginalia-moli", len(out)))
		if len(out) >= max {
			break
		}
	}
	return search.Outcome{Results: out, Provider: "marginalia-moli"}
}
