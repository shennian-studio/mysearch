// Package searxng 实现 SearXNG 元搜索 provider（程序化实例池 + JSON/HTML 双通道）。
// SearXNG 作为一个上游 provider 接入，不是骨架（AGPL 边界：不 fork 其代码）。
package searxng

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"mysearch/internal/search"
)

var defaultInstances = []string{
	"https://searx.be",
	"https://search.inetol.net",
	"https://paulgo.io",
	"https://priv.au",
	"https://searx.tiekoetter.com",
	"https://search.rhscz.eu",
	"https://searxng.world",
}

type registry struct {
	mu    sync.Mutex
	at    time.Time
	urls  []string
	ttl   time.Duration
}

var reg = &registry{ttl: 6 * time.Hour}

// Provider SearXNG 实例
type Provider struct {
	upstream  string
	instances string // 用户覆盖（逗号分隔），来自实例 extra
}

func New(upstream, instances string) *Provider {
	return &Provider{upstream: upstream, instances: instances}
}
func (p *Provider) ID() string    { return "searxng" }
func (p *Provider) Label() string { return "SearXNG" }
func (p *Provider) NoAuth() bool  { return true }

// pool 返回可用实例列表：用户覆盖 > 双 feed 注册表 > 默认清单
func (p *Provider) pool(ctx search.Ctx) []string {
	if strings.TrimSpace(p.instances) != "" {
		out := []string{}
		for _, s := range strings.Split(p.instances, ",") {
			s = strings.TrimSpace(strings.TrimRight(s, "/"))
			if s != "" {
				out = append(out, s)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	return fetchRegistry(ctx)
}

func fetchRegistry(ctx search.Ctx) []string {
	reg.mu.Lock()
	defer reg.mu.Unlock()
	if time.Since(reg.at) < reg.ttl && len(reg.urls) > 0 {
		return reg.urls
	}
	hc, err := search.NewHTTPClient(ctx)
	if err != nil {
		return defaultInstances
	}
	// feed: searx.space 官方注册表
	body, err := search.FetchText(hc, ctx, "https://searx.space/data/instances.json", "")
	if err == nil {
		var data struct {
			Instances map[string]struct {
				NetworkType string `json:"network_type"`
				HTTP        struct {
					StatusCode int    `json:"status_code"`
					Grade      string `json:"grade"`
				} `json:"http"`
				Uptime struct {
					Month float64 `json:"uptimeMonth"`
				} `json:"uptime"`
			} `json:"instances"`
		}
		if json.Unmarshal([]byte(body), &data) == nil {
			out := []string{}
			for u, meta := range data.Instances {
				if meta.NetworkType != "normal" || meta.HTTP.StatusCode != 200 || meta.Uptime.Month < 95 {
					continue
				}
				g := strings.ToUpper(meta.HTTP.Grade)
				if g != "A+" && g != "A" && g != "B" {
					continue
				}
				out = append(out, strings.TrimRight(u, "/"))
			}
			if len(out) > 0 {
				reg.urls = out
				reg.at = time.Now()
				return out
			}
		}
	}
	reg.urls = defaultInstances
	reg.at = time.Now()
	return defaultInstances
}

func (p *Provider) Search(query string, max int, ctx search.Ctx) (search.Outcome, error) {
	hc, err := search.NewHTTPClient(ctx)
	if err != nil {
		return search.Outcome{}, err
	}
	for _, inst := range p.pool(ctx) {
		params := url.Values{"q": {query}, "format": {"json"}, "language": {"all"}}
		body, status, err := search.FetchJSON(hc, ctx, inst+"/search?"+params.Encode(), "GET", "", "", nil, nil)
		if err != nil || status >= 300 {
			continue
		}
		var data struct {
			Results []struct {
				Title        string  `json:"title"`
				URL          string  `json:"url"`
				Content      string  `json:"content"`
				Engine       string  `json:"engine"`
				PublishedDate string `json:"publishedDate"`
				Thumbnail    string  `json:"thumbnail"`
			} `json:"results"`
		}
		if json.Unmarshal(body, &data) != nil {
			continue
		}
		out := []search.Result{}
		for _, r := range data.Results {
			if r.URL == "" || r.Title == "" {
				continue
			}
			res := search.MakeResult(search.StripTags(r.Title), r.URL, search.StripTags(r.Content), "searxng/"+r.Engine, len(out))
			res.Engine = r.Engine
			if r.PublishedDate != "" {
				res.PublishedAt = &r.PublishedDate
			}
			if r.Thumbnail != "" {
				res.ImageURL = &r.Thumbnail
			}
			out = append(out, res)
			if len(out) >= max {
				break
			}
		}
		if len(out) > 0 {
			return search.Outcome{Results: out, Provider: "searxng@" + inst}, nil
		}
	}
	return search.Outcome{}, fmt.Errorf("searxng: no instance returned results")
}
