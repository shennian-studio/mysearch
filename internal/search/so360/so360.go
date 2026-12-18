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
	// resListStartRe 定位 360 结果块起点；按"起点到下一起点"切分整块，
	// 避免非贪婪 `(.*?)</li>` 在嵌套 li 处截断（块内嵌 li 时标题会丢失）。
	resListStartRe = regexp.MustCompile(`<li[^>]*class="[^"]*\bres-list\b[^"]*"[^>]*>`)
	h3Re           = regexp.MustCompile(`(?s)<h3[^>]*>(.*?)</h3>`)
	hrefRe         = regexp.MustCompile(`<a[^>]+href="([^"]+)"`)
	// mdURLRe 取 360 的 data-mdurl 属性：真实目标地址放这里，
	// href 是 so.com/link?m=... 加密跳转链（点开是中转页 hao.360.com）。
	// 与 searxng engines/360search.py 的 @data-mdurl 取法一致。
	mdURLRe = regexp.MustCompile(`data-mdurl="([^"]+)"`)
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
	rawURL := search.SearchBase(ctx, "https://www.so.com") + "/s?" + params.Encode()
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
	html, challenge, err := moli.FetchFn(bin, rawURL, opts, p.pool, key)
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
		html2, _, err2 := moli.FetchFn(bin, rawURL, opts, p.pool, key)
		if err2 == nil {
			return parse360(html2, max), nil
		}
		return search.Outcome{}, fmt.Errorf("so360-moli challenge solved but no results: %w", err2)
	}

	return parse360(html, max), nil
}

func parse360(html string, max int) search.Outcome {
	out := []search.Result{}
	for _, block := range splitResList(html) {

		// 跳过360推广/广告块
		if search.IsAdBlock(block) {
			continue
		}

		hm := h3Re.FindStringSubmatch(block)
		if len(hm) < 2 {
			continue
		}
		t := search.StripTags(hm[1])
		// URL 取值顺序：h3 内 data-mdurl（真实地址）→ h3 内 href → 整块 data-mdurl。
		// 不要直接取整块第一个 href：块内可能先出现导航链接（导航/必应搜索/视频），
		// 那不是当前结果的地址。
		u := extract360URL(hm[1])
		if u == "" {
			u = extract360URL(block)
		}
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

// splitResList 按 res-list 块起点把页面切成结果块（见 resListStartRe 注释）。
func splitResList(html string) []string {
	locs := resListStartRe.FindAllStringIndex(html, -1)
	if len(locs) == 0 {
		return nil
	}
	blocks := make([]string, 0, len(locs))
	for i, loc := range locs {
		end := len(html)
		if i+1 < len(locs) {
			end = locs[i+1][0]
		}
		blocks = append(blocks, html[loc[0]:end])
	}
	return blocks
}

// extract360URL 从一段 HTML 里取 360 结果的真实目标地址。
//
// 360 把真实地址放在 data-mdurl 属性里，href 则是 so.com/link?m=... 加密跳转链
// （点开是 hao.360.com 中转页，不是目标站点）。取法与 searxng engines/360search.py
// 的 @data-mdurl 一致；没有 data-mdurl 时退回 href。
func extract360URL(fragment string) string {
	if m := mdURLRe.FindStringSubmatch(fragment); len(m) >= 2 {
		return strings.ReplaceAll(m[1], "&amp;", "&")
	}
	if m := hrefRe.FindStringSubmatch(fragment); len(m) >= 2 {
		return strings.ReplaceAll(m[1], "&amp;", "&")
	}
	return ""
}
