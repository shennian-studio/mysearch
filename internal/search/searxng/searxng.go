// Package searxng 实现 SearXNG 元搜索 provider（程序化实例池 + JSON/HTML 双通道）。
// SearXNG 作为一个上游 provider 接入，不是骨架（AGPL 边界：不 fork 其代码）。
package searxng

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"mysearch/internal/search"
)

// InstanceInfo 聚合表中的一条实例记录（标注推荐的访问方式）
type InstanceInfo struct {
	URL     string `json:"url"`
	Grade   string `json:"grade,omitempty"`
	Mode    string `json:"mode"` // ech | mihomo | direct | ech+moli
	Note    string `json:"note,omitempty"`
	Version string `json:"version,omitempty"`
}

var defaultInstances = []string{
	"https://searx.be",
	"https://search.inetol.net",
	"https://paulgo.io",
	"https://priv.au",
	"https://searx.tiekoetter.com",
	"https://search.rhscz.eu",
	"https://searxng.world",
}

// knownModes 已知实例的推荐访问方式（来自双路实测，见 docs/searxng公共实例清单.md）。
// 不在表中的实例默认 direct（经实例配置的代理池/直连）；嗅探器更新后可追加。
var knownModes = map[string]struct {
	mode string
	note string
}{
	"https://priv.au":                  {"ech+moli", "ECH 直连，Portico PoW 由 moli 算"},
	"https://searx.tiekoetter.com":     {"mihomo", "ECH 直连 PoW 卡死，走 mihomo 代理可搜"},
	"https://searxng.eshnetwork.space": {"mihomo", "直连 IP 超时，走代理可搜"},
	"https://searx.oloke.xyz":          {"mihomo", "metarefresh 可过；走代理+moli 带 cookie 可搜"},
	"https://searxng.website":          {"ech+moli", "实测双通（echproxy 22 条 / mihomo 12 条）"},
	"https://xka.cz":                   {"ech+moli", "实测双通"},
	"https://searxng.jaydenha.uk":      {"ech+moli", "ECH 通，mihomo 超时"},
	"https://search.rhscz.eu":          {"mihomo", "代理可用"},
	"https://search.inetol.net":        {"direct", "JS 墙，基本不可用"},
	"https://paulgo.io":                {"direct", "429/超时，不可用"},
}

// externalAnnotations 外部标注（来自嗅探器 sniff -annotations 的输出）。
// 优先于内置 knownModes —— 站点可达性会变，改标注不该改代码重新编译。
var (
	annoMu       sync.RWMutex
	annoFile     string
	annoLoadedAt time.Time
	annoCache    map[string]annotation
)

// annotation 单站的访问方式标注
type annotation struct {
	mode string
	note string
}

// SetAnnotationsFile 指定标注文件路径（实例 extra.annotations_file 或环境变量 MYSEARCH_ANNOTATIONS）
func SetAnnotationsFile(path string) {
	annoMu.Lock()
	annoFile = path
	annoLoadedAt = time.Time{}
	annoMu.Unlock()
}

// loadAnnotations 读取外部标注文件（5 分钟缓存；文件不存在或解析失败则忽略）
func loadAnnotations() map[string]annotation {
	annoMu.RLock()
	path := annoFile
	loadedAt := annoLoadedAt
	cached := annoCache
	annoMu.RUnlock()

	if path == "" {
		return nil
	}
	if cached != nil && time.Since(loadedAt) < 5*time.Minute {
		return cached
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var raw map[string]struct {
		Mode string `json:"mode"`
		Note string `json:"note"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		log.Printf("searxng: 标注文件解析失败 %s: %v", path, err)
		return nil
	}
	out := make(map[string]annotation, len(raw))
	for u, v := range raw {
		out[strings.TrimRight(u, "/")] = annotation{v.Mode, v.Note}
	}
	annoMu.Lock()
	annoCache, annoLoadedAt = out, time.Now()
	annoMu.Unlock()
	return out
}

type registry struct {
	mu   sync.Mutex
	at   time.Time
	list []InstanceInfo
	ttl  time.Duration
}

// Registry 返回聚合表（带 6h 缓存）：优先 searx.space 注册表，失败回落内置默认+已知标注。
//
// 缓存策略：
//   - 成功拉到注册表 → 缓存 6h
//   - 拉取失败        → 也缓存，但只缓存 5 分钟（负缓存），
//     避免"注册表不可达时每个请求都白等一次超时"。
func Registry(ctx search.Ctx) []InstanceInfo {
	regMu.Lock()
	defer regMu.Unlock()

	now := time.Now()
	if len(regList) > 0 {
		ttl := 6 * time.Hour
		if regList[0].Grade == "" {
			ttl = 5 * time.Minute // 回落清单（负缓存）：短 TTL
		}
		if now.Sub(regAt) < ttl {
			return applyAnnotations(append([]InstanceInfo(nil), regList...))
		}
	}

	list := fetchRegistryList(ctx)
	if len(list) > 0 {
		regList = list
		regAt = now
		return applyAnnotations(append([]InstanceInfo(nil), list...))
	}
	// 回落：默认清单 + 已知标注（缓存 5 分钟，见上）
	out := make([]InstanceInfo, 0, len(defaultInstances))
	for _, u := range defaultInstances {
		out = append(out, annotate(u, InstanceInfo{URL: u}))
	}
	regList = out
	regAt = now
	return applyAnnotations(out)
}

var (
	regMu   sync.Mutex
	regAt   time.Time
	regList []InstanceInfo
)

// annotate 给实例补上推荐访问方式（已知表优先）
func annotate(u string, info InstanceInfo) InstanceInfo {
	info.URL = strings.TrimRight(u, "/")
	// 外部标注（嗅探器输出）优先，其次内置已知表
	if ext := loadAnnotations(); ext != nil {
		if a, ok := ext[info.URL]; ok && a.mode != "" {
			info.Mode = a.mode
			info.Note = a.note
			return info
		}
	}
	if km, ok := knownModes[info.URL]; ok {
		info.Mode = km.mode
		info.Note = km.note
	} else if info.Mode == "" {
		info.Mode = "direct"
	}
	return info
}

// applyAnnotations 对（可能是缓存的）实例列表重新套用外部标注。
// 必须每次返回前都做：Registry 缓存 6h，若只在首次 annotate，
// 外部标注文件（嗅探器输出）改了也不会生效。
func applyAnnotations(list []InstanceInfo) []InstanceInfo {
	ext := loadAnnotations()
	if ext == nil {
		return list
	}
	for i := range list {
		if a, ok := ext[list[i].URL]; ok && a.mode != "" {
			list[i].Mode = a.mode
			list[i].Note = a.note
		}
	}
	return list
}

// fetchRegistryList 拉 searx.space 注册表并按真实字段过滤。
// 注册表结构：instances{url: {network_type, main, http{status_code, grade, score}, timing{initial/search{success_percentage}}, version}}
func fetchRegistryList(ctx search.Ctx) []InstanceInfo {
	// 注册表源在境外（searx.space 直连 204 不通），优先用 egress 里的 mihomo 出口；
	// 没有就用 ctx 自身出口（实例的代理池）。
	if v := ctx.Extra["egress_mihomo"]; v != "" {
		ctx.Egress.Proxy = v
	}
	hc, err := search.NewHTTPClient(ctx)
	if err != nil {
		return nil
	}
	body, err := search.FetchText(hc, ctx, "https://searx.space/data/instances.json", "")
	if err != nil {
		return nil
	}
	var data struct {
		Instances map[string]struct {
			NetworkType string `json:"network_type"`
			Main        bool   `json:"main"`
			Version     string `json:"version"`
			HTTP        struct {
				StatusCode int    `json:"status_code"`
				Grade      string `json:"grade"`
				Score      int    `json:"score"`
			} `json:"http"`
			Timing struct {
				Initial struct {
					SuccessPercentage float64 `json:"success_percentage"`
				} `json:"initial"`
				Search struct {
					SuccessPercentage float64 `json:"success_percentage"`
				} `json:"search"`
			} `json:"timing"`
		} `json:"instances"`
	}
	if json.Unmarshal([]byte(body), &data) != nil {
		return nil
	}
	out := []InstanceInfo{}
	for u, meta := range data.Instances {
		if !strings.HasPrefix(u, "https://") {
			continue
		}
		if meta.NetworkType != "normal" || meta.HTTP.StatusCode != 200 {
			continue
		}
		g := strings.ToUpper(meta.HTTP.Grade)
		if g != "A+" && g != "A" && g != "B" {
			continue
		}
		// 搜索成功率门槛：initial 必须稳，search 有数据更好（无数据视为未知放行）
		if meta.Timing.Initial.SuccessPercentage < 80 {
			continue
		}
		info := InstanceInfo{
			Grade:   meta.HTTP.Grade,
			Version: meta.Version,
		}
		out = append(out, annotate(u, info))
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// Provider SearXNG 实例
type Provider struct {
	upstream  string
	instances string // 用户覆盖（逗号分隔），来自实例 extra
	// egress 出口映射：mode -> 代理地址（如 mihomo: "http://192.168.31.213:10020"）。
	// 来自实例 extra.egress（JSON：{"mihomo":"http://...","ech":"http://127.0.0.1:10090"}）。
	egress map[string]string
}

func New(upstream, instances string) *Provider {
	return &Provider{upstream: upstream, instances: instances}
}

// NewWithEgress 构造带出口映射的 provider
func NewWithEgress(upstream, instances, egressJSON string) *Provider {
	p := New(upstream, instances)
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

// applyMode 按站点标注的访问方式给 ctx 套上对应出口：
//
//	direct —— 不改（用实例自身代理）
//	mihomo —— 用 egress["mihomo"]
//	ech    —— 用 egress["ech"]
//
// IsBlocked 该实例是否被标注为不可用（嗅探器输出的 mode=blocked）
func (i InstanceInfo) IsBlocked() bool { return i.Mode == "blocked" }

func (p *Provider) applyMode(mode string, ctx search.Ctx) search.Ctx {
	switch mode {
	case "direct":
		ctx.Egress = search.Egress{}
	case "mihomo":
		if v := p.egress["mihomo"]; v != "" {
			ctx.Egress.Proxy = v
		}
	case "ech":
		if v := p.egress["ech"]; v != "" {
			ctx.Egress.Proxy = v
		}
	}
	return ctx
}
func (p *Provider) ID() string    { return "searxng" }
func (p *Provider) Label() string { return "SearXNG" }
func (p *Provider) NoAuth() bool  { return true }

// Pool 返回实例池：手填覆盖 > 聚合注册表 > 内置默认（带标注的完整记录）
func (p *Provider) Pool(ctx search.Ctx) []InstanceInfo {
	if strings.TrimSpace(p.instances) != "" {
		out := []InstanceInfo{}
		for _, s := range strings.Split(p.instances, ",") {
			s = strings.TrimSpace(strings.TrimRight(s, "/"))
			if s != "" {
				out = append(out, annotate(s, InstanceInfo{URL: s}))
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	return Registry(ctx)
}

// poolURLs 仅返回 URL 列表（兼容旧逻辑）
func (p *Provider) poolURLs(ctx search.Ctx) []string {
	infos := p.Pool(ctx)
	out := make([]string, 0, len(infos))
	for _, in := range infos {
		out = append(out, in.URL)
	}
	return out
}

func (p *Provider) Search(query string, max int, ctx search.Ctx) (search.Outcome, error) {
	hc, err := search.NewHTTPClient(ctx)
	if err != nil {
		return search.Outcome{}, err
	}
	for _, info := range p.Pool(ctx) {
		if info.IsBlocked() {
			continue // 嗅探器标注为不可用
		}
		inst := info.URL
		// 标注非 direct 的站需要浏览器指纹（curl 会被 429/403），留给 searxng-moli 通道；
		// 这里只试能直连或已配置对应出口的站。
		if info.Mode != "direct" && p.egress[info.Mode] == "" {
			continue
		}
		ictx := p.applyMode(info.Mode, ctx)
		params := url.Values{"q": {query}, "format": {"json"}, "language": {"all"}}
		body, status, err := search.FetchJSON(hc, ictx, inst+"/search?"+params.Encode(), "GET", "", "", nil, nil)
		if err != nil || status >= 300 {
			continue
		}
		var data struct {
			Results []struct {
				Title         string `json:"title"`
				URL           string `json:"url"`
				Content       string `json:"content"`
				Engine        string `json:"engine"`
				PublishedDate string `json:"publishedDate"`
				Thumbnail     string `json:"thumbnail"`
			} `json:"results"`
		}
		if json.Unmarshal(body, &data) != nil {
			continue
		}
		out := []search.Result{}
		for _, r := range data.Results {
			if r.URL == "" || r.Title == "" {
				continue
			}
			res := search.MakeResult(search.StripTags(r.Title), r.URL, search.StripTags(r.Content), "searxng/"+r.Engine, len(out))
			res.Engine = r.Engine
			if r.PublishedDate != "" {
				res.PublishedAt = &r.PublishedDate
			}
			if r.Thumbnail != "" {
				res.ImageURL = &r.Thumbnail
			}
			out = append(out, res)
			if len(out) >= max {
				break
			}
		}
		if len(out) > 0 {
			return search.Outcome{Results: out, Provider: "searxng@" + inst}, nil
		}
		// JSON 通道不可用（很多实例禁用了 format=json，返回 403/429）：
		// 回退 HTML 通道（服务端渲染的站仍能拿到结果）。
		if html, err := fetchHTML(hc, ictx, inst+"/search?"+url.Values{"q": {query}}.Encode()); err == nil {
			if hout := parseHTMLResults(html, max); len(hout.Results) > 0 {
				hout.Provider = "searxng@" + inst
				return hout, nil
			}
		}
	}
	return search.Outcome{}, fmt.Errorf("searxng: no instance returned results")
}

// fetchHTML 用指定 ctx 取 HTML（不因 4xx 丢正文）
func fetchHTML(hc *http.Client, ctx search.Ctx, rawURL string) (string, error) {
	req, err := http.NewRequestWithContext(ctx.Ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", search.DefaultUA)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	resp, err := hc.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return "", err
	}
	return string(b), nil
}

var (
	htmlArticleRe = regexp.MustCompile(`(?s)<article[^>]*class="[^"]*\bresult\b[^"]*"[^>]*>(.*?)</article>`)
	htmlH3Re      = regexp.MustCompile(`(?s)<h3[^>]*>(.*?)</h3>`)
	htmlHrefRe    = regexp.MustCompile(`<a[^>]+href="([^"]+)"`)
)

// parseHTMLResults 解析 SearXNG HTML 结果页（与 searxngmoli 同结构）
func parseHTMLResults(html string, max int) search.Outcome {
	out := []search.Result{}
	for _, art := range htmlArticleRe.FindAllStringSubmatch(html, -1) {
		block := art[1]
		hm := htmlH3Re.FindStringSubmatch(block)
		if len(hm) < 2 {
			continue
		}
		t := search.StripTags(hm[1])
		u := ""
		if um := htmlHrefRe.FindStringSubmatch(block); len(um) >= 2 {
			u = strings.ReplaceAll(um[1], "&", "&")
		}
		if u == "" || t == "" || strings.HasPrefix(u, "#") || strings.HasPrefix(u, "/") {
			continue
		}
		snippet := ""
		if idx := strings.Index(block, "</h3>"); idx >= 0 {
			snippet = strings.TrimSpace(search.StripTags(block[idx+5:]))
			if len(snippet) > 200 {
				snippet = snippet[:200]
			}
		}
		out = append(out, search.MakeResult(t, u, snippet, "searxng", len(out)))
		if len(out) >= max {
			break
		}
	}
	return search.Outcome{Results: out, Provider: "searxng"}
}
