// Package bing 实现 Bing 匿名 HTML 搜索（免 key，cn.bing.com 大陆可用）。
package bing

import (
	"net/url"
	"regexp"
	"strings"

	"mysearch/internal/search"
)

type Provider struct{}

func New() *Provider              { return &Provider{} }
func (p *Provider) ID() string    { return "bing" }
func (p *Provider) Label() string { return "Bing" }
func (p *Provider) NoAuth() bool  { return true }

var (
	liRe       = regexp.MustCompile(`(?s)<li class="b_algo".*?</li>`)
	h2Block    = regexp.MustCompile(`(?s)<h2[^>]*>(.*?)</h2>`)
	headerLink = regexp.MustCompile(`(?s)class="b_algoheader"[^>]*>\s*<a[^>]+href="([^"]+)"`)
	hrefRe     = regexp.MustCompile(`(?s)<a[^>]+href="([^"]+)"[^>]*>(.*?)</a>`)
	snipRe     = regexp.MustCompile(`(?s)<p[^>]*>(.*?)</p>`)
	base64Re   = regexp.MustCompile(`u=a1([A-Za-z0-9_-]+)`)
	dateRe     = regexp.MustCompile(`(?s)<span[^>]*class="[^"]*rtime[^"]*"[^>]*>([^<]{0,40})</span>`)
	yearRe     = regexp.MustCompile(`\d{4}`)
)

func (p *Provider) Search(query string, max int, ctx search.Ctx) (search.Outcome, error) {
	hc, err := search.NewPlainHTTPClient(ctx)
	if err != nil {
		return search.Outcome{}, err
	}
	base := search.SearchBase(ctx, "https://cn.bing.com") + "/search"
	if ctx.Egress.Proxy != "" {
		base = search.SearchBase(ctx, "https://www.bing.com") + "/search"
	}
	params := url.Values{"q": {query}, "ensearch": {"0"}}
	html, err := search.FetchText(hc, ctx, base+"?"+params.Encode(), "")
	if err != nil {
		return search.Outcome{}, err
	}
	return parseBing(html, max), nil
}

func parseBing(html string, max int) search.Outcome {
	out := []search.Result{}
	for _, li := range liRe.FindAllString(html, -1) {
		hm := h2Block.FindStringSubmatch(li)
		if len(hm) < 2 {
			continue
		}
		// h2 内找任意 a href（标题文本与链接分离时也能拿到）
		var u, t string
		t = search.StripTags(hm[1])
		// Bing 新版：标题链接在 <div class="b_algoheader"><a href="..."> 里（h2 被 a 包裹）
		if lm := headerLink.FindStringSubmatch(li); len(lm) >= 2 {
			u = lm[1]
		} else if am := hrefRe.FindStringSubmatch(hm[1]); len(am) >= 2 {
			u = am[1]
		}
		u = decodeBingURL(u)
		if u == "" || t == "" || strings.HasPrefix(u, "#") {
			continue
		}
		var s string
		if sm := snipRe.FindStringSubmatch(li); len(sm) >= 2 {
			s = search.StripTags(sm[1])
		}
		res := search.MakeResult(t, u, s, "bing", len(out))
		if dm := dateRe.FindStringSubmatch(li); len(dm) >= 2 {
			dateStr := strings.TrimSpace(search.StripTags(dm[1]))
			if dateStr != "" && yearRe.MatchString(dateStr) {
				res.PublishedAt = &dateStr
			}
		}
		out = append(out, res)
		if len(out) >= max {
			break
		}
	}
	return search.Outcome{Results: out, Provider: "bing"}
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

var _ = url.Parse
