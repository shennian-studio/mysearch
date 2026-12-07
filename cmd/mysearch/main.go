// mysearch：JSON-first、带记忆层的多 provider 元搜索网关。
// 单二进制部署，React 前端通过 embed 内嵌。
package main

import (
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"mysearch/internal/config"
	"mysearch/internal/memory"
	"mysearch/internal/server"
)

//go:embed web
var webFS embed.FS

func main() {
	cfgPath := flag.String("config", "config.json", "config file path")
	port := flag.Int("port", 0, "override port")
	flag.Parse()

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	if *port > 0 {
		cfg.Port = *port
	}
	ensureDefaultTemplates(cfg)

	// 记忆层
	dbPath := cfg.Memory.DBPath
	if !filepath.IsAbs(dbPath) {
		// 相对 config 文件目录
		dbPath = filepath.Join(filepath.Dir(*cfgPath), dbPath)
	}
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		log.Fatalf("mkdir data: %v", err)
	}
	store, err := memory.Open(dbPath)
	if err != nil {
		log.Fatalf("open memory: %v", err)
	}
	defer store.Close()

	gw := server.NewGateway(cfg, store)

	// 内嵌前端：webFS 根目录是 web/，取 web/dist 子目录
	var web fs.FS
	if sub, err := fs.Sub(webFS, "web/dist"); err == nil {
		web = sub
	}
	srv := server.New(cfg, gw, web)

	addr := fmt.Sprintf("%s:%d", cfg.Bind, cfg.Port)
	log.Printf("mysearch listening on %s (memory=%s)", addr, dbPath)
	if err := http.ListenAndServe(addr, srv.Handler()); err != nil {
		log.Fatal(err)
	}
}

// ensureDefaultTemplates 首次启动时写入默认供应商模板（通用搜索引擎 + SearXNG）
func ensureDefaultTemplates(cfg *config.Config) {
	defs := []struct {
		name, kind, label, upstream, keyURL, help string
		noAuth, optional                          bool
		fields                                    []config.Field
	}{
		{"duckduckgo", "duckduckgo", "DuckDuckGo", "", "https://duckduckgo.com", "匿名 HTML 搜索，免 key", true, false, nil},
		{"bing", "bing", "Bing", "", "https://www.bing.com", "Bing HTML 搜索，免 key", true, false, nil},
		{"searxng", "searxng", "SearXNG", "", "https://searx.space", "元搜索，双 feed 实例池，429 多", true, false,
			[]config.Field{{Key: "instances", Label: "实例覆盖（逗号分隔）", Help: "留空用默认双 feed 实例池"}}},
		{"firecrawl", "firecrawl", "Firecrawl", "", "https://firecrawl.dev", "keyless 免 key（每 IP 每日限额）", true, true, nil},
		{"tavily", "tavily", "Tavily", "", "https://tavily.com", "keyless 免 key / 有 key 1000 credits/月", true, true, nil},
		{"exa", "exa", "Exa", "", "https://exa.ai", "匿名 MCP 免 key / 有 key RESTful 语义搜索", true, true, nil},
		{"parallel", "parallel", "Parallel", "", "https://parallel.ai", "匿名 MCP 免 key，自带索引+长摘录", true, true, nil},
		{"brave", "brave", "Brave Search", "", "https://brave.com/search/api/", "独立索引，需 key 2000 次/月", false, false, nil},
		{"serper", "serper", "Serper", "", "https://serper.dev/", "Google 结果 JSON，需 key，注册送 2500 次", false, false, nil},
		{"diffbot", "diffbot", "Diffbot", "", "https://diffbot.com/pricing", "独立爬取索引，需 token 10000 credits/月", false, false, nil},
		{"google-pse", "google-pse", "Google PSE", "", "https://programmablesearchengine.google.com/", "Google 自定义搜索，需 key+cx", false, false,
			[]config.Field{{Key: "cx", Label: "搜索引擎 ID (cx)", Required: true}}},
	}
	changed := false
	for _, d := range defs {
		if _, ok := cfg.Templates[d.name]; ok {
			continue
		}
		cfg.Templates[d.name] = &config.Template{
			Name: d.name, Type: d.kind, Label: d.label, Upstream: d.upstream,
			NoAuth: d.noAuth, OptionalKey: d.optional, KeyURL: d.keyURL, Help: d.help,
			Fields: d.fields, Enabled: true,
		}
		cfg.Instances = append(cfg.Instances, &config.Instance{
			ID: d.name + "-1", Template: d.name, Name: d.label, Enabled: true,
		})
		changed = true
	}
	if changed {
		if err := cfg.Save("config.json"); err != nil {
			log.Printf("save default config: %v", err)
		}
	}
}
