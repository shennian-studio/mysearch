package search

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// DefaultUA 浏览器 UA（mycast httptool 同款）
const DefaultUA = "Mozilla/5.0 (Linux; Android 13; SM-S9180) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0 Mobile Safari/537.36"

// ipv4Dialer 强制 IPv4（很多环境 IPv6 出口不通，DDG/Google 会超时）
var ipv4Dialer = &net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}

// dialer 按实例配置的 IP 家族拨号：
//
//	""      —— 默认强制 IPv4（沿用原行为：IPv6 出口常不通）
//	"ipv4"  —— 强制 IPv4
//	"ipv6"  —— 强制 IPv6
//	"any"   —— 不限制（交给系统解析）
func dialerFor(ipFamily string) *net.Dialer {
	d := &net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}
	switch strings.ToLower(strings.TrimSpace(ipFamily)) {
	case "ipv6":
		return d
	case "any":
		return d
	default: // "" / ipv4
		return ipv4Dialer
	}
}

func dialIPv4(ctx context.Context, network, addr string) (net.Conn, error) {
	return ipv4Dialer.DialContext(ctx, "tcp4", addr)
}

// newHTTPClient 构造 HTTP 客户端。
// 直连：复用 httptool 的 Chrome Android TLS 指纹（anti-bot 关键）。
// 有出口代理：用标准 transport + Proxy（代理改变了出口 IP，TLS 指纹权重下降，
// 优先保证代理真的生效；需要指纹+代理同时用时可后续接入 impersonate+proxy）。
func NewHTTPClient(ctx Ctx) (*http.Client, error) {
	if ctx.Egress.Proxy != "" {
		pu, err := url.Parse(ctx.Egress.Proxy)
		if err != nil {
			return nil, fmt.Errorf("bad proxy: %w", err)
		}
		return &http.Client{
			Timeout: time.Duration(ctx.TimeoutMs) * time.Millisecond,
			Transport: &http.Transport{
				Proxy:                 http.ProxyURL(pu),
				DialContext:           dialIPv4,
				TLSHandshakeTimeout:   15 * time.Second,
				ResponseHeaderTimeout: 20 * time.Second,
				MaxIdleConns:          50,
			},
		}, nil
	}
	// 直连：标准 transport + 强制 IPv4。impersonate 指纹虽强但走 IPv6 会超时；
	// 真正需要 TLS 指纹伪装的源（如 Google）可后续单独接入。
	return &http.Client{
		Timeout: time.Duration(ctx.TimeoutMs) * time.Millisecond,
		Transport: &http.Transport{
			DialContext: func(c context.Context, network, addr string) (net.Conn, error) {
				return dialerFor(ctx.Egress.IPFamily).DialContext(c, network, addr)
			},
			TLSHandshakeTimeout:   15 * time.Second,
			ResponseHeaderTimeout: 20 * time.Second,
			MaxIdleConns:          50,
		},
	}, nil
}

// NewPlainHTTPClient 构造标准 HTTP 客户端（不用 impersonate 指纹）。
// 某些站（如 cn.bing.com）对 Chrome Android 指纹反而返回反爬页，标准客户端更稳。
func NewPlainHTTPClient(ctx Ctx) (*http.Client, error) {
	if ctx.Egress.Proxy != "" {
		pu, err := url.Parse(ctx.Egress.Proxy)
		if err != nil {
			return nil, err
		}
		return &http.Client{
			Timeout:   time.Duration(ctx.TimeoutMs) * time.Millisecond,
			Transport: &http.Transport{Proxy: http.ProxyURL(pu)},
		}, nil
	}
	return &http.Client{Timeout: time.Duration(ctx.TimeoutMs) * time.Millisecond}, nil
}

// FetchHTML GET HTML，对 4xx 不返回错误（保留正文），供 HTML 回退解析用。
// 参考 searxng 的 fetchHTML：很多实例禁用 format=json 返回 403/429，
// 但正文里仍有可解析的结果块，不应因状态码丢弃。
func FetchHTML(hc *http.Client, ctx Ctx, rawURL, referer string) (string, error) {
	req, err := http.NewRequestWithContext(ctx.Ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", DefaultUA)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
	resp, err := hc.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	return string(b), err
}

// FetchText GET 文本（对 >=300 返回错误，适合 JSON/API 通道）。
func FetchText(hc *http.Client, ctx Ctx, rawURL, referer string) (string, error) {
	req, err := http.NewRequestWithContext(ctx.Ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", DefaultUA)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/json;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
	resp, err := hc.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	return string(b), err
}

// FetchJSON 通用 JSON 请求
func FetchJSON(hc *http.Client, ctx Ctx, rawURL, method, authHeader, authValue string, body io.Reader, headers map[string]string) ([]byte, int, error) {
	if method == "" {
		method = http.MethodPost
	}
	req, err := http.NewRequestWithContext(ctx.Ctx, method, rawURL, body)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if authHeader != "" && authValue != "" {
		req.Header.Set(authHeader, authValue)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	return b, resp.StatusCode, err
}

// FetchForm POST 表单（用于 DDG 取 vqd）
func FetchForm(hc *http.Client, ctx Ctx, rawURL string, form url.Values) (string, error) {
	req, err := http.NewRequestWithContext(ctx.Ctx, http.MethodPost, rawURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", DefaultUA)
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")
	resp, err := hc.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	return string(b), err
}
