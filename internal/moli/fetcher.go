// Package moli 提供 moli 无头浏览器 CLI 的调用封装。
//
// fetcher.go 统一 moli 抓取入口（参考 searxng 按 engine 缓存 session/cookie 的模式，
// 见 searx/engines/tiger.py CACHE.get/set("session")）：
//
//   - FetchWithCookie：抓前从 CookiePool 取 key 对应的 cookie 注入 Header；
//     检测到挑战页时返回 ChallengeInfo，由调用方解挑战后写回池并重取。
//   - moli 是一次性 CLI 进程不保留 cookie，故在 Go 侧按 key（域名+出口模式）
//     维护内存 cookie 池，避免每次搜索都重新 HTTP 过挑战拿 cookie。
package moli

import (
	"fmt"
	"strings"
	"time"

	"mysearch/internal/config"
)

// ModeFromExtra 从实例 extra 读 moli_mode（实例级细颗粒度覆盖，按实例配）。
// 返回 "cli" / "cdp"（规范化），空串=跟全局（用 config.Moli.Mode）。
// 非法值回退空串（跟全局）。
func ModeFromExtra(extra map[string]string) string {
	if extra == nil {
		return ""
	}
	switch strings.TrimSpace(extra["moli_mode"]) {
	case "cli", "cdp":
		return strings.TrimSpace(extra["moli_mode"])
	default:
		return ""
	}
}

// shouldUseCDP 决定抓取走 CDP 常驻浏览器还是 CLI 一次性进程。
// 纯配置驱动（无自动判断）：
//   - globalMode=cdp → CDP 常驻浏览器；globalMode=cli（或空）→ CLI 一次性进程。
//   - o.Mode 显式 cli/cdp 覆盖全局（实例级 extra.moli_mode，细颗粒度按实例配）。
//
// 不自动根据代理判断：CDP 浏览器不支持 --proxy-server，走代理的实例需
// 显式配 moli_mode=cli（实例级配置），由用户决定，不做隐式分流。
func shouldUseCDP(globalMode, mode string) bool {
	useCDP := globalMode == "cdp"
	switch mode {
	case "cli":
		useCDP = false
	case "cdp":
		useCDP = true
	}
	return useCDP
}

// Fetch 统一入口：mode=cdp 用 CDPFetch（serve 会话，cookie 复用 + 渲染稳）；
// 否则 FetchWithCookie（CLI 一次性进程）。
//
// 走哪个通道由配置决定（shouldUseCDP）：全局 moli.mode + 实例级 extra.moli_mode 覆盖。
//
// CDP 模式下遇到反爬验证码页会自动清该域 cookie 重试（见 cdpFetchWithRecovery）；
// 自愈仍失败则返回 ErrCaptcha。CLI 路径若抓到验证码页（challenge=captcha 或
// HTML 命中验证码特征）也统一转 ErrCaptcha——上层无需再解析出空结果，
// 直接按验证码级熔断隔离该引擎（参考 searxng SearxEngineCaptchaException）。
// FetchFn 可替换的抓取函数（默认 = Fetch）。
// 各 provider 的 Search 经它抓 HTML；测试注入 fake 避免真实 moli/CDP/网络。
var FetchFn = Fetch

// 内部通道注入点（测试可替换，避免真实 exec/CDP）：
//   - cdpFetchFn  = Fetch 的 CDP 分支
//   - cliFetchFn  = Fetch 的 CLI 分支（= FetchWithCookie）
//   - fetchHTMLFn = FetchWithCookie 的实际抓取（= FetchHTMLOpts）
var (
	cdpFetchFn  = cdpFetchWithRecovery
	cliFetchFn  = FetchWithCookie
	fetchHTMLFn = FetchHTMLOpts
)

// CDP 自愈通道注入点（测试可替换，避免真实 CDP WebSocket）：
//   - cdpFetchFnRaw   = 单次 CDP 抓取
//   - clearCookiesFn  = 按域清 cookie
//   - clearAllCookies = 全清 cookie
var (
	cdpFetchFnRaw     = CDPFetch
	clearCookiesFn    = ClearCookiesForOrigin
	clearAllCookiesFn = ClearAllCookies
)

func Fetch(bin, rawURL string, o Opts, pool *CookiePool, key string) (string, *ChallengeInfo, error) {
	globalMode := ""
	if cfg := config.Get(); cfg != nil {
		globalMode = cfg.Moli.Mode
	}
	if shouldUseCDP(globalMode, o.Mode) {
		return cdpFetchFn(config.Get().Moli.URL, rawURL, o)
	}
	html, challenge, err := cliFetchFn(bin, rawURL, o, pool, key)
	if err == nil {
		if challenge != nil && challenge.Kind == "captcha" {
			return html, nil, ErrCaptcha
		}
		if challenge == nil && IsCaptchaPage(html) {
			return html, nil, ErrCaptcha
		}
	}
	return html, challenge, err
}

// cdpFetchWithRecovery 在常驻浏览器会话里抓取，遇到验证码页时自愈重试。
//
// 自愈顺序（借鉴 searxng：每引擎独立 cookie 会话 + 验证码即熔断，不死磕）：
//  1. 命中验证码 → 清该域 cookie（不牵连其他引擎）→ 重试一次；
//  2. 仍是验证码 → 全清 cookie → 再重试一次；
//  3. 仍失败 → 返回 ErrCaptcha，由网关按验证码级冷却隔离该引擎。
//
// 每步最多一次重试，请求数可控。
func cdpFetchWithRecovery(serveURL, rawURL string, o Opts) (string, *ChallengeInfo, error) {
	html, err := cdpFetchFnRaw(serveURL, rawURL, o)
	if err != nil {
		return "", nil, err
	}
	if !IsCaptchaPage(html) {
		return html, nil, nil
	}

	// 第 1 步：按域清 cookie
	if cerr := clearCookiesFn(serveURL, OriginOf(rawURL)); cerr == nil {
		if html2, err2 := cdpFetchFnRaw(serveURL, rawURL, o); err2 == nil {
			html = html2
			if !IsCaptchaPage(html) {
				return html, nil, nil
			}
		}
	}

	// 第 2 步：全清 cookie 再试一次
	if cerr := clearAllCookiesFn(serveURL); cerr == nil {
		if html2, err2 := cdpFetchFnRaw(serveURL, rawURL, o); err2 == nil {
			html = html2
			if !IsCaptchaPage(html) {
				return html, nil, nil
			}
		}
	}

	// 自愈失败：按验证码级错误上报（searxng 语义：验证码 → 熔断而非反复重试）。
	// html 保留为最后的验证码页，调用方无需再解析出结果。
	return html, nil, ErrCaptcha
}

// FetchWithCookie 用 moli CLI 抓取 rawURL，并自动注入 cookie 池中的 cookie。
//
// 参数：
//   - bin：moli 二进制路径，空则用 "moli"（走 PATH）
//   - rawURL：待抓取的 URL
//   - o：moli 可选参数（Header 中若已有 Cookie，会被池中的 cookie 覆盖）
//   - pool：cookie 池，nil 则不注入/不写回
//   - key：cookie 池的 key，建议格式为 "域名:出口模式"（如 "priv.au:ech"）
//
// 返回：
//   - html：moli 渲染后的 HTML（若检测到挑战，为挑战页 HTML）
//   - challenge：若检测到挑战（非 "none"），非 nil；调用方应解挑战、写回池、重取
//   - err：moli 进程执行错误（超时、非零退出等）
func FetchWithCookie(bin, rawURL string, o Opts, pool *CookiePool, key string) (html string, challenge *ChallengeInfo, err error) {
	if strings.TrimSpace(bin) == "" {
		bin = "moli"
	}

	// 1. 从池取 cookie，注入 Header（覆盖已有同名 Cookie）
	if pool != nil {
		if cookie, ok := pool.Get(key); ok && cookie != "" {
			o.Header = InjectOrReplaceCookie(o.Header, cookie)
		}
	}

	// 2. 抓取
	html, err = fetchHTMLFn(bin, rawURL, o)
	if err != nil {
		return "", nil, err
	}

	// 3. 检测挑战
	ci := DetectChallenge(html, rawURL)
	if ci.Kind != "none" {
		return html, &ci, nil
	}
	return html, nil, nil
}

// InjectOrReplaceCookie 在 header 列表中注入或替换 Cookie 项。
func InjectOrReplaceCookie(headers []string, cookie string) []string {
	for i, h := range headers {
		if strings.HasPrefix(h, "Cookie:") {
			headers[i] = "Cookie: " + cookie
			return headers
		}
	}
	return append(headers, "Cookie: "+cookie)
}

// SolveAndRefetch 是调用方在检测到挑战后的标准流程辅助：
//
//  1. 调用 challengeSolver 获取新 cookie
//  2. 将新 cookie 写入 pool（key 不变，TTL 由 solver 方传入）
//  3. 带新 cookie 重新抓取 rawURL
//
// solver 返回的 cookie 字符串；ttl 为 cookie 缓存过期时间（<=0 表示不过期）。
// 若 pool 为 nil，则仅执行第 3 步重取（不写池）。
func SolveAndRefetch(bin, rawURL string, o Opts, pool *CookiePool, key string, ttl time.Duration,
	challengeSolver func() (string, error)) (html string, err error) {
	cookie, err := challengeSolver()
	if err != nil {
		return "", fmt.Errorf("challenge solver: %w", err)
	}
	if pool != nil {
		pool.Set(key, cookie, ttl)
	}
	o.Header = InjectOrReplaceCookie(o.Header, cookie)
	html, _, err = FetchWithCookie(bin, rawURL, o, pool, key)
	return html, err
}
