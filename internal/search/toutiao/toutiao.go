// Package toutiao 实现通过 Moli 无头浏览器（CLI 一次性 fetch）抓取头条搜索结果页。
// 头条为国内源，moli 直连即可（无需 echproxy 出口），但保留 ech_proxy 可选。
// 结果链接为 sou.toutiao.com/search/jump?url=<编码真实地址>，解析时解出真实 URL。
package toutiao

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

func (p *Provider) ID() string    { return "toutiao-moli" }
func (p *Provider) Label() string { return "头条搜索 (Moli)" }
func (p *Provider) NoAuth() bool  { return true }

var (
	// 结果块以 class="result-content" data-i="N" 出现；第一个块（双 data-i=0）是热搜区，跳过
	blockStartRe = regexp.MustCompile(`class="result-content" data-i="(\d+)"`)
	linkRe       = regexp.MustCompile(`(?s)<a[^>]+href="(https://sou\.toutiao\.com/search/jump\?url=[^"]+)"[^>]*>(.*?)</a>`)
	h3Re         = regexp.MustCompile(`(?s)<h3[^>]*>(.*?)</h3>`)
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
	params := url.Values{"keyword": {query}}
	rawURL := "https://www.toutiao.com/search/?" + params.Encode()
	mode := "direct"
	if ctx.Extra["ech_proxy"] != "" {
		mode = "ech"
	}
	key := moli.HostOf(rawURL) + ":" + mode

	opts := moli.Opts{
		Wait: wait, Timeout: p.timeout,
		Proxy: ctx.Extra["ech_proxy"], CACert: ctx.Extra["ech_ca"],
		WaitSelector: ".result-content",
	}
	html, challenge, err := moli.FetchFn(bin, rawURL, opts, p.pool, key)
	if err != nil {
		return search.Outcome{}, fmt.Errorf("toutiao-moli: %w", err)
	}

	if challenge != nil && challenge.Kind == "metarefresh" {
		cookie, cerr := moli.SolveMetaRefresh(rawURL, challenge.Refresh, opts.Proxy, opts.CACert, search.DefaultUA, p.timeout)
		if cerr != nil {
			return search.Outcome{}, fmt.Errorf("toutiao-moli challenge(%s): %w", rawURL, cerr)
		}
		p.pool.Set(key, cookie, 0)
		opts.Header = moli.InjectOrReplaceCookie(opts.Header, "Cookie: "+cookie)
		opts.WaitScript = ""
		html2, _, err2 := moli.FetchFn(bin, rawURL, opts, p.pool, key)
		if err2 == nil {
			return parseToutiao(html2, max), nil
		}
		return search.Outcome{}, fmt.Errorf("toutiao-moli challenge solved but no results: %w", err2)
	}

	return parseToutiao(html, max), nil
}

func parseToutiao(html string, max int) search.Outcome {
	out := []search.Result{}
	seen := map[string]bool{}
	// 按 result-content 块切分：块 0 是热搜区（双 data-i=0），跳过；其余块取首个 jump 链接
	locs := blockStartRe.FindAllStringSubmatchIndex(html, -1)
	type blk struct{ start, end int }
	var blocks []blk
	for i, loc := range locs {
		end := len(html)
		if i+1 < len(locs) {
			end = locs[i+1][0]
		}
		blocks = append(blocks, blk{loc[0], end})
	}
	for bi, b := range blocks {
		if bi == 0 {
			continue // 热搜块
		}
		seg := html[b.start:b.end]

		// 跳过头条推广/广告块
		if search.IsAdBlock(seg) {
			continue
		}

		m := linkRe.FindStringSubmatch(seg)
		if len(m) < 3 {
			continue
		}
		jumpURL, inner := m[1], m[2]
		t := strings.TrimSpace(search.StripTags(inner))
		if t == "" {
			// 标题可能在 h3 里
			if hm := h3Re.FindStringSubmatch(seg); len(hm) >= 2 {
				t = strings.TrimSpace(search.StripTags(hm[1]))
			}
		}
		if t == "" {
			continue
		}
		real := jumpURL
		if u, err := url.Parse(jumpURL); err == nil {
			if ru := u.Query().Get("url"); ru != "" {
				if dec, derr := url.QueryUnescape(ru); derr == nil {
					real = dec
				} else {
					real = ru
				}
			}
		}
		if real == "" || seen[real] {
			continue
		}
		seen[real] = true
		out = append(out, search.MakeResult(t, real, "", "toutiao-moli", len(out)))
		if len(out) >= max {
			break
		}
	}
	return search.Outcome{Results: out, Provider: "toutiao-moli"}
}
