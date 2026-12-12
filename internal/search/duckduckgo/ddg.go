// Package duckduckgo 实现 DuckDuckGo 匿名 HTML 搜索（免 key，照搬 myrelay 两步 cookie 流程）。
package duckduckgo

import (
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"mysearch/internal/search"
)

type Provider struct{}

func New() *Provider              { return &Provider{} }
func (p *Provider) ID() string    { return "duckduckgo" }
func (p *Provider) Label() string { return "DuckDuckGo" }
func (p *Provider) NoAuth() bool  { return true }

var vqdRe = regexp.MustCompile(`vqd=["']?([\d-]+)`)
var resultRe = regexp.MustCompile(`(?s)<a[^>]+class="[^"]*result__a[^"]*"[^>]*href="([^"]+)"[^>]*>(.*?)</a>(.*?)(?:<a[^>]+class="[^"]*result__snippet[^"]*"[^>]*>(.*?)</a>|<a[^>]+class="[^"]*result__snippet[^"]*">(?s:.*?)</a>)?`)

func (p *Provider) Search(query string, max int, ctx search.Ctx) (search.Outcome, error) {
	hc, err := search.NewHTTPClient(ctx)
	if err != nil {
		return search.Outcome{}, err
	}
	// step1: 取 vqd
	form := url.Values{"q": {query}}
	html, err := search.FetchForm(hc, ctx, "https://duckduckgo.com/", form)
	if err != nil {
		return search.Outcome{}, err
	}
	m := vqdRe.FindStringSubmatch(html)
	if len(m) < 2 {
		return search.Outcome{}, nil
	}
	vqd := m[1]
	// step2: 拉结果
	params := url.Values{"q": {query}, "o": {"json"}, "vqd": {vqd}, "kl": {"us-en"}}
	body, err := search.FetchText(hc, ctx, "https://links.duckduckgo.com/d.js?"+params.Encode(), "https://duckduckgo.com/")
	if err != nil {
		return search.Outcome{}, err
	}
	return parseJSONResults(body, max), nil
}

func parseJSONResults(body string, max int) search.Outcome {
	var rows []map[string]any
	if err := json.Unmarshal([]byte(body), &rows); err != nil {
		// 退回 HTML 解析
		return parseHTMLResults(body, max)
	}
	out := []search.Result{}
	for _, r := range rows {
		u, _ := r["u"].(string)
		t, _ := r["title"].(string)
		s, _ := r["s"].(string)
		if u == "" || t == "" {
			continue
		}
		if strings.HasPrefix(u, "//duckduckgo.com/l/") || strings.Contains(u, "uddg=") {
			if parsed, err := url.Parse(u); err == nil {
				if uddg := parsed.Query().Get("uddg"); uddg != "" {
					u = uddg
				}
			}
		}
		out = append(out, search.MakeResult(search.StripTags(t), u, search.StripTags(s), "duckduckgo", len(out)))
		if len(out) >= max {
			break
		}
	}
	return search.Outcome{Results: out, Provider: "duckduckgo"}
}

func parseHTMLResults(html string, max int) search.Outcome {
	out := []search.Result{}
	for _, m := range resultRe.FindAllStringSubmatch(html, -1) {
		if len(m) < 3 {
			continue
		}
		u, _ := url.QueryUnescape(m[1])
		t := search.StripTags(m[2])
		var s string
		if len(m) >= 5 {
			s = search.StripTags(m[4])
		}
		if u == "" || t == "" {
			continue
		}
		out = append(out, search.MakeResult(t, u, s, "duckduckgo", len(out)))
		if len(out) >= max {
			break
		}
	}
	return search.Outcome{Results: out, Provider: "duckduckgo"}
}

var _ = http.MethodGet
