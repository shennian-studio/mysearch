// Package baidu 通过 Moli 无头浏览器（CLI 一次性 fetch）抓取百度搜索。
// 百度 SERP 是 JS 渲染页，纯 HTTP 拿不到结果；Moli 渲染后 HTML 可解析。
// 定位：结果块 div.result.c-container；真实 URL 在块级 mu 属性（h3 内 a 多为 /link 跳转）。
package baidu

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
	return &Provider{bin: "moli", wait: 10 * time.Second, timeout: 30 * time.Second, pool: moli.DefaultCookiePool}
}

func (p *Provider) ID() string    { return "baidu-moli" }
func (p *Provider) Label() string { return "百度 (Moli)" }
func (p *Provider) NoAuth() bool  { return true }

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
	params := url.Values{"wd": {query}}
	rawURL := "https://www.baidu.com/s?" + params.Encode()
	key := moli.HostOf(rawURL) + ":direct"

	opts := moli.Opts{Wait: wait, Timeout: p.timeout}
	html, challenge, err := moli.FetchWithCookie(bin, rawURL, opts, p.pool, key)
	if err != nil {
		return search.Outcome{}, fmt.Errorf("baidu-moli: %w", err)
	}

	// 挑战页（Anubis metarefresh）：纯 HTTP 过挑战拿 cookie，写回池，再带 cookie 重取。
	if challenge != nil && challenge.Kind == "metarefresh" {
		cookie, cerr := moli.SolveMetaRefresh(rawURL, challenge.Refresh, opts.Proxy, opts.CACert, search.DefaultUA, p.timeout)
		if cerr != nil {
			return search.Outcome{}, fmt.Errorf("baidu-moli challenge(%s): %w", rawURL, cerr)
		}
		p.pool.Set(key, cookie, 0)
		opts.Header = moli.InjectOrReplaceCookie(opts.Header, "Cookie: "+cookie)
		opts.WaitScript = ""
		opts.WaitSelector = ""
		html2, _, err2 := moli.FetchWithCookie(bin, rawURL, opts, p.pool, key)
		if err2 == nil {
			return ParseBaidu(html2, max), nil
		}
		return search.Outcome{}, fmt.Errorf("baidu-moli challenge solved but no results: %w", err2)
	}

	return ParseBaidu(html, max), nil
}

var (
	blockRe = regexp.MustCompile(`<div[^>]*class="[^"]*\bresult\b[^"]*c-container[^"]*"`)
	h3Re    = regexp.MustCompile(`(?s)<h3[^>]*>(.*?)</h3>`)
	muRe    = regexp.MustCompile(`\bmu="([^"]+)"`)
	linkRe  = regexp.MustCompile(`(?s)<a[^>]*href="([^"]+)"`)
	stripRe = regexp.MustCompile(`(?s)<script.*?</script>|<style.*?</style>|<!--.*?-->`)
	tagRe   = regexp.MustCompile(`<[^>]+>`)
)

// ParseBaidu 解析百度 SERP HTML 为结果集。
func ParseBaidu(html string, max int) search.Outcome {
	out := []search.Result{}
	idxs := blockRe.FindAllStringIndex(html, -1)
	for k, idx := range idxs {
		end := len(html)
		if k+1 < len(idxs) {
			end = idxs[k+1][0]
		}
		block := html[idx[0]:end]
		hm := h3Re.FindStringSubmatch(block)
		if len(hm) < 2 {
			continue
		}
		title := strings.TrimSpace(search.StripTags(hm[1]))
		if title == "" {
			continue
		}
		u := ""
		if m := muRe.FindStringSubmatch(block); len(m) >= 2 {
			u = m[1]
		}
		if u == "" {
			if lm := linkRe.FindStringSubmatch(hm[1]); len(lm) >= 2 {
				u = lm[1]
			}
		}
		if u == "" || strings.HasPrefix(u, "#") || strings.Contains(u, "baidu.com") {
			// 跳过跳转壳（baidu.com/link|baidu.php|ubs.baidu.com|recommend_list 等）、推广与内部链接：
			// 真实结果的 mu 是资源站真实域名，广告/推荐才落到 baidu.com 域。
			continue
		}
		snippet := snippetAfter(block)
		out = append(out, search.MakeResult(title, u, snippet, "baidu-moli", len(out)))
		if len(out) >= max {
			break
		}
	}
	return search.Outcome{Results: out, Provider: "baidu-moli"}
}

// snippetAfter 取第一个结果块 h3 之后的纯文本摘要（去 script/style，截断）。
func snippetAfter(block string) string {
	i := strings.Index(block, "</h3>")
	if i < 0 {
		return ""
	}
	rest := block[i+5:]
	rest = stripRe.ReplaceAllString(rest, " ")
	rest = tagRe.ReplaceAllString(rest, " ")
	rest = strings.Join(strings.Fields(rest), " ")
	if rest == "" {
		return ""
	}
	if len(rest) > 200 {
		rest = rest[:200]
	}
	return rest
}
