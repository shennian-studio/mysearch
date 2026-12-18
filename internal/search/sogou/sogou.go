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
	// vrwrapStartRe 定位搜狗结果块起点。
	// 新版搜狗是 React 渲染，块内嵌套 div（h3 的 <a> 里还有 <div>），
	// 用非贪婪 `(.*?)</div>` 会在内层 div 处截断，标题根本不在块内，
	// 因此按"起点到下一起点"切分整块。
	vrwrapStartRe = regexp.MustCompile(`<div[^>]*class="[^"]*\bvrwrap\b[^"]*"[^>]*>`)
	h3Re          = regexp.MustCompile(`(?s)<h3[^>]*>(.*?)</h3>`)
	hrefRe        = regexp.MustCompile(`<a[^>]+href="([^"]+)"`)
	// dataURLRe 搜狗结果的真实地址属性（与 searxng engines/sogou.py 一致）
	dataURLRe = regexp.MustCompile(`data-url="([^"]+)"`)
	// summaryRe 摘要容器。类名带哈希后缀（card_normal_result__summary_1a50），
	// 只匹配稳定前缀。
	summaryRe = regexp.MustCompile(`(?s)<div[^>]*class="[^"]*summary[^"]*"[^>]*>(.*?)</div>`)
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
	rawURL := search.SearchBase(ctx, "https://www.sogou.com") + "/web?" + params.Encode()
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
	html, challenge, err := moli.FetchFn(bin, rawURL, opts, p.pool, key)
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
		html2, _, err2 := moli.FetchFn(bin, rawURL, opts, p.pool, key)
		if err2 == nil {
			return parseSogou(html2, max), nil
		}
		return search.Outcome{}, fmt.Errorf("sogou-moli challenge solved but no results: %w", err2)
	}

	return parseSogou(html, max), nil
}

func parseSogou(html string, max int) search.Outcome {
	out := []search.Result{}
	// 按 vrwrap 块切分；若切不出则回退到全页 h3 扫描
	blocks := splitVRWrap(html)
	if len(blocks) == 0 {
		return parseByH3(html, max)
	}
	for _, block := range blocks {

		// 跳过搜狗推广/广告块
		if search.IsAdBlock(block) {
			continue
		}

		hm := h3Re.FindStringSubmatch(block)
		if len(hm) < 2 {
			continue
		}
		t := search.StripTags(hm[1])
		u := extractSogouURL(hm[1], block)
		if u == "" || t == "" {
			continue
		}
		if strings.HasPrefix(u, "#") {
			continue
		}
		// 跳过字典/翻译类垃圾页（搜狗对"FEX 转译"这类 query 会优先给词典卡片）
		if search.IsDictionaryPage(t, u) {
			continue
		}
		// 老版搜狗跳转链接 /link?url=<加密串>：拼成绝对 URL 保证可点（目标由搜狗跳转）
		if strings.HasPrefix(u, "/link?") {
			u = "https://www.sogou.com" + u
		}
		snippet := ""
		if sm := summaryRe.FindStringSubmatch(block); len(sm) >= 2 {
			snippet = strings.TrimSpace(search.StripTags(sm[1]))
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

// extractSogouURL 取搜狗结果的真实地址。
//
// 新版搜狗（React）：h3 内 a 标签的 href 就是真实地址。
// 老版搜狗：href 是 /link?url=<加密串> 跳转链，真实地址在同一块的 data-url 里。
// 取法与 searxng engines/sogou.py 的 _extract_url 一致。
func extractSogouURL(h3, block string) string {
	clean := func(s string) string { return strings.ReplaceAll(s, "&amp;", "&") }

	href := ""
	if m := hrefRe.FindStringSubmatch(h3); len(m) >= 2 {
		href = clean(m[1])
	}
	if href == "" {
		if m := hrefRe.FindStringSubmatch(block); len(m) >= 2 {
			href = clean(m[1])
		}
	}
	// 跳转链：真实地址在块内 data-url
	if strings.HasPrefix(href, "/link?") {
		if m := dataURLRe.FindStringSubmatch(block); len(m) >= 2 {
			return clean(m[1])
		}
		return href
	}
	if href != "" {
		return href
	}
	// 没有 href 就退回 data-url
	if m := dataURLRe.FindStringSubmatch(block); len(m) >= 2 {
		return clean(m[1])
	}
	return ""
}

// splitVRWrap 按 vrwrap 块起点把页面切成结果块。
//
// 不能用非贪婪 `(.*?)</div>` 匹配块内容：搜狗新版块内嵌套 div
// （h3 的 <a> 里还有 <div>），会在内层 </div> 处提前截断，导致标题丢失。
func splitVRWrap(html string) []string {
	locs := vrwrapStartRe.FindAllStringIndex(html, -1)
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
