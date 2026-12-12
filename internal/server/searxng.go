package server

// SearXNG 聚合实例管理：
//   GET  /api/searxng/instances  → 聚合表（searx.space 注册表 + 每站推荐访问方式标注）
//   POST /api/searxng/test       → 单站连通性测试（按指定访问方式真探一次）
//
// 访问方式（mode）：
//   direct —— 直连（无代理）
//   mihomo —— 走实例配置的代理池出口（ProxyPool/Proxy）
//   ech    —— 走 echproxy 出口节点（DoH+ECH），配合 moli 浏览器渲染
//
// 每站推荐方式来自 knownModes（实测结论，见 docs/searxng公共实例清单.md），
// 可由嗅探器（echproxy 仓库 cmd/sniff）刷新。

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"mysearch/internal/config"
	"mysearch/internal/moli"
	"mysearch/internal/search"
	sx "mysearch/internal/search/searxng"
)

// handleSearxngInstances 返回聚合实例表（含每站推荐访问方式）
func (s *Server) handleSearxngInstances(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonResp(w, 405, map[string]any{"error": "GET required"})
		return
	}
	ctx := s.searxngCtx()
	list := sx.Registry(ctx)
	jsonResp(w, 200, map[string]any{
		"instances": list,
		"count":     len(list),
		"modes": []map[string]string{
			{"id": "direct", "label": "直连", "desc": "本机直接访问（DNS 污染/SNI 阻断的站不可用）"},
			{"id": "mihomo", "label": "mihomo 代理", "desc": "走 mihomo 节点出口（213 的日本节点等）"},
			{"id": "ech+moli", "label": "ECH 出口 + 浏览器", "desc": "经 echproxy（DoH 解析 + ECH 加密 SNI）+ moli 渲染，moli 仍是被测站看到的浏览器"},
		},
	})
}

// handleSearxngTest 测试单个实例在指定访问方式下是否可用。
// body: {"url":"https://...","mode":"direct|mihomo|ech","query":"go"}
func (s *Server) handleSearxngTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonResp(w, 405, map[string]any{"error": "POST required"})
		return
	}
	var req struct {
		URL   string `json:"url"`
		Mode  string `json:"mode"`
		Query string `json:"query"`
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil {
		jsonResp(w, 400, map[string]any{"error": "invalid json"})
		return
	}
	u := strings.TrimRight(strings.TrimSpace(req.URL), "/")
	if u == "" {
		jsonResp(w, 400, map[string]any{"error": "url required"})
		return
	}
	if _, err := url.Parse(u); err != nil {
		jsonResp(w, 400, map[string]any{"error": "bad url"})
		return
	}
	mode := req.Mode
	if mode == "" {
		mode = "direct"
	}
	query := req.Query
	if query == "" {
		query = "test"
	}

	start := time.Now()
	res := map[string]any{"url": u, "mode": mode}
	switch mode {
	case "ech":
		ok, detail, results := s.testViaECH(u, query)
		res["ok"] = ok
		res["detail"] = detail
		res["results"] = results
	case "mihomo", "direct":
		// 这两种方式也用 moli 浏览器测（纯 HTTP 会被 SearXNG 的指纹门 429 拒），
		// 区别只在出口：mihomo 走代理节点，direct 不走代理。
		ok, detail, results := s.testViaBrowser(u, query, mode)
		res["ok"] = ok
		res["detail"] = detail
		res["results"] = results
	default:
		jsonResp(w, 400, map[string]any{"error": "unknown mode"})
		return
	}
	res["elapsed_ms"] = time.Since(start).Milliseconds()
	jsonResp(w, 200, res)
}

// initAnnotations 设置标注文件路径（环境变量优先，其次实例 extra.annotations_file）
func initAnnotations(inst *config.Instance) {
	if v := strings.TrimSpace(os.Getenv("MYSEARCH_ANNOTATIONS")); v != "" {
		sx.SetAnnotationsFile(v)
		return
	}
	if inst != nil {
		if v := strings.TrimSpace(inst.Extra["annotations_file"]); v != "" {
			sx.SetAnnotationsFile(v)
		}
	}
}

// searxngCtx 构造带实例出口的 ctx（用 searxng 实例的代理配置）
func (s *Server) searxngCtx() search.Ctx {
	proxy, noProxy, ipFamily := "", "", ""
	extra := map[string]string{}
	for _, inst := range s.cfg.InstancesFor("searxng") {
		proxy, noProxy, ipFamily = s.cfg.EgressOf(inst)
		initAnnotations(inst)
		for k, v := range inst.Extra {
			extra[k] = v
		}
		break
	}
	// egress 映射里的 mihomo 出口：注册表源在境外，需用它拉取
	if raw := extra["egress"]; raw != "" {
		var m map[string]string
		if json.Unmarshal([]byte(raw), &m) == nil && m["mihomo"] != "" {
			extra["egress_mihomo"] = m["mihomo"]
		}
	}
	// 聚合表拉取不需要长超时：注册表响应 ~300KB，10 秒足够；
	// 超时短可避免"拉不到时端点白等 25 秒"。
	return search.Ctx{
		Ctx:       context.Background(),
		Egress:    search.Egress{Proxy: proxy, NoProxy: noProxy, IPFamily: ipFamily},
		Extra:     extra,
		TimeoutMs: 10000,
	}
}

// testViaHTTP 用 HTTP 直连或代理出口测试实例（JSON API 通道）
func (s *Server) testViaHTTP(base, query, mode string) (bool, string, int, int) {
	ctx := s.searxngCtx()
	if mode == "direct" {
		ctx.Egress = search.Egress{}
	}
	hc, err := search.NewHTTPClient(ctx)
	if err != nil {
		return false, "client: " + err.Error(), 0, 0
	}
	params := url.Values{"q": {query}, "format": {"json"}, "language": {"all"}}
	body, status, err := search.FetchJSON(hc, ctx, base+"/search?"+params.Encode(), "GET", "", "", nil, nil)
	if err != nil {
		return false, err.Error(), status, 0
	}
	var data struct {
		Results []struct {
			Title string `json:"title"`
			URL   string `json:"url"`
		} `json:"results"`
	}
	if json.Unmarshal(body, &data) != nil {
		return false, "bad json", status, 0
	}
	n := 0
	for _, r := range data.Results {
		if r.Title != "" && r.URL != "" {
			n++
		}
	}
	if n == 0 {
		return false, fmt.Sprintf("HTTP %d, 0 results", status), status, 0
	}
	return true, fmt.Sprintf("HTTP %d, %d results", status, n), status, n
}

// testViaBrowser 经指定出口用 moli 浏览器测试实例（HTML 通道）。
// mode: ech（echproxy 出口，需 CA）| mihomo（代理节点出口）| direct（无代理）
func (s *Server) testViaBrowser(base, query, mode string) (bool, string, int) {
	bin := s.cfg.Moli.Bin
	if bin == "" {
		bin = "moli"
	}
	proxy, caCert := "", ""
	switch mode {
	case "ech":
		proxy, caCert = s.echExit()
	case "mihomo":
		proxy = s.mihomoExit()
	}
	params := url.Values{"q": {query}}
	rawURL := base + "/search?" + params.Encode()
	html, err := moli.FetchHTMLOpts(bin, rawURL, moli.Opts{
		Wait: 20 * time.Second, Timeout: 90 * time.Second,
		Proxy: proxy, CACert: caCert,
		WaitSelector: "article.result",
	})
	if err != nil {
		html, err = moli.FetchHTMLOpts(bin, rawURL, moli.Opts{
			Wait: 10 * time.Second, Timeout: 60 * time.Second,
			Proxy: proxy, CACert: caCert,
		})
		if err != nil {
			return false, err.Error(), 0
		}
	}
	n := strings.Count(html, "<article")
	if n > 0 {
		return true, fmt.Sprintf("%d results", n), n
	}
	if strings.Contains(html, "captcha") || strings.Contains(html, "Just a moment") || strings.Contains(html, "验证") {
		return false, "challenge page (captcha/verify)", 0
	}
	return false, fmt.Sprintf("reachable but no results (%d bytes)", len(html)), 0
}

// echExit 取 echproxy 出口地址与 CA 路径（来自 searxng-moli 实例 extra）
func (s *Server) echExit() (string, string) {
	proxy, ca := "", ""
	for _, inst := range s.cfg.InstancesFor("searxng-moli") {
		proxy = inst.Extra["ech_proxy"]
		ca = inst.Extra["ech_ca"]
		break
	}
	if proxy == "" {
		proxy = "http://127.0.0.1:10090"
	}
	return proxy, ca
}

// mihomoExit 取 mihomo 代理出口（来自 egress 映射或代理池）
func (s *Server) mihomoExit() string {
	for _, inst := range s.cfg.InstancesFor("searxng") {
		if raw := inst.Extra["egress"]; raw != "" {
			var m map[string]string
			if json.Unmarshal([]byte(raw), &m) == nil && m["mihomo"] != "" {
				return m["mihomo"]
			}
		}
	}
	for _, inst := range s.cfg.InstancesFor("searxng") {
		if proxy, _, _ := s.cfg.EgressOf(inst); proxy != "" {
			return proxy
		}
	}
	return ""
}

// testViaECH 经 echproxy 出口 + moli 浏览器测试实例（HTML 通道）
func (s *Server) testViaECH(base, query string) (bool, string, int) {
	bin := s.cfg.Moli.Bin
	if bin == "" {
		bin = "moli"
	}
	// echproxy 出口地址：取 searxng-moli 实例的 extra（ech_proxy / ech_ca），否则用默认
	proxy, caCert := "", ""
	for _, inst := range s.cfg.InstancesFor("searxng-moli") {
		proxy = inst.Extra["ech_proxy"]
		caCert = inst.Extra["ech_ca"]
		break
	}
	if proxy == "" {
		proxy = "http://127.0.0.1:10090"
	}
	params := url.Values{"q": {query}}
	rawURL := base + "/search?" + params.Encode()
	html, err := moli.FetchHTMLOpts(bin, rawURL, moli.Opts{
		Wait: 20 * time.Second, Timeout: 90 * time.Second,
		Proxy: proxy, CACert: caCert,
		WaitSelector: "article.result",
	})
	if err != nil {
		// 退一步：不等待结果，只看页面是否可达（有些站需 JS 渲染后才出结果）
		html, err = moli.FetchHTMLOpts(bin, rawURL, moli.Opts{
			Wait: 10 * time.Second, Timeout: 60 * time.Second,
			Proxy: proxy, CACert: caCert,
		})
		if err != nil {
			return false, err.Error(), 0
		}
	}
	n := strings.Count(html, "<article")
	if n > 0 {
		return true, fmt.Sprintf("%d results", n), n
	}
	if strings.Contains(html, "captcha") || strings.Contains(html, "Just a moment") || strings.Contains(html, "验证") {
		return false, "challenge page (captcha/verify)", 0
	}
	return false, fmt.Sprintf("reachable but no results (%d bytes)", len(html)), 0
}
