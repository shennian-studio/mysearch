// Package searxngmoli 实现通过 Moli 无头浏览器（CLI 一次性 fetch）抓取 SearXNG HTML 结果页。
//
// 与 internal/search/searxng 的 JSON API 通道并行：同一 SearXNG 源，
// 走浏览器渲染而非 format=json 接口，适合实例禁用 JSON 或需要过 JS/PoW 挑战时。
//
// 可选经 echproxy 出口节点（--http-proxy + --ca-cert）：境外被封站（DNS 污染/SNI 阻断）
// 由节点完成 DoH 解析 + ECH 握手 + 浏览器指纹，moli 只负责跑 JS/PoW。
// 见 docs/ECH-出口节点-moli方案.md。
package searxngmoli

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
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

	"mysearch/internal/moli"
	"mysearch/internal/search"
	"mysearch/internal/search/searxng"
)

// challengeInfo 从挑战页解析出的信息
type challengeInfo struct {
	kind    string // metarefresh | pow | captcha | none
	refresh string // metarefresh 的目标 URL（绝对化后）
	waitSec int    // metarefresh 的等待秒数
}

// metaRefreshRe 匹配 <meta http-equiv="refresh" content="2; url=...">
var metaRefreshRe = regexp.MustCompile(`(?i)<meta[^>]+http-equiv=["']?refresh["']?[^>]*content=["']?\s*(\d*)\s*;?\s*url=["']?([^"'\s>]+)`)

// detectChallenge 识别 Anubis 挑战类型并提取 metarefresh 目标。
//
// 分型（见 docs/moli与ECH指纹体系沉淀.md）：
//   - metarefresh：纯 HTTP 可解（等 N 秒跳 pass-challenge，拿到 cookie）
//   - pow / fast / slow：需要浏览器算哈希，交给 moli 渲染
//   - captcha：人工
func detectChallenge(html string, baseURL string) challengeInfo {
	l := strings.ToLower(html)
	ci := challengeInfo{kind: "none"}
	if m := metaRefreshRe.FindStringSubmatch(html); len(m) >= 3 {
		ci.kind = "metarefresh"
		ci.waitSec = 1
		if n, err := strconv.Atoi(strings.TrimSpace(m[1])); err == nil && n > 0 {
			ci.waitSec = n
		}
		ci.refresh = resolveURL(baseURL, strings.TrimSpace(m[2]))
		return ci
	}
	switch {
	case strings.Contains(l, "working on the proof"), strings.Contains(l, "hashes checked"):
		ci.kind = "pow"
	case strings.Contains(l, "captcha"), strings.Contains(l, "just a moment"):
		ci.kind = "captcha"
	}
	return ci
}

// resolveURL 把相对 URL 绝对化（相对 base 的 host）
func resolveURL(base, ref string) string {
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

// solveMetaRefresh 用纯 HTTP 过 Anubis metarefresh 挑战，返回 Cookie 头值。
//
// 为什么用 HTTP 而不是浏览器：metarefresh 是纯 HTTP 可解的挑战；
// 而浏览器（moli）是一次性进程不保留 cookie，所以正确的分工是
// "HTTP 过挑战拿 cookie → 浏览器带 cookie 取结果"。
func solveMetaRefresh(baseURL, targetURL string, proxy string, caFile string, timeout time.Duration) (string, error) {
	client := &http.Client{
		Timeout: timeout,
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
	jar, _ := cookiejar.New(nil)

	// 1) 请求挑战页，拿 Set-Cookie
	req, err := http.NewRequest("GET", baseURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", search.DefaultUA)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 512<<10))
	resp.Body.Close()

	// 2) 解析 metarefresh 目标
	ci := detectChallenge(string(body), baseURL)
	if ci.kind != "metarefresh" || ci.refresh == "" {
		return "", fmt.Errorf("not a metarefresh challenge")
	}
	if ci.waitSec > 0 {
		time.Sleep(time.Duration(ci.waitSec) * time.Second)
	}

	// 3) 请求 pass-challenge，拿 cookie（jar 自动收集 Set-Cookie）
	req2, err := http.NewRequest("GET", ci.refresh, nil)
	if err != nil {
		return "", err
	}
	req2.Header.Set("User-Agent", search.DefaultUA)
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

type Provider struct {
	bin     string
	wait    time.Duration
	timeout time.Duration
	// egress 出口映射：mode -> 代理地址（如 mihomo: "http://192.168.31.213:10020"）。
	// 来自实例 extra.egress（JSON）。ech 模式走 echproxy（DoH+ECH），mihomo 模式走代理节点。
	egress map[string]string
}

func New() *Provider {
	return &Provider{
		bin:     "moli",
		wait:    15 * time.Second,
		timeout: 90 * time.Second,
		egress:  map[string]string{},
	}
}

// NewWithEgress 构造带出口映射的 provider
func NewWithEgress(egressJSON string) *Provider {
	p := New()
	p.egress = parseEgress(egressJSON)
	return p
}

// parseEgress 解析 extra.egress（JSON 字符串）
func parseEgress(s string) map[string]string {
	out := map[string]string{}
	s = strings.TrimSpace(s)
	if s == "" {
		return out
	}
	if json.Unmarshal([]byte(s), &out) != nil {
		return map[string]string{}
	}
	return out
}

func (p *Provider) ID() string    { return "searxng-moli" }
func (p *Provider) Label() string { return "SearXNG (Moli)" }
func (p *Provider) NoAuth() bool  { return true }

var (
	// SearXNG simple 主题的结果块：<article class="result ...">
	articleRe = regexp.MustCompile(`(?s)<article[^>]*class="[^"]*\bresult\b[^"]*"[^>]*>(.*?)</article>`)
	h3Re      = regexp.MustCompile(`(?s)<h3[^>]*>(.*?)</h3>`)
	hrefRe    = regexp.MustCompile(`<a[^>]+href="([^"]+)"`)
	// 引擎徽章（可选）：<a class="engine" ...>engine</a> 等
	engineRe = regexp.MustCompile(`(?s)class="[^"]*\bengine\b[^"]*"[^>]*>(.*?)</`)
)

// Search 通过 moli 抓取指定实例的 HTML 结果页并解析。
// 实例列表为 extra.instances（逗号分隔），依次尝试，首个有结果的返回。
// extra 键：moli_bin / moli_wait_ms / ech_proxy（出口节点）/ ech_ca（本地 CA 路径）。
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
	proxy := ctx.Extra["ech_proxy"]
	caCert := ctx.Extra["ech_ca"]

	// 实例池：手填覆盖 > 聚合表（按每站标注的访问方式选出口）
	infos := searxng.Registry(ctx)
	if raw := strings.TrimSpace(ctx.Extra["instances"]); raw != "" {
		infos = nil
		for _, u := range strings.Split(raw, ",") {
			u = strings.TrimSpace(strings.TrimRight(u, "/"))
			if u != "" {
				infos = append(infos, searxng.InstanceInfo{URL: u, Mode: "ech"})
			}
		}
	}
	if len(infos) == 0 {
		infos = []searxng.InstanceInfo{{URL: "https://priv.au", Mode: "ech"}}
	}

	// PoW 站（priv.au）需要等 JS 算完才出结果：优先 wait-script；
	// 无 PoW 的普通站 wait-script 等不到条件会超时，故回退到 selector/networkidle 第二试。
	opts := moli.Opts{
		Wait:         wait,
		Timeout:      p.timeout,
		Proxy:        proxy,
		CACert:       caCert,
		WaitScript:   "document.querySelectorAll('article.result, #main_results article, #urls .result').length > 0",
		WaitSelector: "",
	}

	var lastErr error
	for _, info := range infos {
		if info.IsBlocked() {
			continue // 嗅探器标注为不可用（如 Anubis PoW 站）
		}
		inst := info.URL
		opts.Proxy = proxy
		switch info.Mode {
		case "mihomo":
			if v := p.egress["mihomo"]; v != "" {
				opts.Proxy = v
				opts.CACert = "" // 走 mihomo 时不需要本地 CA
			}
		case "ech":
			opts.Proxy = proxy
			opts.CACert = caCert
		case "direct":
			opts.Proxy = ""
			opts.CACert = ""
		}
		params := url.Values{"q": {query}}
		rawURL := strings.TrimRight(inst, "/") + "/search?" + params.Encode()

		html, err := moli.FetchHTMLOpts(bin, rawURL, opts)
		if err != nil {
			lastErr = err
			continue
		}
		out := parseSearXNG(html, max)
		if len(out.Results) > 0 {
			out.Provider = "searxng-moli@" + inst
			return out, nil
		}

		// 挑战页（Anubis metarefresh）：纯 HTTP 过挑战拿 cookie，再带 cookie 用浏览器取结果。
		// 分工：HTTP 解 metarefresh（可解），浏览器解 PoW（需算哈希）。
		if ci := detectChallenge(html, rawURL); ci.kind == "metarefresh" {
			cookie, cerr := solveMetaRefresh(rawURL, ci.refresh, opts.Proxy, opts.CACert, p.timeout)
			if cerr != nil {
				lastErr = fmt.Errorf("challenge(%s): %w", inst, cerr)
				continue
			}
			opts3 := opts
			opts3.Header = []string{"Cookie: " + cookie}
			opts3.WaitScript = ""
			opts3.WaitSelector = "article.result"
			html3, err3 := moli.FetchHTMLOpts(bin, rawURL, opts3)
			if err3 == nil {
				if out3 := parseSearXNG(html3, max); len(out3.Results) > 0 {
					out3.Provider = "searxng-moli@" + inst
					return out3, nil
				}
			}
			lastErr = fmt.Errorf("challenge solved but no results from %s", inst)
			continue
		}
		// PoW 未跑完或结果为空：换普通等待重试一次（无脚本等待）
		opts2 := opts
		opts2.WaitScript = ""
		opts2.WaitSelector = "article.result"
		html2, err2 := moli.FetchHTMLOpts(bin, rawURL, opts2)
		if err2 != nil {
			lastErr = err2
			continue
		}
		out2 := parseSearXNG(html2, max)
		if len(out2.Results) > 0 {
			out2.Provider = "searxng-moli@" + inst
			return out2, nil
		}
		lastErr = fmt.Errorf("no results parsed from %s", inst)
	}
	if lastErr != nil {
		return search.Outcome{}, fmt.Errorf("searxng-moli: %w", lastErr)
	}
	return search.Outcome{}, fmt.Errorf("searxng-moli: no instance returned results")
}

func pool(override string) []string {
	if strings.TrimSpace(override) == "" {
		return nil
	}
	out := []string{}
	for _, s := range strings.Split(override, ",") {
		s = strings.TrimSpace(strings.TrimRight(s, "/"))
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func parseSearXNG(html string, max int) search.Outcome {
	out := []search.Result{}
	for _, art := range articleRe.FindAllStringSubmatch(html, -1) {
		block := art[1]
		hm := h3Re.FindStringSubmatch(block)
		if len(hm) < 2 {
			continue
		}
		t := search.StripTags(hm[1])
		u := ""
		if um := hrefRe.FindStringSubmatch(block); len(um) >= 2 {
			u = strings.ReplaceAll(um[1], "&amp;", "&")
		}
		if u == "" || t == "" || strings.HasPrefix(u, "#") {
			continue
		}
		// SearXNG 跳转链接（// 或 /search? 内链）过滤
		if strings.HasPrefix(u, "/") {
			continue
		}
		// 摘要：h3 之后的文本（去标签、截断）
		snippet := ""
		if idx := strings.Index(block, "</h3>"); idx >= 0 {
			rest := block[idx+5:]
			snippet = search.StripTags(rest)
			snippet = strings.TrimSpace(snippet)
			if len(snippet) > 200 {
				snippet = snippet[:200]
			}
		}
		res := search.MakeResult(t, u, snippet, "searxng-moli", len(out))
		if em := engineRe.FindStringSubmatch(block); len(em) >= 2 {
			res.Engine = strings.TrimSpace(search.StripTags(em[1]))
		}
		out = append(out, res)
		if len(out) >= max {
			break
		}
	}
	return search.Outcome{Results: out, Provider: "searxng-moli"}
}
