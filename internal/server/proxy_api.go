package server

// 代理池 + mihomo 配置导入相关 HTTP 接口。
//
// 只认 mihomo 配置里真实存在的 listeners，不从订阅猜端口：
//   POST /api/proxy/mihomo/preview  预览（不写任何东西）
//   POST /api/proxy/mihomo/import   把 listeners 创建成代理池（只改 mysearch 自己的配置）
//   POST /api/proxy/test            走指定代理做连通性测试

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"mysearch/internal/config"
)

func (s *Server) handleProxy(w http.ResponseWriter, r *http.Request) {
	action := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/proxy/"), "/")
	switch {
	case action == "mihomo/preview" && r.Method == http.MethodPost:
		s.mihomoPreview(w, r)
	case action == "mihomo/import" && r.Method == http.MethodPost:
		s.mihomoImport(w, r)
	case action == "test" && r.Method == http.MethodPost:
		s.proxyTest(w, r)
	default:
		jsonResp(w, 404, map[string]any{"error": "unknown proxy api: " + action})
	}
}

type mihomoBody struct {
	Path    string `json:"path"`    // 本机模式：mihomo 配置路径
	Content string `json:"content"` // 文件模式：粘贴/上传的 config.yaml 内容
	URL     string `json:"url"`     // url 模式：从远程拉 mihomo 配置（如 http://192.168.31.213:9090/config 或 file 直读）
	Host    string `json:"host"`    // 代理池指向的主机，默认 127.0.0.1
	Prefix  string `json:"prefix"`  // 池名前缀
	Replace bool   `json:"replace"` // 同名池是否覆盖
	Mode    string `json:"mode"`    // local|file|url，仅用于持久化来源；「重新同步」仅 local 生效（本机目录），跨机走网络由用户手动粘贴导入
}

// loadListeners 按来源解析 listeners；local=true 时顺便探测本机端口
func (s *Server) loadListeners(body *mihomoBody) (listeners []Listener, source string, err error) {
	if strings.TrimSpace(body.Content) != "" {
		ls := ParseListeners(body.Content)
		for i := range ls {
			ls[i].Listening = false // 外部机器，本机无法判断
		}
		return ls, "content", nil
	}
	if raw := strings.TrimSpace(body.URL); raw != "" {
		// url 模式：跨机拉 mihomo 配置（mihomo 在另一台机器时用，如 http://192.168.31.213:9090/config）
		b, e := fetchMihomoRemote(raw)
		if e != nil {
			return nil, "", fmt.Errorf("拉取 %s 失败：%v", raw, e)
		}
		ls := ParseListeners(string(b))
		for i := range ls {
			ls[i].Listening = false // 远程机器，本机无法判断
		}
		return ls, raw, nil
	}
	path := strings.TrimSpace(body.Path)
	if path == "" {
		path = "/etc/mihomo/config.yaml"
	}
	b, e := readMihomoConfig(path)
	if e != nil {
		return nil, "", fmt.Errorf("读取 %s 失败：%v", path, e)
	}
	ls := ParseListeners(string(b))
	for i := range ls {
		ls[i].Listening = localListening(ls[i].Port)
	}
	return ls, path, nil
}

func (s *Server) mihomoPreview(w http.ResponseWriter, r *http.Request) {
	var body mihomoBody
	if json.NewDecoder(r.Body).Decode(&body) != nil {
		jsonResp(w, 400, map[string]any{"error": "invalid json"})
		return
	}
	ls, source, err := s.loadListeners(&body)
	if err != nil {
		jsonResp(w, 200, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if len(ls) == 0 {
		jsonResp(w, 200, map[string]any{"ok": false, "error": "该配置里没有 listeners 段"})
		return
	}
	jsonResp(w, 200, map[string]any{"ok": true, "source": source, "listeners": ls, "total": len(ls)})
}

func (s *Server) mihomoImport(w http.ResponseWriter, r *http.Request) {
	var body mihomoBody
	if json.NewDecoder(r.Body).Decode(&body) != nil {
		jsonResp(w, 400, map[string]any{"error": "invalid json"})
		return
	}
	ls, source, err := s.loadListeners(&body)
	if err != nil {
		jsonResp(w, 200, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if len(ls) == 0 {
		jsonResp(w, 200, map[string]any{"ok": false, "error": "该配置里没有 listeners 段"})
		return
	}
	host := strings.TrimSpace(body.Host)
	if host == "" {
		host = "127.0.0.1"
	}
	if h, _, herr := net.SplitHostPort(host); herr == nil {
		host = h
	}
	if strings.ContainsAny(host, "/ \t") {
		jsonResp(w, 200, map[string]any{"ok": false, "error": "host 只能是 IP 或主机名"})
		return
	}
	prefix := strings.TrimSpace(body.Prefix)

	// 记住同步来源：只存 mode/path/url/host/prefix/overwrite，不存 content（可能含密钥），
	// 供「重新同步」一键复用。
	syncSrc := s.cfg.MihomoSync
	mode := strings.TrimSpace(body.Mode)
	if mode == "" {
		if strings.TrimSpace(body.Content) != "" {
			mode = "file"
		} else if strings.TrimSpace(body.URL) != "" {
			mode = "url"
		} else {
			mode = "local"
		}
	}
	syncSrc.Mode = mode
	syncSrc.Path = strings.TrimSpace(body.Path)
	syncSrc.URL = strings.TrimSpace(body.URL)
	syncSrc.Host = host
	syncSrc.Prefix = prefix
	syncSrc.Overwrite = body.Replace

	pools := s.cfg.ProxyPools
	if pools == nil {
		pools = map[string]*config.ProxyPool{}
	}
	created, updated, skipped := 0, 0, 0
	made := make([]map[string]any, 0, len(ls))
	for _, l := range ls {
		name := sanitizePoolName(prefix + l.Name)
		if name == "" {
			name = fmt.Sprintf("listener-%d", l.Port)
		}
		entry := &config.ProxyPool{
			ProxyURL: fmt.Sprintf("http://%s:%d", host, l.Port),
			Type:     "http",
			IsActive: true,
		}
		if _, ok := pools[name]; ok {
			if !body.Replace {
				skipped++
				continue
			}
			pools[name] = entry
			updated++
		} else {
			pools[name] = entry
			created++
		}
		made = append(made, map[string]any{"name": name, "proxyUrl": entry.ProxyURL, "node": l.Node})
	}
	s.cfg.ProxyPools = pools
	s.cfg.MihomoSync = syncSrc
	if err := s.cfg.Save(s.cfgPath); err != nil {
		jsonResp(w, 200, map[string]any{"ok": false, "error": "保存配置失败：" + err.Error()})
		return
	}
	jsonResp(w, 200, map[string]any{
		"ok": true, "source": source, "host": host,
		"created": created, "updated": updated, "skipped": skipped, "total": len(ls),
		"pools": made,
	})
}

// proxyTest 走指定代理请求一个目标 URL，返回延迟与状态码。
// 目标默认 generate_204（快速连通性）；可用 target 指定具体源
// （如 DDG html 端点）——源按出口 IP 间歇限流时能准确测出哪个节点通。
func (s *Server) proxyTest(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ProxyURL string `json:"proxyUrl"`
		Target   string `json:"target"`
		Timeout  int    `json:"timeoutMs"`
	}
	if json.NewDecoder(r.Body).Decode(&body) != nil {
		jsonResp(w, 400, map[string]any{"error": "invalid json"})
		return
	}
	raw := strings.TrimSpace(body.ProxyURL)
	target := strings.TrimSpace(body.Target)
	if target == "" {
		target = "https://www.gstatic.com/generate_204"
	}
	timeout := time.Duration(body.Timeout) * time.Millisecond
	if timeout <= 0 || timeout > 20*time.Second {
		timeout = 8 * time.Second
	}
	tr := &http.Transport{
		Proxy:               http.ProxyFromEnvironment,
		DialContext:         (&net.Dialer{Timeout: timeout, KeepAlive: 5 * time.Second}).DialContext,
		TLSHandshakeTimeout: timeout,
		DisableKeepAlives:   true,
	}
	if raw != "" {
		u, err := url.Parse(raw)
		if err != nil {
			jsonResp(w, 200, map[string]any{"ok": false, "error": "代理地址无效：" + err.Error()})
			return
		}
		switch strings.ToLower(u.Scheme) {
		case "http", "https", "socks5", "socks5h":
		default:
			jsonResp(w, 200, map[string]any{"ok": false, "error": "不支持的代理协议：" + u.Scheme})
			return
		}
		tr.Proxy = http.ProxyURL(u)
	}
	client := &http.Client{Transport: tr, Timeout: timeout}
	start := time.Now()
	req, _ := http.NewRequestWithContext(r.Context(), http.MethodGet, target, nil)
	resp, err := client.Do(req)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		jsonResp(w, 200, map[string]any{"ok": false, "error": err.Error(), "latencyMs": latency})
		return
	}
	defer resp.Body.Close()
	jsonResp(w, 200, map[string]any{"ok": resp.StatusCode > 0 && resp.StatusCode < 500, "status": resp.StatusCode, "latencyMs": latency})
}

// fetchMihomoRemote 从远程 URL 拉 mihomo 配置文本（跨机导入用）。
// 限 4MB；只读不落地。mihomo 在另一台机器（如 meilan-phone1）时用：
// 例 URL = http://192.168.31.213:9090/config（mihomo external-controller 的 config 端点）。
func fetchMihomoRemote(rawURL string) ([]byte, error) {
	if !strings.HasPrefix(rawURL, "http://") && !strings.HasPrefix(rawURL, "https://") {
		return nil, fmt.Errorf("url 模式只支持 http(s)://")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	// 限 4MB 读
	b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if len(b) == 0 {
		return nil, fmt.Errorf("空响应")
	}
	return b, nil
}

// context import 占位，避免未使用告警（proxyTest 用到了 context）
var _ = context.Background
