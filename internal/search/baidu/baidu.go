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

	// 关键：百度 SERP 的结果块是 JS 动态插入的，默认 --wait domcontentloaded 返回太早（拿到验证码页/空页）。
	// 用 --wait-selector 等结果块出现（.result.c-container），渲染完再取，否则 ParseBaidu 恒 0 条。
	opts := moli.Opts{Wait: wait, Timeout: p.timeout, WaitSelector: ".result.c-container"}
	html, challenge, err := moli.Fetch(bin, rawURL, opts, p.pool, key)
	if err != nil {
		return search.Outcome{}, fmt.Errorf("baidu-moli: %w", err)
	}

	// 挑战页（Anubis metarefresh）：纯 HTTP 过挑战拿 cookie，写回池，再带 cookie 重取。
	// 注意：百度 SERP 自带 <meta http-equiv="refresh" content="0; url=/s?wd=...">（刷新同页搜索），
	// DetectChallenge 的 MetaRefreshRe 会把它误判为 metarefresh。那不是挑战（Anubis 挑战的 refresh
	// 指向 pass-challenge），若走挑战分支会清空 WaitSelector、退回 domcontentloaded 导致重取太早 → 恒 0 条。
	// 故 baidu 的 refresh 指向 /s?（同页搜索刷新）时不走挑战分支，直接解析原 HTML。
	if challenge != nil && challenge.Kind == "metarefresh" && !isBaiduSelfRefresh(challenge.Refresh) {
		cookie, cerr := moli.SolveMetaRefresh(rawURL, challenge.Refresh, opts.Proxy, opts.CACert, search.DefaultUA, p.timeout)
		if cerr != nil {
			return search.Outcome{}, fmt.Errorf("baidu-moli challenge(%s): %w", rawURL, cerr)
		}
		p.pool.Set(key, cookie, 0)
		opts.Header = moli.InjectOrReplaceCookie(opts.Header, "Cookie: "+cookie)
		opts.WaitScript = ""
		opts.WaitSelector = ""
		html2, _, err2 := moli.Fetch(bin, rawURL, opts, p.pool, key)
		if err2 == nil {
			return ParseBaidu(html2, max), nil
		}
		return search.Outcome{}, fmt.Errorf("baidu-moli challenge solved but no results: %w", err2)
	}

	return ParseBaidu(html, max), nil
}

var (
	blockRe = regexp.MustCompile(`<div[^>]*class="([^"]*\bresult[^"]*)"[^>]*>`)
	h3Re    = regexp.MustCompile(`(?s)<h3[^>]*>(.*?)</h3>`)
	muRe    = regexp.MustCompile(`\bmu="([^"]+)"`)
	linkRe  = regexp.MustCompile(`(?s)<a[^>]*href="([^"]+)"`)
	stripRe = regexp.MustCompile(`(?s)<script.*?</script>|<style.*?</style>|<!--.*?-->`)
	tagRe   = regexp.MustCompile(`<[^>]+>`)
)

// adRe 判定一个 result 块是否为百度推广/广告：
// - class 属性包含 ad（如 result c-container ad）
// - 块内含 ec_ad / ad_wrapper / data-isad 等百度广告标记
// - 块内含 "推广"/"广告" 显式广告标识文字
var adRe = regexp.MustCompile(`(?i)\bad\b|ec_ad|ad_wrapper|data-isad|推广|广告`)

// isBaiduAd 判定 result 块是否为百度推广/广告结果。
func isBaiduAd(block string) bool {
	return adRe.MatchString(block)
}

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

		// 跳过百度推广/广告块（class 含 ad / ec_ad / ad_wrapper / data-isad / 推广 / 广告等标记）
		if isBaiduAd(block) {
			continue
		}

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
		if u == "" || strings.HasPrefix(u, "#") || isBaiduShell(u) {
			// 跳过跳转壳/推广/内部页（baidu.com/link|baidu.php|ubs.baidu.com|nourl.ubs|recommend_list|passport/wappass）。
			// 注意：不能按 "baidu.com" 子串过滤——baike/zhidao/wenku.baidu.com 是真实内容页，
			// 真实结果的 mu 是资源站真实域名（含百度百科等自家内容站），只有跳转壳/广告才命中 shell 特征。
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

// isBaiduShell 判定 mu/href 是否为百度的跳转壳/推广/内部页（应跳过），而非真实内容页。
// 精确匹配 shell 特征，避免按 "baidu.com" 子串误杀 baike/zhidao/wenku 等真实内容站。
func isBaiduShell(u string) bool {
	for _, s := range []string{
		"baidu.com/link", "baidu.php", "ubs.baidu.com", "nourl.ubs",
		"recommend_list", "passport.baidu.com", "wappass.baidu.com",
		"seapi.baidu.com", "top.baidu.com",
		// 广告/推广/商业域
		"ads.baidu.com", "cpro.baidu.com", "pos.baidu.com", "e.baidu.com",
	} {
		if strings.Contains(u, s) {
			return true
		}
	}
	return false
}

// isBaiduSelfRefresh 判定 refresh 目标是否为百度搜索页同页刷新（/s?wd=...），而非挑战跳转。
// 百度 SERP 自带 <meta refresh url=/s?...>（刷新当前搜索），不是 Anubis 挑战（refresh 指向 pass-challenge）。
func isBaiduSelfRefresh(refresh string) bool {
	return strings.Contains(refresh, "/s?") || strings.Contains(refresh, "baidu.com/s?")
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
