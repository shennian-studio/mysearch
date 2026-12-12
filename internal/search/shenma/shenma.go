// Package shenma 实现通过 Moli 无头浏览器（CLI 一次性 fetch）抓取神马搜索结果页。
// 神马为国内源（m.sm.cn），moli 直连即可（无需 echproxy 出口），但保留 ech_proxy 可选。
// 结果块的标题与真实 URL 位于 data-reco 属性（HTML 实体编码的 JSON：article_title / norm_url）。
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
}

func New() *Provider {
	return &Provider{bin: "moli", wait: 10 * time.Second, timeout: 60 * time.Second}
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
	// 移动版结果页（结构与桌面一致，含 data-reco）
	params := url.Values{"q": {query}}
	rawURL := "https://m.sm.cn/s?" + params.Encode()

	html, err := moli.FetchHTMLOpts(bin, rawURL, moli.Opts{
		Wait: wait, Timeout: p.timeout,
		Proxy: ctx.Extra["ech_proxy"], CACert: ctx.Extra["ech_ca"],
		WaitSelector: "[data-reco]",
	})
	if err != nil {
		return search.Outcome{}, fmt.Errorf("shenma-moli: %w", err)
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
