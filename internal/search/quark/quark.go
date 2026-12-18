// Package quark 实现通过 Moli 无头浏览器（CLI 一次性 fetch）抓取夸克搜索结果页。
// 夸克为国内源，moli 直连即可（无需 echproxy 出口），但保留 ech_proxy 可选。
// 结果页为 JS 渲染（等结果块出现），标题/链接在 qk-title 的 a 标签中。
package quark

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
	return &Provider{bin: "moli", wait: 15 * time.Second, timeout: 90 * time.Second, pool: moli.DefaultCookiePool}
}

func (p *Provider) ID() string    { return "quark-moli" }
func (p *Provider) Label() string { return "夸克搜索 (Moli)" }
func (p *Provider) NoAuth() bool  { return true }

var (
	titleRe = regexp.MustCompile(`(?s)class="qk-title-text[^"]*"[^>]*>(.*?)</div>`)
	linkRe  = regexp.MustCompile(`<a[^>]+href="(https?://[^"]+)"`)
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
	rawURL := search.SearchBase(ctx, "https://so.quark.cn") + "/s?" + params.Encode()
	mode := "direct"
	if ctx.Extra["ech_proxy"] != "" {
		mode = "ech"
	}
	key := moli.HostOf(rawURL) + ":" + mode

	opts := moli.Opts{
		Wait: wait, Timeout: p.timeout,
		Proxy: ctx.Extra["ech_proxy"], CACert: ctx.Extra["ech_ca"],
		WaitSelector: ".qk-title-text",
	}
	html, challenge, err := moli.FetchFn(bin, rawURL, opts, p.pool, key)
	if err != nil {
		return search.Outcome{}, fmt.Errorf("quark-moli: %w", err)
	}

	if challenge != nil && challenge.Kind == "metarefresh" {
		cookie, cerr := moli.SolveMetaRefresh(rawURL, challenge.Refresh, opts.Proxy, opts.CACert, search.DefaultUA, p.timeout)
		if cerr != nil {
			return search.Outcome{}, fmt.Errorf("quark-moli challenge(%s): %w", rawURL, cerr)
		}
		p.pool.Set(key, cookie, 0)
		opts.Header = moli.InjectOrReplaceCookie(opts.Header, "Cookie: "+cookie)
		opts.WaitScript = ""
		html2, _, err2 := moli.FetchFn(bin, rawURL, opts, p.pool, key)
		if err2 == nil {
			return parseQuark(html2, max), nil
		}
		return search.Outcome{}, fmt.Errorf("quark-moli challenge solved but no results: %w", err2)
	}

	return parseQuark(html, max), nil
}

func parseQuark(html string, max int) search.Outcome {
	out := []search.Result{}
	seen := map[string]bool{}
	// 按 qk-title 块切：每块是一个结果（标题在 qk-title-text，链接在外层 a）
	// 只按"结果标题容器"切块：class="qk-title " 或 class="qk-title"，
	// 不能匹配到内层的 qk-title-content / qk-title-text-wrapper
	idxs := regexp.MustCompile(`class="qk-title(?:\s[^"]*)?"`).FindAllStringIndex(html, -1)
	for bi, loc := range idxs {
		end := len(html)
		if bi+1 < len(idxs) {
			end = idxs[bi+1][0]
		}
		seg := html[loc[0]:end]

		// 跳过夸克推广/广告块
		if search.IsAdBlock(seg) {
			continue
		}

		tm := titleRe.FindStringSubmatch(seg)
		lm := linkRe.FindStringSubmatch(seg)
		if len(tm) < 2 || len(lm) < 2 {
			continue
		}
		t := strings.TrimSpace(search.StripTags(tm[1]))
		u := strings.ReplaceAll(lm[1], "&amp;", "&")
		if t == "" || u == "" || seen[u] {
			continue
		}
		// 跳过字典/翻译类垃圾页
		if search.IsDictionaryPage(t, u) {
			continue
		}
		// 过滤站内导航链接
		if strings.Contains(u, "quark.cn") && !strings.Contains(u, "so.quark.cn") {
			continue
		}
		seen[u] = true
		out = append(out, search.MakeResult(t, u, "", "quark-moli", len(out)))
		if len(out) >= max {
			break
		}
	}
	return search.Outcome{Results: out, Provider: "quark-moli"}
}
