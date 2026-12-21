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

// baseDialer 拨号器基座；sourceIP 非空时绑定为该本机源地址。
func baseDialer(sourceIP string) *net.Dialer {
	d := &net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}
	if s := strings.TrimSpace(sourceIP); s != "" {
		if ip := net.ParseIP(s); ip != nil {
			d.LocalAddr = &net.TCPAddr{IP: ip}
		}
	}
	return d
}

// forcedNetwork 把 http.Transport 传来的 "tcp" 映射为真正强制的地址族。
// 关键：只返回裸 net.Dialer 而不改 network 是无效的——"tcp" 会交给系统
// 做 Happy Eyeballs，配了 ipv4 也可能走 IPv6（此前 ipFamily 形同虚设）。
func forcedNetwork(ipFamily, sourceIP string) string {
	switch strings.ToLower(strings.TrimSpace(ipFamily)) {
	case "ipv6":
		return "tcp6"
	case "any":
		return "tcp"
	case "ipv4":
		return "tcp4"
	}
	// 未指定：绑了 IPv6 源地址则必须 tcp6，否则默认 tcp4
	// （沿用原行为：很多环境 IPv6 出口不通，DDG/Google 会超时）
	if ip := net.ParseIP(strings.TrimSpace(sourceIP)); ip != nil && ip.To4() == nil {
		return "tcp6"
	}
	return "tcp4"
}

// dialFuncFor 按出口参数返回拨号函数：强制地址族 + 可选源地址绑定。
func dialFuncFor(e Egress) func(context.Context, string, string) (net.Conn, error) {
	d := baseDialer(e.SourceIP)
	network := forcedNetwork(e.IPFamily, e.SourceIP)
	return func(ctx context.Context, _, addr string) (net.Conn, error) {
		return d.DialContext(ctx, network, addr)
	}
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
		// 代理路径：这里拨的是代理本身（通常在本机/局域网），
		// 仍尊重 sourceIP，便于给代理链路也绑定源地址。
		return &http.Client{
			Timeout: time.Duration(ctx.TimeoutMs) * time.Millisecond,
			Transport: &http.Transport{
				Proxy:                 http.ProxyURL(pu),
				DialContext:           dialFuncFor(ctx.Egress),
				TLSHandshakeTimeout:   15 * time.Second,
				ResponseHeaderTimeout: 20 * time.Second,
				MaxIdleConns:          50,
			},
		}, nil
	}
	// 直连：按实例 egress 强制地址族（tcp4/tcp6），可绑定本机源地址。
	// impersonate 指纹虽强但走 IPv6 常超时，需要 TLS 指纹伪装的源后续单独接入。
	return &http.Client{
		Timeout: time.Duration(ctx.TimeoutMs) * time.Millisecond,
		Transport: &http.Transport{
			DialContext:           dialFuncFor(ctx.Egress),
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
			Transport: &http.Transport{Proxy: http.ProxyURL(pu), DialContext: dialFuncFor(ctx.Egress)},
		}, nil
	}
	return &http.Client{
		Timeout:   time.Duration(ctx.TimeoutMs) * time.Millisecond,
		Transport: &http.Transport{DialContext: dialFuncFor(ctx.Egress)},
	}, nil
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
