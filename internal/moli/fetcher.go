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

// Fetch 统一入口：mode=cdp 用 CDPFetch（serve 会话，cookie 复用 + 渲染稳）；
// 否则 FetchWithCookie（CLI 一次性进程）。
//
// CDP 模式下返回的 challenge 恒为 nil：serve 浏览器常驻保留 cookie，实测无验证码/挑战；
// 若 CDP 会话真遇到验证码，外层解析会得到空结果（与 CLI 挑战分支不同，CDP 不做纯 HTTP 过挑战）。
func Fetch(bin, rawURL string, o Opts, pool *CookiePool, key string) (string, *ChallengeInfo, error) {
	if cfg := config.Get(); cfg != nil && cfg.Moli.Mode == "cdp" {
		html, err := CDPFetch(cfg.Moli.URL, rawURL, o)
		return html, nil, err
	}
	return FetchWithCookie(bin, rawURL, o, pool, key)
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
	html, err = FetchHTMLOpts(bin, rawURL, o)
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
