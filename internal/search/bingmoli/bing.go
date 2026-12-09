// Package bingmoli 实现通过 Moli 无头浏览器（CDP）抓取 Bing 搜索。
// 与 internal/search/bing 的 plain HTTP 路径并行：同一个 Bing 源，
// 走浏览器渲染而非原始 HTML，适合 plain HTTP 被挑战的场景。
// 自用定位：不做指纹伪装，不绕风控，挂了就降权兜底。
package bingmoli

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"mysearch/internal/moli"
	"mysearch/internal/search"
)

type Provider struct {
	moliURL string
	wait    time.Duration
}

func New() *Provider {
	return &Provider{
		moliURL: "http://127.0.0.1:9222",
		wait:    15 * time.Second,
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
	moliURL := p.moliURL
	if v := ctx.Extra["moli_url"]; v != "" {
		moliURL = v
	}
	wait := p.wait
	if v := ctx.Extra["moli_wait_ms"]; v != "" {
		if ms, err := parseMs(v); err == nil && ms > 0 {
			wait = time.Duration(ms) * time.Millisecond
		}
	}

	base := "https://cn.bing.com/search"
	if ctx.Egress.Proxy != "" {
		base = "https://www.bing.com/search"
	}
	params := url.Values{"q": {query}, "ensearch": {"0"}}
	rawURL := base + "?" + params.Encode()

	client := moli.New(moliURL)
	html, err := client.SearchBing(rawURL, wait)
	if err != nil {
		return search.Outcome{}, fmt.Errorf("bing-moli: %w", err)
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

func parseMs(s string) (int64, error) {
	s = strings.TrimSpace(s)
	if strings.HasSuffix(s, "s") {
		s = strings.TrimSuffix(s, "s")
		var sec float64
		_, err := fmt.Sscanf(s, "%f", &sec)
		if err != nil {
			return 0, err
		}
		return int64(sec * 1000), nil
	}
	var ms int64
	_, err := fmt.Sscanf(s, "%d", &ms)
	return ms, err
}

var _ = time.Second
