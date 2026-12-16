// Package shenma 实现通过 Moli 无头浏览器抓取神马搜索结果页。
// 神马为国内源（m.sm.cn），moli 直连即可（无需 echproxy 出口），但保留 ech_proxy 可选。
// 结果块的标题与真实 URL 位于 data-reco 属性（HTML 实体编码的 JSON：article_title / norm_url）。
//
// 注意（2026-12-16）：神马 m.sm.cn 会间歇触发 x5 滑块验证码（punish，
// 页面内含 x5secdata / window._config_={"action":"captcha" ...}），此时
// 返回约 1KB 的验证码页，不含 data-reco。CDP/serve 无法自动化拖动滑块
//（真浏览器也会遇到），waitSelector 在 25s 内永远等不到 → 返回 0 条。
// 上层应按可重试错误处理，不要死等。
package shenma

import (
	"fmt"
	"html"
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

func (p *Provider) ID() string    { return "shenma-moli" }
func (p *Provider) Label() string { return "神马搜索 (Moli)" }
func (p *Provider) NoAuth() bool  { return true }

var recoRe = regexp.MustCompile(`data-reco="([^"]+)"`)

type reco struct {
	Title string
	URL   string
}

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
	// 神马搜索结果页（手机端 m.sm.cn，含 data-reco）
	params := url.Values{"q": {query}}
	rawURL := "https://m.sm.cn/s?" + params.Encode()
	mode := "direct"
	if ctx.Extra["ech_proxy"] != "" {
		mode = "ech"
	}
	key := moli.HostOf(rawURL) + ":" + mode

	opts := moli.Opts{
		Wait: wait, Timeout: p.timeout,
		Proxy: ctx.Extra["ech_proxy"], CACert: ctx.Extra["ech_ca"],
		WaitSelector: "[data-reco]",
	}
	html, challenge, err := moli.Fetch(bin, rawURL, opts, p.pool, key)
	if err != nil {
		return search.Outcome{}, fmt.Errorf("shenma-moli: %w", err)
	}

	if challenge != nil && challenge.Kind == "metarefresh" {
		cookie, cerr := moli.SolveMetaRefresh(rawURL, challenge.Refresh, opts.Proxy, opts.CACert, search.DefaultUA, p.timeout)
		if cerr != nil {
			return search.Outcome{}, fmt.Errorf("shenma-moli challenge(%s): %w", rawURL, cerr)
		}
		p.pool.Set(key, cookie, 0)
		opts.Header = moli.InjectOrReplaceCookie(opts.Header, "Cookie: "+cookie)
		opts.WaitScript = ""
		html2, _, err2 := moli.Fetch(bin, rawURL, opts, p.pool, key)
		if err2 == nil {
			return parseShenma(html2, max), nil
		}
		return search.Outcome{}, fmt.Errorf("shenma-moli challenge solved but no results: %w", err2)
	}

	return parseShenma(html, max), nil
}

func parseShenma(html string, max int) search.Outcome {
	out := []search.Result{}
	seen := map[string]bool{}
	for _, m := range recoRe.FindAllString(html, -1) {
		raw := htmlUnescapeAttr(m)
		title := jsonField(raw, "article_title")
		u := jsonField(raw, "norm_url")
		if title == "" || u == "" {
			continue
		}
		title = search.StripTags(title)
		// 跳过神马推广/广告：标题含推广/广告/赞助
		if strings.Contains(title, "推广") || strings.Contains(title, "广告") || strings.Contains(title, "赞助") {
			continue
		}
		if seen[u] {
			continue
		}
		seen[u] = true
		out = append(out, search.MakeResult(title, u, "", "shenma-moli", len(out)))
		if len(out) >= max {
			break
		}
	}
	return search.Outcome{Results: out, Provider: "shenma-moli"}
}

func htmlUnescapeAttr(s string) string {
	return html.UnescapeString(s)
}

// jsonField 从（已解码的）JSON-ish 文本中取字段值。
// data-reco 解码后形如 {"article_title":"...","norm_url":"https://..."}。
func jsonField(s, key string) string {
	needle := `"` + key + `":"`
	i := strings.Index(s, needle)
	if i < 0 {
		return ""
	}
	rest := s[i+len(needle):]
	// 找未转义的结束引号
	for j := 0; j < len(rest); j++ {
		if rest[j] == '\\' {
			j++
			continue
		}
		if rest[j] == '"' {
			return rest[:j]
		}
	}
	return ""
}
