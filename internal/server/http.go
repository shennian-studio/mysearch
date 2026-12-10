package server

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"strings"

	"mysearch/internal/config"
	msmcp "mysearch/internal/mcp"
)

// Server HTTP 服务器
type Server struct {
	gw      *Gateway
	cfg     *config.Config
	cfgPath string // 实际配置文件路径，保存时用它而不是硬编码 "config.json"
	mcpH    http.HandlerFunc
	web     fs.FS
}

func New(cfg *config.Config, gw *Gateway, web fs.FS) *Server {
	tmpls := cfg.TemplateNames()
	return &Server{gw: gw, cfg: cfg, cfgPath: "config.json", mcpH: msmcp.Handler(gw, tmpls), web: web}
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
	mux.HandleFunc("/api/knowledge", s.handleKnowledge)
	mux.HandleFunc("/api/memory/recent", s.handleRecent)
	mux.HandleFunc("/api/memory/import", s.handleMemoryImport)
	mux.HandleFunc("/api/settings", s.handleSettings)
	mux.HandleFunc("/api/status", s.handleStatus)
	mux.HandleFunc("/api/monitor/overview", s.handleOverview)
	mux.HandleFunc("/api/monitor/blocks", s.handleBlocks)
	mux.HandleFunc("/api/monitor/providers", s.handleProviderStats)
	mux.HandleFunc("/api/monitor/memory", s.handleMemory)
	mux.HandleFunc("/api/templates", s.handleTemplates)
	mux.HandleFunc("/api/proxy/", s.handleProxy)
	mux.HandleFunc("/mcp", s.mcpH)

	// 前端静态（embed，由 main 传入）
	if s.web != nil {
		fileServer := http.FileServer(http.FS(s.web))
		mux.Handle("/", fallbackSPA(fileServer, s.web))
	}
	return mux
}

func jsonResp(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func (s *Server) handleConfig(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		jsonResp(w, 200, map[string]any{
			"bind": s.cfg.Bind, "port": s.cfg.Port, "token": s.cfg.Token,
			"default": s.cfg.Default, "strategy": s.cfg.Strategy,
			// cooldownMs 必须返回：前端保存配置时会把整个对象回传，
			// 漏掉它会把全局冷却时长冲成 0
			"cooldownMs": s.cfg.CooldownMs,
			"templates":  s.cfg.Templates,
			"instances":  s.cfg.Instances, "proxyPools": s.cfg.ProxyPools,
			"memory": s.cfg.Memory,
		})
	case http.MethodPost:
		var next config.Config
		if json.NewDecoder(r.Body).Decode(&next) != nil {
			jsonResp(w, 400, map[string]any{"error": "invalid json"})
			return
		}
		// 就地合并，保留同一指针，Gateway 才能立刻读到新配置
		s.cfg.Apply(&next)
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
	out, err := s.gw.Search(req.Query, req.Provider, req.MaxResults, req.Fresh)
	if err != nil {
		jsonResp(w, 200, map[string]any{"error": err.Error(), "results": []any{}})
		return
	}
	jsonResp(w, 200, out)
}

func (s *Server) handleKnowledge(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	if q == "" && r.Method == http.MethodPost {
		var req struct{ Query string `json:"query"` }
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

func (s *Server) handleRecent(w http.ResponseWriter, r *http.Request) {
	// 直接访问 store 的 Recent 需要 Gateway 暴露；这里通过 KnowledgeSearch("") 拿概览不行，
	// 简化：用 knowledge 空查询返回最近。后续可专门暴露。
	jsonResp(w, 200, map[string]any{"note": "use /api/knowledge?q= for memory browse"})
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
	c := s.cfg
	switch r.Method {
	case http.MethodGet:
		jsonResp(w, 200, map[string]any{
			"bind":       c.Bind,
			"port":       c.Port,
			"token":      c.Token,
			"default":    c.Default,
			"strategy":   c.Strategy,
			"cooldownMs": c.CooldownMs,
			"memory": map[string]any{
				"dbPath":         c.Memory.DBPath,
				"confidenceMin":  c.Memory.ConfidenceMin,
				"maxResults":     c.Memory.MaxResults,
				"scoreThreshold": c.Memory.ScoreThreshold,
			},
		})
	case http.MethodPost:
		var req struct {
			Bind       string `json:"bind"`
			Port       int    `json:"port"`
			Token      string `json:"token"`
			Default    string `json:"default"`
			Strategy   string `json:"strategy"`
			CooldownMs int    `json:"cooldownMs"`
			Memory     struct {
				DBPath         string `json:"dbPath"`
				ConfidenceMin  int    `json:"confidenceMin"`
				MaxResults     int    `json:"maxResults"`
				ScoreThreshold int    `json:"scoreThreshold"`
			} `json:"memory"`
		}
		if json.NewDecoder(r.Body).Decode(&req) != nil {
			jsonResp(w, 400, map[string]any{"error": "invalid json"})
			return
		}
		c.Bind = req.Bind
		c.Port = req.Port
		c.Token = req.Token
		c.Default = req.Default
		c.Strategy = req.Strategy
		c.CooldownMs = req.CooldownMs
		c.Memory.DBPath = req.Memory.DBPath
		c.Memory.ConfidenceMin = req.Memory.ConfidenceMin
		c.Memory.MaxResults = req.Memory.MaxResults
		c.Memory.ScoreThreshold = req.Memory.ScoreThreshold
		if err := c.Save(s.cfgPath); err != nil {
			jsonResp(w, 500, map[string]any{"error": err.Error()})
			return
		}
		jsonResp(w, 200, map[string]any{"ok": true})
	default:
		jsonResp(w, 405, map[string]any{"error": "GET or POST required"})
	}
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	st := s.gw.Status()
	if count, err := s.gw.MemoryCount(); err == nil {
		st["memory_count"] = count
	}
	jsonResp(w, 200, st)
}

func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	jsonResp(w, 200, s.gw.MonitorOverview())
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

func fallbackSPA(fileServer http.Handler, sub fs.FS) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/")
		if path != "" {
			if _, err := fs.Stat(sub, path); err == nil {
				fileServer.ServeHTTP(w, r)
				return
			}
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
