// Package moli 提供 moli 无头浏览器 CLI 的调用封装。
//
// challenge.go 统一挑战页检测逻辑（参考 searxng 按 engine 缓存 session/cookie 的模式，
// 见 searx/engines/tiger.py CACHE.get/set("session")）：
//   - DetectChallenge：识别 Anubis metarefresh / PoW / captcha 挑战
//   - ResolveURL：相对 URL 绝对化
//
// 供所有 moli 源（searxng-moli 等）复用，避免各自重复实现。
package moli

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ChallengeInfo 从挑战页解析出的信息
type ChallengeInfo struct {
	Kind    string // metarefresh | pow | captcha | none
	Refresh string // metarefresh 的目标 URL（绝对化后）
	WaitSec int    // metarefresh 的等待秒数
}

// MetaRefreshRe 匹配 <meta http-equiv="refresh" content="2; url=...">
var MetaRefreshRe = regexp.MustCompile(`(?i)<meta[^>]+http-equiv=["']?refresh["']?[^>]*content=["']?\s*(\d*)\s*;?\s*url=["']?([^"'\s>]+)`)

// DetectChallenge 识别 Anubis 挑战类型并提取 metarefresh 目标。
//
// 分型：
//   - metarefresh：纯 HTTP 可解（等 N 秒跳 pass-challenge，拿到 cookie）
//   - pow / fast / slow：需要浏览器算哈希，交给 moli 渲染
//   - captcha：人工
func DetectChallenge(html string, baseURL string) ChallengeInfo {
	l := strings.ToLower(html)
	ci := ChallengeInfo{Kind: "none"}
	if m := MetaRefreshRe.FindStringSubmatch(html); len(m) >= 3 {
		ci.Kind = "metarefresh"
		ci.WaitSec = 1
		if n, err := strconv.Atoi(strings.TrimSpace(m[1])); err == nil && n > 0 {
			ci.WaitSec = n
		}
		ci.Refresh = ResolveURL(baseURL, strings.TrimSpace(m[2]))
		return ci
	}
	switch {
	case strings.Contains(l, "working on the proof"), strings.Contains(l, "hashes checked"):
		ci.Kind = "pow"
	case strings.Contains(l, "captcha"), strings.Contains(l, "just a moment"):
		ci.Kind = "captcha"
	}
	return ci
}

// HostOf 提取 URL 的 host（用于构造 cookie 池 key）。
func HostOf(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	return u.Host
}

// OriginOf 提取 URL 的 origin（scheme://host），用于按站点清 cookie。
func OriginOf(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

// captchaStrongMarkers 反爬验证码页的强特征（各站点的唯一标记，命中即判定）。
//
// 不使用裸 "captcha" 关键词：正常结果页里也可能出现 captcha 字样（如登录框、
// 文章正文），会误判。下面的标记只在对应站点的验证页上出现。
var captchaStrongMarkers = []string{
	"sourceverifycode",    // 搜狗反爬：SourceVerifyCode
	"id=\"seccodeinput\"", // 搜狗验证页：验证码输入框
	"此验证码用于确认",            // 搜狗验证页文案
	"anticaptcha/anti-",   // 搜狗验证页静态资源路径
	"/antispider",         // 搜狗反爬跳转目标
	"_cf_chl_jschl_tk__=", // Cloudflare challenge（覆盖 __cf_chl_jschl_tk__= 写法）
	"cf-browser-verification",
	"/cdn-cgi/challenge-platform/",
	"x5secdata",              // 神马 x5 滑块
	"\"action\":\"captcha\"", // 神马 punish 页 window._config_
	"访问异常页面",                 // 360 反爬：同 IP 频繁访问 → 要验证码
	"请输入验证码以便正常访问",           // 360 反爬文案
}

// captchaWeakMarkers 弱特征：单个不足以判定（正常页面也可能提到），
// 需要与其它弱特征同时出现才判定。
var captchaWeakMarkers = []string{
	"滑动验证", "拖动滑块", "向右滑动", "verify you are human",
	"checking your browser", "just a moment", "安全验证",
}

// IsCaptchaPage 判断 HTML 是否为反爬验证码/验证页。
//
// 用于 CDP 常驻会话：某个引擎的 cookie 被标记后，服务端会持续返回验证页；
// 此时应重置该域 cookie 后重试，而不是反复空转抓取。
func IsCaptchaPage(html string) bool {
	if html == "" {
		return false
	}
	l := strings.ToLower(html)
	for _, m := range captchaStrongMarkers {
		if strings.Contains(l, m) {
			return true
		}
	}
	weak := 0
	for _, m := range captchaWeakMarkers {
		if strings.Contains(l, m) {
			weak++
			if weak >= 2 {
				return true
			}
		}
	}
	return false
}

// ResolveURL 把相对 URL 绝对化（相对 base 的 host）
func ResolveURL(base, ref string) string {
	if ref == "" {
		return ""
	}
	if strings.HasPrefix(ref, "http://") || strings.HasPrefix(ref, "https://") {
		return ref
	}
	b, err := url.Parse(base)
	if err != nil {
		return ref
	}
	r, err := url.Parse(ref)
	if err != nil {
		return ref
	}
	return b.ResolveReference(r).String()
}

// caPool 读本地 CA 文件（moli/echproxy 场景）；读不到返回 nil（用系统根）
func caPool(caFile string) *tls.Config {
	if caFile == "" {
		return nil
	}
	pem, err := os.ReadFile(caFile)
	if err != nil {
		return nil
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pem) {
		return nil
	}
	return &tls.Config{RootCAs: pool}
}

// SolveMetaRefresh 用纯 HTTP 过 Anubis metarefresh 挑战，返回 Cookie 头值。
//
// 分工：HTTP 解 metarefresh（纯 HTTP 可解），浏览器（moli）带 cookie 取结果。
// User-Agent 由调用方传入（避免 moli 包依赖 search 包造成循环引入）。
func SolveMetaRefresh(baseURL, refreshURL, proxy, caFile, userAgent string, timeout time.Duration) (string, error) {
	jar, _ := cookiejar.New(nil)
	client := &http.Client{
		Timeout: timeout,
		Jar:     jar,
		Transport: &http.Transport{
			Proxy: func(req *http.Request) (*url.URL, error) {
				if proxy == "" {
					return nil, nil
				}
				return url.Parse(proxy)
			},
			TLSClientConfig: caPool(caFile),
		},
	}

	// 1) 请求挑战页，拿 Set-Cookie
	req, err := http.NewRequest("GET", baseURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 512<<10))
	resp.Body.Close()

	// 2) 解析 metarefresh 目标（使用 moli 包统一的检测）
	ci := DetectChallenge(string(body), baseURL)
	if ci.Kind != "metarefresh" || ci.Refresh == "" {
		return "", fmt.Errorf("not a metarefresh challenge")
	}
	if ci.WaitSec > 0 {
		time.Sleep(time.Duration(ci.WaitSec) * time.Second)
	}

	// 3) 请求 pass-challenge，拿 cookie（jar 自动收集 Set-Cookie）
	req2, err := http.NewRequest("GET", ci.Refresh, nil)
	if err != nil {
		return "", err
	}
	req2.Header.Set("User-Agent", userAgent)
	req2.Header.Set("Referer", baseURL)
	resp2, err := client.Do(req2)
	if err != nil {
		return "", err
	}
	io.Copy(io.Discard, io.LimitReader(resp2.Body, 256<<10))
	resp2.Body.Close()

	// 4) 组装 Cookie 头（挑战页与 pass-challenge 的都带上）
	var parts []string
	seen := map[string]bool{}
	for _, u := range []*url.URL{req2.URL, req.URL} {
		for _, c := range jar.Cookies(u) {
			if seen[c.Name] {
				continue
			}
			seen[c.Name] = true
			parts = append(parts, c.Name+"="+c.Value)
		}
	}
	if len(parts) == 0 {
		return "", fmt.Errorf("challenge solved but no cookie returned")
	}
	return strings.Join(parts, "; "), nil
}
