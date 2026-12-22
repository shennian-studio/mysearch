package server

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"mysearch/internal/config"
	"mysearch/internal/logx"
	msmcp "mysearch/internal/mcp"
	"mysearch/internal/moli"
	"mysearch/internal/ratelimit"
	"mysearch/internal/search"
	"mysearch/internal/searchlib"
)

// Server HTTP 服务器
type Server struct {
	gw      *Gateway
	cfg     *config.Config
	cfgPath string // 实际配置文件路径，保存时用它而不是硬编码 "config.json"
	log     *logx.Logger
	started time.Time
	mcpH    http.HandlerFunc
	web     fs.FS
	moliSrv *moli.ServeManager // serve（cdp）生命周期与资源控制；cli 模式下 nil 可空
	// 限流器：常规 API 与昂贵 API（webfetch）各一套；nil = 不限流。
	// 每个限流器自带 Semaphore（该类别的全局并发上限）。
	limiter         *ratelimit.Limiter
	webfetchLimiter *ratelimit.Limiter
}

// BuildVersion 构建版本，由 main 注入（发行时 -ldflags）。
var BuildVersion = "dev"

func New(cfg *config.Config, gw *Gateway, web fs.FS, logger *logx.Logger) *Server {
	tmpls := cfg.TemplateNames()
	return &Server{
		gw: gw, cfg: cfg, cfgPath: "config.json", log: logger, started: time.Now(),
		mcpH: msmcp.Handler(gw, tmpls), web: web,
		moliSrv: moli.NewServeManager(moli.ServeConfig{
			Bin: cfg.Moli.Bin, URL: cfg.Moli.URL, CookieJar: cfg.Moli.CookieJar,
			MaxTab: cfg.Moli.MaxTab, MemoryLimitMb: cfg.Moli.MemoryLimitMb,
		}),
	}
}

// SetConfigPath 设置配置文件真实路径（由 main 传入 --config 的值）
func (s *Server) SetConfigPath(p string) {
	if p != "" {
		s.cfgPath = p
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// API
	mux.HandleFunc("/api/config", s.handleConfig)
	mux.HandleFunc("/api/search", s.handleSearch)
	mux.HandleFunc("/api/webfetch", s.handleWebFetch)
	mux.HandleFunc("/api/knowledge", s.handleKnowledge)
	mux.HandleFunc("/api/lib/import-items", s.handleMemoryImport)
	mux.HandleFunc("/api/lib", s.handleLibSearch)
	mux.HandleFunc("/api/lib/import", s.handleLibImport)
	mux.HandleFunc("/api/lib/dedup", s.handleLibDedup)
	mux.HandleFunc("/api/lib/purge", s.handleLibPurge)
	mux.HandleFunc("/api/lib/vacuum", s.handleLibVacuum)
	mux.HandleFunc("/api/lib/resync", s.handleLibResync)
	mux.HandleFunc("/api/lib/rules", s.handleLibRules)
	mux.HandleFunc("/api/lib/rules/preview", s.handleLibRulesPreview)
	mux.HandleFunc("/api/lib/rules/apply", s.handleLibRulesApply)
	mux.HandleFunc("/api/lib/facets", s.handleLibFacets)
	mux.HandleFunc("/api/lib/shape", s.handleLibShape)
	mux.HandleFunc("/api/lib/index-stats", s.handleLibIndexStats)
	mux.HandleFunc("/api/lib/index-dict", s.handleLibIndexDict)
	mux.HandleFunc("/api/lib/index-doc", s.handleLibIndexDoc)
	mux.HandleFunc("/api/lib/journal-mode", s.handleLibJournalMode)
	mux.HandleFunc("/api/settings", s.handleSettings)
	mux.HandleFunc("/api/status", s.handleStatus)
	mux.HandleFunc("/api/monitor/overview", s.handleOverview)
	mux.HandleFunc("/api/monitor/blocks", s.handleBlocks)
	mux.HandleFunc("/api/monitor/providers", s.handleProviderStats)
	mux.HandleFunc("/api/monitor/memory", s.handleMemory)
	mux.HandleFunc("/api/monitor/lib", s.handleMonitorLib)
	mux.HandleFunc("/api/memory/processes", s.handleMemoryProcesses)
	mux.HandleFunc("/api/templates", s.handleTemplates)
	mux.HandleFunc("/api/proxy/", s.handleProxy)
	mux.HandleFunc("/api/logs", s.handleLogs)
	mux.HandleFunc("/api/moli/status", s.handleMoliStatus)
	mux.HandleFunc("/api/moli/control", s.handleMoliControl)
	mux.HandleFunc("/api/moli/enforce", s.handleMoliEnforce)
	mux.HandleFunc("/api/searxng/instances", s.handleSearxngInstances)
	mux.HandleFunc("/api/searxng/test", s.handleSearxngTest)
	mux.HandleFunc("/api/service/status", s.handleServiceStatus)
	mux.HandleFunc("/healthz", s.handleHealthz)
	mux.HandleFunc("/api/service/reload", s.handleServiceReload)
	mux.HandleFunc("/api/service/restart", s.handleServiceRestart)
	mux.HandleFunc("/mcp", s.mcpH)

	// 前端静态（embed，由 main 传入）
	if s.web != nil {
		fileServer := http.FileServer(http.FS(s.web))
		mux.Handle("/", fallbackSPA(fileServer, s.web))
	}
	// 鉴权中间件：覆盖全部 /api/* 与 /mcp；未配置 token 时不拦截。
	// 限流在鉴权之后：先确认身份再算配额（未认证的请求不消耗额度）。
	return s.rateLimitMiddleware(s.authMiddleware(mux))
}

// handleHealthz 健康检查（给 Docker HEALTHCHECK / systemd / 负载均衡用）。
// 轻量：不查上游、不查数据库，只确认进程活着且配置可用。
// 返回 200 + JSON；配置有错误时返回 503。
func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	info := map[string]any{
		"ok":         true,
		"version":    BuildVersion,
		"uptime_sec": int64(time.Since(s.started).Seconds()),
		"pid":        os.Getpid(),
	}
	if v := s.cfg.Validate(); !v.OK() {
		info["ok"] = false
		info["errors"] = v.Errors
		jsonResp(w, 503, info)
		return
	}
	info["templates"] = len(s.cfg.Templates)
	info["instances"] = len(s.cfg.Instances)
	jsonResp(w, 200, info)
}

func jsonResp(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func (s *Server) handleConfig(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		// 返回完整快照，不再手写白名单：未来加字段不会漏，
		// 前端回传时也不会因缺字段被冲成零值。
		jsonResp(w, 200, s.cfg.Snapshot())
	case http.MethodPost:
		// 优先保留原值、局部改：以当前配置快照为基底做 json.Unmarshal，
		// 请求体里出现的字段才覆盖，缺失字段原样保留（Go 的 Unmarshal
		// 对已填充 struct 只写出现过的 key）。从根上避免"供应商页保存
		// 一次就清空 SearchConfig/moli/cacheFill"这类部分回传丢字段。
		merged := s.cfg.Snapshot()
		if json.NewDecoder(r.Body).Decode(merged) != nil {
			jsonResp(w, 400, map[string]any{"error": "invalid json"})
			return
		}
		// 校验合并后的新配置：有错误则拒绝保存并返回明细（不静默接受坏配置）
		if v := merged.Validate(); !v.OK() {
			jsonResp(w, 400, map[string]any{"error": "配置校验失败", "errors": v.Errors, "warns": v.Warns})
			return
		}
		// 就地合并，保留同一指针，Gateway 才能立刻读到新配置
		s.cfg.Apply(merged)
		if err := s.cfg.Save(s.cfgPath); err != nil {
			jsonResp(w, 500, map[string]any{"error": err.Error()})
			return
		}
		jsonResp(w, 200, map[string]any{"ok": true})
	default:
		jsonResp(w, 405, map[string]any{"error": "GET or POST required"})
	}
}

func (s *Server) handleTemplates(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonResp(w, 405, map[string]any{"error": "GET required"})
		return
	}
	jsonResp(w, 200, map[string]any{"templates": s.cfg.TemplateNames(), "enabled": s.gw.Status()})
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonResp(w, 405, map[string]any{"error": "POST required"})
		return
	}
	var req struct {
		Query      string `json:"query"`
		Provider   string `json:"provider"`
		MaxResults int    `json:"max_results"`
		Fresh      bool   `json:"fresh"`
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil {
		jsonResp(w, 400, map[string]any{"error": "invalid json"})
		return
	}
	start := time.Now()
	out, err := s.gw.Search(req.Query, req.Provider, req.MaxResults, req.Fresh)
	ms := time.Since(start).Milliseconds()
	if err != nil {
		s.log.Search(req.Query, req.Provider, 500, ms, err.Error())
		jsonResp(w, 200, map[string]any{"error": err.Error(), "results": []any{}})
		return
	}
	s.log.Search(req.Query, out.Provider, 200, ms, "")
	jsonResp(w, 200, out)
}

// handleWebFetch 按需抓正文：moli 渲染 + 提取主文本。**只返回不存储**，正文不进搜索库。
func (s *Server) handleWebFetch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonResp(w, 405, map[string]any{"error": "POST required"})
		return
	}
	var req struct {
		URL    string `json:"url"`
		WaitMs int    `json:"wait_ms"`
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil {
		jsonResp(w, 400, map[string]any{"error": "invalid json"})
		return
	}
	if strings.TrimSpace(req.URL) == "" {
		jsonResp(w, 400, map[string]any{"error": "url required"})
		return
	}
	start := time.Now()
	res, err := s.gw.WebFetch(req.URL, req.WaitMs)
	ms := time.Since(start).Milliseconds()
	if err != nil {
		s.log.System(logx.Warn, "webfetch failed", map[string]any{"url": req.URL, "err": err.Error()})
		jsonResp(w, 200, map[string]any{"error": err.Error(), "url": req.URL})
		return
	}
	s.log.System(logx.Info, "webfetch ok", map[string]any{"url": req.URL, "chars": res.TextLen, "ms": ms})
	jsonResp(w, 200, res)
}

// handleLibSearch 搜索搜索库（不碰上游）：GET /api/lib?q=...&max=N
// DELETE /api/lib?content_hash=... 删除一条搜索库条目。
func (s *Server) handleLibSearch(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.handleLibSearchGet(w, r)
		return
	case http.MethodDelete:
		s.handleLibDelete(w, r)
		return
	default:
		jsonResp(w, 405, map[string]any{"error": "GET or DELETE required"})
		return
	}
}

func (s *Server) handleLibSearchGet(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	max := 10
	if v := r.URL.Query().Get("max"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 50 {
			max = n
		}
	}
	if q == "" {
		jsonResp(w, 200, map[string]any{"results": []any{}, "query": q, "total": 0})
		return
	}
	results, err := s.gw.LibSearch(q, max)
	if err != nil {
		jsonResp(w, 500, map[string]any{"error": err.Error()})
		return
	}
	out := make([]map[string]any, 0, len(results))
	for _, it := range results {
		out = append(out, map[string]any{
			"title":        it.Title,
			"url":          it.URL,
			"display_url":  it.DisplayURL,
			"snippet":      it.Snippet,
			"position":     it.Position,
			"score":        it.Score,
			"engine":       it.Engine,
			"query":        it.Query,
			"published_at": it.PublishedAt,
			"content_hash": it.ContentHash,
		})
	}
	jsonResp(w, 200, map[string]any{"query": q, "total": len(out), "results": out})
}

// handleLibDelete 删除搜索库一条条目：DELETE /api/lib?content_hash=...
func (s *Server) handleLibDelete(w http.ResponseWriter, r *http.Request) {
	contentHash := strings.TrimSpace(r.URL.Query().Get("content_hash"))
	if contentHash == "" {
		contentHash = strings.TrimSpace(r.URL.Query().Get("id"))
	}
	if contentHash == "" {
		jsonResp(w, 400, map[string]any{"error": "content_hash required"})
		return
	}
	if err := s.gw.DeleteLibItem(contentHash); err != nil {
		jsonResp(w, 500, map[string]any{"error": err.Error()})
		return
	}
	jsonResp(w, 200, map[string]any{"ok": true, "deleted": true})
}

// handleLibDedup 后台去重：POST /api/lib/dedup
// 按 content_hash 聚合保留最早一条，删除其余重复行。
// 加 ?dry_run=1 则只返回会删除的条数，不实际删除。
func (s *Server) handleLibDedup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonResp(w, 405, map[string]any{"error": "POST required"})
		return
	}
	if isDryRun(r) {
		n, err := s.gw.DedupLibPreview()
		if err != nil {
			jsonResp(w, 500, map[string]any{"error": err.Error()})
			return
		}
		jsonResp(w, 200, map[string]any{"ok": true, "dry_run": true, "matched": n, "deleted": 0})
		return
	}
	n, err := s.gw.DedupLib()
	if err != nil {
		jsonResp(w, 500, map[string]any{"error": err.Error()})
		return
	}
	jsonResp(w, 200, map[string]any{"ok": true, "dry_run": false, "deleted": n})
}

// isDryRun 解析 dry_run 查询参数（1/true/yes 均视为预览）。
func isDryRun(r *http.Request) bool {
	switch strings.ToLower(strings.TrimSpace(r.URL.Query().Get("dry_run"))) {
	case "1", "true", "yes":
		return true
	}
	return false
}

// handleLibPurge 按条件批量清理搜索库：POST /api/lib/purge
//
// body 为 PurgeFilter 字段（query/provider/source_type/url_prefix/title_like/before/after，
// 全部可选，AND 组合）。加 ?dry_run=1 只预览命中数，不删除。
// 无条件（空 body）会被拒绝，防止一次误调用清空整库。
func (s *Server) handleLibPurge(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonResp(w, 405, map[string]any{"error": "POST required"})
		return
	}
	var f searchlib.PurgeFilter
	if r.ContentLength != 0 {
		if err := json.NewDecoder(r.Body).Decode(&f); err != nil {
			jsonResp(w, 400, map[string]any{"error": "invalid json"})
			return
		}
	}
	dry := isDryRun(r)
	res, err := s.gw.PurgeLib(f, dry)
	if err != nil {
		jsonResp(w, 400, map[string]any{"error": err.Error()})
		return
	}
	jsonResp(w, 200, map[string]any{
		"ok":      true,
		"dry_run": res.DryRun,
		"matched": res.Matched,
		"deleted": res.Deleted,
		"kept":    res.Kept,
		"sample":  res.Sample,
		"filter":  res.Filter,
	})
}

// handleLibVacuum 回收已删除数据占用的磁盘空间：POST /api/lib/vacuum
func (s *Server) handleLibVacuum(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonResp(w, 405, map[string]any{"error": "POST required"})
		return
	}
	before, after, err := s.gw.VacuumLib()
	if err != nil {
		jsonResp(w, 500, map[string]any{"error": err.Error()})
		return
	}
	jsonResp(w, 200, map[string]any{
		"ok":          true,
		"size_before": before,
		"size_after":  after,
		"freed":       before - after,
	})
}

// handleLibResync 对账 bleve 索引与 SQLite 元数据：POST /api/lib/resync
//
// 这是**重建入口**：补建缺失文档是分钟级操作（实测 8363 行约 265 秒），
// 因此启动流程不再调用它，只有使用者显式请求才会执行。
// 返回 removed（清掉的残留数）和 added（补建的文档数），added>0 即表示发生了重建。
func (s *Server) handleLibResync(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonResp(w, 405, map[string]any{"error": "POST required"})
		return
	}
	res, err := s.gw.ResyncLib()
	if err != nil {
		jsonResp(w, 500, map[string]any{"error": err.Error()})
		return
	}
	jsonResp(w, 200, map[string]any{"ok": true, "removed": res.Removed, "added": res.Added})
}

// handleLibRules 规则管理：GET 列表 / POST 保存（同名覆盖）/ DELETE 删除 / PATCH 开关。
//
// 规则是使用者自己写的过滤条件，引擎不预置任何一条。
// PATCH 用 query 参数：?name=r&enabled=0
func (s *Server) handleLibRules(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		rules, err := s.gw.LibRules()
		if err != nil {
			jsonResp(w, 500, map[string]any{"error": err.Error()})
			return
		}
		jsonResp(w, 200, map[string]any{"ok": true, "rules": rules, "count": len(rules)})

	case http.MethodPost:
		var in struct {
			Name    string                `json:"name"`
			Filter  searchlib.PurgeFilter `json:"filter"`
			Enabled *bool                 `json:"enabled"`
			Note    string                `json:"note"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			jsonResp(w, 400, map[string]any{"error": "invalid json"})
			return
		}
		enabled := true
		if in.Enabled != nil {
			enabled = *in.Enabled
		}
		rule, err := s.gw.SaveLibRule(searchlib.Rule{
			Name: in.Name, Filter: in.Filter, Enabled: enabled, Note: in.Note,
		})
		if err != nil {
			jsonResp(w, 400, map[string]any{"error": err.Error()})
			return
		}
		jsonResp(w, 200, map[string]any{"ok": true, "rule": rule})

	case http.MethodDelete:
		name := r.URL.Query().Get("name")
		if name == "" {
			jsonResp(w, 400, map[string]any{"error": "name required"})
			return
		}
		if err := s.gw.DeleteLibRule(name); err != nil {
			jsonResp(w, 404, map[string]any{"error": err.Error()})
			return
		}
		jsonResp(w, 200, map[string]any{"ok": true})

	case http.MethodPatch:
		name := r.URL.Query().Get("name")
		if name == "" {
			jsonResp(w, 400, map[string]any{"error": "name required"})
			return
		}
		enabled := r.URL.Query().Get("enabled") == "1" || strings.EqualFold(r.URL.Query().Get("enabled"), "true")
		if err := s.gw.SetLibRuleEnabled(name, enabled); err != nil {
			jsonResp(w, 404, map[string]any{"error": err.Error()})
			return
		}
		jsonResp(w, 200, map[string]any{"ok": true, "name": name, "enabled": enabled})

	default:
		jsonResp(w, 405, map[string]any{"error": "GET/POST/DELETE/PATCH only"})
	}
}

// handleLibRulesPreview 预演规则命中：POST /api/lib/rules/preview
// body 可选 {"only_enabled":true}，默认只看启用中的规则。
// 这个端点绝不删除任何数据——它只回答"如果执行会命中多少、长什么样"。
func (s *Server) handleLibRulesPreview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonResp(w, 405, map[string]any{"error": "POST required"})
		return
	}
	onlyEnabled := true
	if r.ContentLength != 0 {
		var in struct {
			OnlyEnabled *bool `json:"only_enabled"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err == nil && in.OnlyEnabled != nil {
			onlyEnabled = *in.OnlyEnabled
		}
	}
	previews, err := s.gw.PreviewLibRules(onlyEnabled)
	if err != nil {
		jsonResp(w, 500, map[string]any{"error": err.Error()})
		return
	}
	jsonResp(w, 200, map[string]any{"ok": true, "previews": previews, "count": len(previews)})
}

// handleLibRulesApply 执行一条规则：POST /api/lib/rules/apply?name=r&dry_run=1
// 这是唯一会把规则变成删除动作的 HTTP 入口，必须由人显式调用。
func (s *Server) handleLibRulesApply(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonResp(w, 405, map[string]any{"error": "POST required"})
		return
	}
	name := r.URL.Query().Get("name")
	if name == "" {
		jsonResp(w, 400, map[string]any{"error": "name required"})
		return
	}
	dry := isDryRun(r)
	res, err := s.gw.ApplyLibRule(name, dry)
	if err != nil {
		jsonResp(w, 400, map[string]any{"error": err.Error()})
		return
	}
	jsonResp(w, 200, map[string]any{
		"ok":      true,
		"rule":    name,
		"dry_run": res.DryRun,
		"matched": res.Matched,
		"deleted": res.Deleted,
		"kept":    res.Kept,
		"sample":  res.Sample,
		"filter":  res.Filter,
	})
}

// handleLibFacets 数据分布观察：GET /api/lib/facets?limit=20&provider=x&after=ms&before=ms
// 只陈述"库里有什么、各有多少"，不含任何好坏判断。
func (s *Server) handleLibFacets(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonResp(w, 405, map[string]any{"error": "GET required"})
		return
	}
	q := r.URL.Query()
	o := searchlib.FacetOpts{Provider: q.Get("provider")}
	if v := q.Get("limit"); v != "" {
		o.Limit, _ = strconv.Atoi(v)
	}
	if v := q.Get("after"); v != "" {
		o.AfterMilli, _ = strconv.ParseInt(v, 10, 64)
	}
	if v := q.Get("before"); v != "" {
		o.BeforeMilli, _ = strconv.ParseInt(v, 10, 64)
	}
	facets, err := s.gw.LibFacets(o)
	if err != nil {
		jsonResp(w, 500, map[string]any{"error": err.Error()})
		return
	}
	jsonResp(w, 200, map[string]any{"ok": true, "facets": facets})
}

// handleLibShape 库形状指标：GET /api/lib/shape
func (s *Server) handleLibShape(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonResp(w, 405, map[string]any{"error": "GET required"})
		return
	}
	sh, err := s.gw.LibShape()
	if err != nil {
		jsonResp(w, 500, map[string]any{"error": err.Error()})
		return
	}
	jsonResp(w, 200, map[string]any{"ok": true, "shape": sh})
}

// handleLibIndexStats 返回 bleve 倒排索引统计：GET /api/lib/index-stats
func (s *Server) handleLibIndexStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonResp(w, 405, map[string]any{"error": "GET required"})
		return
	}
	docCount, fields, diskBytes, err := s.gw.IndexStats()
	if err != nil {
		jsonResp(w, 500, map[string]any{"error": err.Error()})
		return
	}
	jsonResp(w, 200, map[string]any{
		"ok":        true,
		"doc_count": docCount,
		"fields":    fields,
		"disk_size": diskBytes,
	})
}

// handleLibIndexDict 返回指定字段的分词词典：GET /api/lib/index-dict?field=title
func (s *Server) handleLibIndexDict(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonResp(w, 405, map[string]any{"error": "GET required"})
		return
	}
	field := strings.TrimSpace(r.URL.Query().Get("field"))
	if field == "" {
		field = "title"
	}
	terms, err := s.gw.IndexDict(field)
	if err != nil {
		jsonResp(w, 500, map[string]any{"error": err.Error()})
		return
	}
	items := make([]map[string]any, 0, len(terms))
	for _, term := range terms {
		items = append(items, map[string]any{
			"term": term,
		})
	}
	jsonResp(w, 200, map[string]any{
		"ok":    true,
		"field": field,
		"dict":  items,
	})
}

// handleLibIndexDoc 返回指定 ID 的文档在 bleve 里的内容：GET /api/lib/index-doc?id=xxx
func (s *Server) handleLibIndexDoc(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonResp(w, 405, map[string]any{"error": "GET required"})
		return
	}
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		jsonResp(w, 400, map[string]any{"error": "id required"})
		return
	}
	fields, err := s.gw.IndexDoc(id)
	if err != nil {
		jsonResp(w, 500, map[string]any{"error": err.Error()})
		return
	}
	jsonResp(w, 200, map[string]any{
		"ok":     true,
		"id":     id,
		"fields": fields,
	})
}

// handleLibJournalMode 查询/切换搜索库 SQLite journal 模式。
// GET 返回当前模式；POST body {"mode":"wal|delete|memory|off"} 切换。
func (s *Server) handleLibJournalMode(w http.ResponseWriter, r *http.Request) {
	if s.gw.lib == nil {
		jsonResp(w, 500, map[string]any{"error": "searchlib not enabled"})
		return
	}
	switch r.Method {
	case http.MethodGet:
		mode, err := s.gw.LibJournalMode()
		if err != nil {
			jsonResp(w, 500, map[string]any{"error": err.Error()})
			return
		}
		jsonResp(w, 200, map[string]any{"ok": true, "mode": mode})
	case http.MethodPost:
		var req struct {
			Mode string `json:"mode"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			jsonResp(w, 400, map[string]any{"error": "invalid body"})
			return
		}
		if req.Mode == "" {
			jsonResp(w, 400, map[string]any{"error": "mode required: wal|delete|memory|off"})
			return
		}
		current, err := s.gw.SetLibJournalMode(req.Mode)
		if err != nil {
			jsonResp(w, 500, map[string]any{"error": err.Error()})
			return
		}
		jsonResp(w, 200, map[string]any{"ok": true, "mode": current})
	default:
		jsonResp(w, 405, map[string]any{"error": "GET or POST required"})
	}
}

// handleLibImport 批量侧载搜索结果到搜索库：POST /api/lib/import
// body: {query, provider, results:[{title,url,snippet,...}], raw?, confidence?}
func (s *Server) handleLibImport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonResp(w, 405, map[string]any{"error": "POST required"})
		return
	}
	var req struct {
		Query      string          `json:"query"`
		Provider   string          `json:"provider"`
		Results    []search.Result `json:"results"`
		Raw        map[string]any  `json:"raw,omitempty"`
		Confidence int             `json:"confidence,omitempty"`
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil {
		jsonResp(w, 400, map[string]any{"error": "invalid json"})
		return
	}
	n, err := s.gw.LibImport(req.Query, req.Provider, req.Results, req.Raw, req.Confidence)
	if err != nil {
		jsonResp(w, 500, map[string]any{"error": err.Error()})
		return
	}
	jsonResp(w, 200, map[string]any{"ok": true, "imported": n})
}

func (s *Server) handleKnowledge(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	if q == "" && r.Method == http.MethodPost {
		var req struct {
			Query string `json:"query"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		q = req.Query
	}
	out, err := s.gw.KnowledgeSearch(q)
	if err != nil {
		jsonResp(w, 500, map[string]any{"error": err.Error()})
		return
	}
	jsonResp(w, 200, out)
}

func (s *Server) handleMemoryImport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonResp(w, 405, map[string]any{"error": "POST required"})
		return
	}
	var req struct {
		Items []ImportItem `json:"items"`
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil {
		jsonResp(w, 400, map[string]any{"error": "invalid json"})
		return
	}
	n, err := s.gw.Import(req.Items)
	if err != nil {
		jsonResp(w, 500, map[string]any{"error": err.Error()})
		return
	}
	jsonResp(w, 200, map[string]any{"imported": n})
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		// 完整快照：前端 SettingsPage 只取所需子集，但保存回传时字段完整，
		// 配合下方快照合并，不会因缺字段丢配置。
		jsonResp(w, 200, s.cfg.Snapshot())
	case http.MethodPost:
		// 优先保留原值、局部改：以当前快照为基底合并，缺失字段原样保留。
		merged := s.cfg.Snapshot()
		if json.NewDecoder(r.Body).Decode(merged) != nil {
			jsonResp(w, 400, map[string]any{"error": "invalid json"})
			return
		}
		if merged.AggregateTimeoutMs < 0 {
			jsonResp(w, 400, map[string]any{"error": "aggregateTimeoutMs 非法: 应为 >=0（0=默认 8000）"})
			return
		}
		if err := merged.Search.Validate(); err != nil {
			jsonResp(w, 400, map[string]any{"error": err.Error()})
			return
		}
		// 运行时立即生效（合并后）
		moli.SetMaxConcurrent(merged.Moli.MaxConcurrent)
		// 算法即时生效：重建 store ranker（default/lua），无需重启。
		// lib 可能为 nil（测试/无库场景），需保护。
		if s.gw.lib != nil {
			s.gw.lib.Store().SetRanker(BuildRanker(merged.Search))
		}
		// 就地合并，保留同一指针，Gateway 才能立刻读到新配置
		s.cfg.Apply(merged)
		if err := s.cfg.Save(s.cfgPath); err != nil {
			jsonResp(w, 500, map[string]any{"error": err.Error()})
			return
		}
		jsonResp(w, 200, map[string]any{"ok": true})
	default:
		jsonResp(w, 405, map[string]any{"error": "GET or POST required"})
	}
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonResp(w, 405, map[string]any{"error": "GET required"})
		return
	}
	st := s.gw.Status()
	if count, err := s.gw.MemoryCount(); err == nil {
		st["memory_count"] = count
	}
	jsonResp(w, 200, st)
}

func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	ov := s.gw.MonitorOverview()
	// 附带限流状态（活跃客户端数/配额），便于判断是否被刷
	ov.RateLimit = s.RateLimitStats()
	jsonResp(w, 200, ov)
}
func (s *Server) handleBlocks(w http.ResponseWriter, r *http.Request) {
	jsonResp(w, 200, map[string]any{"blocks": s.gw.MonitorBlocks()})
}
func (s *Server) handleProviderStats(w http.ResponseWriter, r *http.Request) {
	jsonResp(w, 200, s.gw.MonitorProviders())
}
func (s *Server) handleMemory(w http.ResponseWriter, r *http.Request) {
	jsonResp(w, 200, map[string]any{"current": s.gw.MonitorMemory(), "history": s.gw.MonitorMemHistory()})
}

func (s *Server) handleMonitorLib(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonResp(w, 405, map[string]any{"error": "GET required"})
		return
	}
	hits, misses := s.gw.LibStats()
	total := hits + misses
	rate := 0.0
	if total > 0 {
		rate = float64(hits) * 100 / float64(total)
	}
	jsonResp(w, 200, map[string]any{"hits": hits, "misses": misses, "total": total, "hit_rate": rate})
}

func (s *Server) handleMemoryProcesses(w http.ResponseWriter, r *http.Request) {
	jsonResp(w, 200, map[string]any{"processes": Processes()})
}

// handleLogs 日志页：GET 读日志（?file=search|system&lines=N），POST 管理（clear / level / setLevel）
func (s *Server) handleLogs(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		var req struct {
			Action string `json:"action"` // clear | level
			File   string `json:"file"`
			Level  string `json:"level"`
		}
		if json.NewDecoder(r.Body).Decode(&req) != nil {
			jsonResp(w, 400, map[string]any{"error": "invalid json"})
			return
		}
		switch req.Action {
		case "clear":
			if err := s.log.Clear(req.File); err != nil {
				jsonResp(w, 500, map[string]any{"error": err.Error()})
				return
			}
			s.log.System(logx.Info, "logs cleared", map[string]any{"file": req.File})
			jsonResp(w, 200, map[string]any{"ok": true})
		case "level":
			s.log.SetLevel(logx.ParseLevel(req.Level))
			// 持久化到配置，重启后仍生效
			s.cfg.Log.Level = req.Level
			if err := s.cfg.Save(s.cfgPath); err == nil {
				s.log.System(logx.Info, "log level set", map[string]any{"level": req.Level})
			}
			jsonResp(w, 200, map[string]any{"ok": true, "level": s.log.Level().String()})
		default:
			jsonResp(w, 400, map[string]any{"error": "unknown action"})
		}
		return
	}
	file := r.URL.Query().Get("file")
	if file == "" {
		file = "search"
	}
	lines, _ := strconv.Atoi(r.URL.Query().Get("lines"))
	ents, ok := s.log.Tail(file, lines)
	jsonResp(w, 200, map[string]any{
		"ok":      ok,
		"file":    file,
		"lines":   ents,
		"level":   s.log.Level().String(),
		"files":   s.log.Files(),
		"logPath": filepath.Join(s.logDir(), file+".log"),
	})
}

func (s *Server) logDir() string {
	d := s.cfg.Log.Dir
	if d == "" {
		return "data/logs"
	}
	if !filepath.IsAbs(d) {
		d = filepath.Join(filepath.Dir(s.cfgPath), d)
	}
	return d
}

// handleServiceReload 重新读磁盘配置并应用（丢弃未保存的修改）
func (s *Server) handleServiceReload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonResp(w, 405, map[string]any{"error": "POST required"})
		return
	}
	next, err := config.Load(s.cfgPath)
	if err != nil {
		jsonResp(w, 500, map[string]any{"error": err.Error()})
		return
	}
	s.cfg.Apply(next)
	s.log.SetLevel(logx.ParseLevel(s.cfg.Log.Level))
	s.log.SetDir(s.cfg.Log.Dir)
	s.log.SetRotation(s.cfg.Log.MaxBytes, s.cfg.Log.Backups)
	s.log.System(logx.Info, "config reloaded", map[string]any{"path": s.cfgPath})
	jsonResp(w, 200, map[string]any{"ok": true})
}

// handleServiceRestart 自我重启（保留 pid，进程替换）
func (s *Server) handleServiceRestart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonResp(w, 405, map[string]any{"error": "POST required"})
		return
	}
	s.log.System(logx.Warn, "restarting", map[string]any{"pid": os.Getpid()})
	jsonResp(w, 200, map[string]any{"ok": true, "note": "restarting"})
	exe, err := os.Executable()
	if err != nil {
		return
	}
	_ = syscall.Exec(exe, os.Args, os.Environ())
}

// handleServiceStatus 部署状态：这个进程现在跑得怎么样（运行时长/PID/版本/监听/路径）
func (s *Server) handleServiceStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonResp(w, 405, map[string]any{"error": "GET required"})
		return
	}
	jsonResp(w, 200, map[string]any{
		"pid":        os.Getpid(),
		"started_at": s.started.Format(time.RFC3339),
		"uptime_sec": int64(time.Since(s.started).Seconds()),
		"version":    BuildVersion,
		"go_version": runtime.Version(),
		"listen":     fmt.Sprintf("%s:%d", s.cfg.Bind, s.cfg.Port),
		"cfg_path":   s.cfgPath,
		"log_dir":    s.logDir(),
		"db_path":    s.cfg.Memory.DBPath,
		"log_level":  s.log.Level().String(),
		"templates":  len(s.cfg.Templates),
		"instances":  len(s.cfg.Instances),
		"pools":      len(s.cfg.ProxyPools),
	})
}

func fallbackSPA(fileServer http.Handler, sub fs.FS) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/")
		if path != "" {
			if _, err := fs.Stat(sub, path); err == nil {
				fileServer.ServeHTTP(w, r)
				return
			}
		}
		// API 路径未命中 → 404 JSON（不回落 SPA HTML，避免客户端把 HTML 当成功响应）
		if strings.HasPrefix(r.URL.Path, "/api/") {
			jsonResp(w, 404, map[string]any{"error": "not found"})
			return
		}
		// SPA 回退 index.html
		if b, err := fs.ReadFile(sub, "index.html"); err == nil {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write(b)
			return
		}
		http.NotFound(w, r)
	}
}
