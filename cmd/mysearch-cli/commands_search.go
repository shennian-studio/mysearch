package main

import (
	"os"
	"strconv"
	"strings"
)

// boolFlagKeys 布尔型 flag（取值 true，不消费下一个参数）
var boolFlagKeys = map[string]bool{
	"fresh": true, "replace": true, "pretty": true, "verbose": true, "force": true,
	"dry-run": true, "off": true, "all": true, "confirm-rebuild": true,
}

// flagSet 极简 flag 解析（支持 --key value、--key=value、--key:v 重复键）
type flagSet struct {
	vals map[string]string
	rest []string
}

func parseFlags(args []string) *flagSet {
	fs := &flagSet{vals: map[string]string{}}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if strings.HasPrefix(a, "--") {
			body := strings.TrimPrefix(a, "--")
			key, val := body, ""
			hasVal := false
			if idx := strings.Index(body, "="); idx >= 0 {
				key, val, hasVal = body[:idx], body[idx+1:], true
			} else if idx := strings.Index(body, ":"); idx >= 0 {
				key, val, hasVal = body[:idx], body[idx+1:], true
			}
			if !hasVal {
				// 布尔 flag 不消费后续位置参数（--fresh query → fresh=true, query 是位置参数）
				if boolFlagKeys[key] {
					val = "true"
				} else if i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
					val, hasVal = args[i+1], true
					i++
				} else {
					val = "true"
				}
			}
			// 重复键用 | 连接（供 --arg:key=v 多次传参）
			if prev, ok := fs.vals[key]; ok && prev != "" {
				fs.vals[key] = prev + "|" + val
			} else {
				fs.vals[key] = val
			}
			continue
		}
		fs.rest = append(fs.rest, a)
	}
	return fs
}

func (f *flagSet) get(key, def string) string {
	if v, ok := f.vals[key]; ok {
		return v
	}
	return def
}

func (f *flagSet) intVal(key string, def int) int {
	if v, ok := f.vals[key]; ok {
		if n, err := parseInt(v); err == nil {
			return n
		}
	}
	return def
}

func (f *flagSet) boolVal(key string) bool {
	v, ok := f.vals[key]
	if !ok {
		return false
	}
	return v == "" || v == "true" || v == "1" || v == "yes"
}

func init() {
	// ---------- 搜索 ----------
	register(&command{
		Name:  "search",
		Short: "执行搜索（搜索库优先，未命中走上游）",
		Usage: `mysearch-cli search <query> [--provider NAME] [--max N] [--fresh] [--timeout SEC]

示例:
  mysearch-cli search "golang 教程"
  mysearch-cli search "golang 教程" --provider baidu-moli --max 5
  mysearch-cli search "golang 教程" --fresh        # 跳过搜索库直连上游`,
		Run: func(g *global, args []string) {
			fs := parseFlags(args)
			if len(fs.rest) == 0 {
				failHint(2, "缺少查询词", "用法: mysearch-cli search <query> [--provider NAME] [--max N] [--fresh]")
			}
			body := map[string]any{"query": strings.Join(fs.rest, " ")}
			if v := fs.get("provider", ""); v != "" {
				body["provider"] = v
			}
			body["max_results"] = fs.intVal("max", 10)
			if fs.boolVal("fresh") {
				body["fresh"] = true
			}
			res, err := newClient(g).do("POST", "/api/search", body)
			if err != nil {
				apiFail(err)
			}
			emitFn(g, res)
		},
	})

	// ---------- 搜索库 ----------
	register(&command{
		Name:  "lib",
		Short: "搜索库查询（只查本地库，不走上游）",
		Usage: `mysearch-cli lib search <query> [--max N]
  mysearch-cli lib stats
  mysearch-cli lib dedup [--dry-run]
  mysearch-cli lib delete --hash HASH
  mysearch-cli lib import --file results.json
  mysearch-cli lib purge [--query Q] [--provider P] [--before TS] [--dry-run]
  mysearch-cli lib vacuum
  mysearch-cli lib resync
  mysearch-cli lib shape
  mysearch-cli lib facets [--limit N] [--provider P]
  mysearch-cli lib rules
  mysearch-cli lib rule-save --name N [--query Q] [--provider P] [--title-like T] [--note M]
  mysearch-cli lib rule-rm --name N
  mysearch-cli lib rule-toggle --name N [--off]
  mysearch-cli lib preview [--all]
  mysearch-cli lib apply --name N [--dry-run]
  mysearch-cli lib index-stats
  mysearch-cli lib journal-mode`,
		Run: func(g *global, args []string) {
			if len(args) == 0 {
				failHint(2, "缺少子命令", "可用: search / stats / dedup / delete / import / purge / vacuum / resync / shape / facets / rules / rule-save / rule-rm / rule-toggle / preview / apply / index-stats / journal-mode")
			}
			c := newClient(g)
			switch args[0] {
			case "search":
				fs := parseFlags(args[1:])
				if len(fs.rest) == 0 {
					failHint(2, "缺少查询词", "用法: mysearch-cli lib search <query>")
				}
				q := strings.Join(fs.rest, " ")
				res, err := c.do("GET", "/api/lib?q="+queryEscape(q)+"&max="+itoa(fs.intVal("max", 10)), nil)
				if err != nil {
					apiFail(err)
				}
				emitFn(g, res)
			case "stats":
				res, err := c.do("GET", "/api/monitor/lib", nil)
				if err != nil {
					apiFail(err)
				}
				emitFn(g, res)
			case "dedup":
				fs := parseFlags(args[1:])
				path := "/api/lib/dedup"
				if fs.boolVal("dry-run") {
					path += "?dry_run=1"
				}
				res, err := c.do("POST", path, map[string]any{})
				if err != nil {
					apiFail(err)
				}
				emitFn(g, res)
			case "purge":
				fs := parseFlags(args[1:])
				body := map[string]any{}
				if v := fs.get("query", ""); v != "" {
					body["query"] = v
				}
				if v := fs.get("provider", ""); v != "" {
					body["provider"] = v
				}
				if v := fs.get("source-type", ""); v != "" {
					body["source_type"] = v
				}
				if v := fs.get("url-prefix", ""); v != "" {
					body["url_prefix"] = v
				}
				if v := fs.get("title-like", ""); v != "" {
					body["title_like"] = v
				}
				if v := fs.get("before", ""); v != "" {
					n, err := strconv.ParseInt(v, 10, 64)
					if err != nil {
						failHint(2, "--before 需为 Unix 毫秒时间戳", "例: --before 1766400000000")
					}
					body["before"] = n
				}
				if v := fs.get("after", ""); v != "" {
					n, err := strconv.ParseInt(v, 10, 64)
					if err != nil {
						failHint(2, "--after 需为 Unix 毫秒时间戳", "例: --after 1766400000000")
					}
					body["after"] = n
				}
				if len(body) == 0 {
					failHint(2, "缺少清理条件", "用法: mysearch-cli lib purge --query test [--dry-run]（无条件会清空整库，已拒绝）")
				}
				path := "/api/lib/purge"
				if fs.boolVal("dry-run") {
					path += "?dry_run=1"
				}
				res, err := c.do("POST", path, body)
				if err != nil {
					apiFail(err)
				}
				emitFn(g, res)
			case "vacuum":
				res, err := c.do("POST", "/api/lib/vacuum", map[string]any{})
				if err != nil {
					apiFail(err)
				}
				emitFn(g, res)
			case "resync":
				fs := parseFlags(args[1:])
				// resync 会补建缺失文档 = 重建，实测 8363 行约 265 秒。
				// 这是唯一的重建入口，必须显式确认，避免顺手跑出一个分钟级操作。
				if !fs.boolVal("confirm-rebuild") {
					failHint(2, "resync 会重建索引，需要确认",
						"重建是分钟级操作（8363 行约 265 秒）。确认要跑请加 --confirm-rebuild\n"+
							"  只想清理残留不重建：重启服务即可（启动只做增量清理，不补建）")
				}
				res, err := c.do("POST", "/api/lib/resync", map[string]any{})
				if err != nil {
					apiFail(err)
				}
				emitFn(g, res)
			case "shape":
				res, err := c.do("GET", "/api/lib/shape", nil)
				if err != nil {
					apiFail(err)
				}
				emitFn(g, res)
			case "facets":
				fs := parseFlags(args[1:])
				path := "/api/lib/facets"
				var qs []string
				if v := fs.get("limit", ""); v != "" {
					qs = append(qs, "limit="+v)
				}
				if v := fs.get("provider", ""); v != "" {
					qs = append(qs, "provider="+queryEscape(v))
				}
				if len(qs) > 0 {
					path += "?" + strings.Join(qs, "&")
				}
				res, err := c.do("GET", path, nil)
				if err != nil {
					apiFail(err)
				}
				emitFn(g, res)
			case "rules":
				res, err := c.do("GET", "/api/lib/rules", nil)
				if err != nil {
					apiFail(err)
				}
				emitFn(g, res)
			case "rule-save":
				fs := parseFlags(args[1:])
				name := fs.get("name", "")
				if name == "" {
					failHint(2, "缺少 --name", "用法: mysearch-cli lib rule-save --name 我的规则 --query test")
				}
				f := map[string]any{}
				if v := fs.get("query", ""); v != "" {
					f["query"] = v
				}
				if v := fs.get("provider", ""); v != "" {
					f["provider"] = v
				}
				if v := fs.get("source-type", ""); v != "" {
					f["source_type"] = v
				}
				if v := fs.get("url-prefix", ""); v != "" {
					f["url_prefix"] = v
				}
				if v := fs.get("title-like", ""); v != "" {
					f["title_like"] = v
				}
				if v := fs.get("before", ""); v != "" {
					n, err := strconv.ParseInt(v, 10, 64)
					if err != nil {
						failHint(2, "--before 需为 Unix 毫秒时间戳", "例: --before 1766400000000")
					}
					f["before"] = n
				}
				if v := fs.get("after", ""); v != "" {
					n, err := strconv.ParseInt(v, 10, 64)
					if err != nil {
						failHint(2, "--after 需为 Unix 毫秒时间戳", "例: --after 1766400000000")
					}
					f["after"] = n
				}
				if len(f) == 0 {
					failHint(2, "缺少过滤条件", "规则必须带至少一个条件（引擎不做无差别清理）。例: --query test")
				}
				body := map[string]any{"name": name, "filter": f, "enabled": !fs.boolVal("off")}
				if v := fs.get("note", ""); v != "" {
					body["note"] = v
				}
				res, err := c.do("POST", "/api/lib/rules", body)
				if err != nil {
					apiFail(err)
				}
				emitFn(g, res)
			case "rule-rm":
				fs := parseFlags(args[1:])
				name := fs.get("name", "")
				if name == "" {
					failHint(2, "缺少 --name", "用法: mysearch-cli lib rule-rm --name 我的规则")
				}
				res, err := c.do("DELETE", "/api/lib/rules?name="+queryEscape(name), nil)
				if err != nil {
					apiFail(err)
				}
				emitFn(g, res)
			case "rule-toggle":
				fs := parseFlags(args[1:])
				name := fs.get("name", "")
				if name == "" {
					failHint(2, "缺少 --name", "用法: mysearch-cli lib rule-toggle --name 我的规则 [--off]")
				}
				en := "0"
				if !fs.boolVal("off") {
					en = "1"
				}
				res, err := c.do("PATCH", "/api/lib/rules?name="+queryEscape(name)+"&enabled="+en, nil)
				if err != nil {
					apiFail(err)
				}
				emitFn(g, res)
			case "preview":
				fs := parseFlags(args[1:])
				body := map[string]any{"only_enabled": !fs.boolVal("all")}
				res, err := c.do("POST", "/api/lib/rules/preview", body)
				if err != nil {
					apiFail(err)
				}
				emitFn(g, res)
			case "apply":
				fs := parseFlags(args[1:])
				name := fs.get("name", "")
				if name == "" {
					failHint(2, "缺少 --name", "用法: mysearch-cli lib apply --name 我的规则 [--dry-run]")
				}
				path := "/api/lib/rules/apply?name=" + queryEscape(name)
				if fs.boolVal("dry-run") {
					path += "&dry_run=1"
				}
				res, err := c.do("POST", path, map[string]any{})
				if err != nil {
					apiFail(err)
				}
				emitFn(g, res)
			case "delete":
				fs := parseFlags(args[1:])
				h := fs.get("hash", "")
				if h == "" && len(fs.rest) > 0 {
					h = fs.rest[0]
				}
				if h == "" {
					failHint(2, "缺少 --hash", "用法: mysearch-cli lib delete --hash <content_hash>")
				}
				res, err := c.do("DELETE", "/api/lib?content_hash="+queryEscape(h), nil)
				if err != nil {
					apiFail(err)
				}
				emitFn(g, res)
			case "import":
				fs := parseFlags(args[1:])
				file := fs.get("file", "")
				if file == "" {
					failHint(2, "缺少 --file", "用法: mysearch-cli lib import --file results.json（内容为 {\"query\":...,\"results\":[...]} 数组）")
				}
				raw, err := os.ReadFile(file)
				if err != nil {
					fail(2, "读取文件失败: %v", err)
				}
				var payload any
				if err := jsonUnmarshal(raw, &payload); err != nil {
					fail(2, "JSON 解析失败: %v", err)
				}
				res, err := c.do("POST", "/api/lib/import-items", payload)
				if err != nil {
					apiFail(err)
				}
				emitFn(g, res)
			case "index-stats":
				res, err := c.do("GET", "/api/lib/index-stats", nil)
				if err != nil {
					apiFail(err)
				}
				emitFn(g, res)
			case "journal-mode":
				res, err := c.do("GET", "/api/lib/journal-mode", nil)
				if err != nil {
					apiFail(err)
				}
				emitFn(g, res)
			default:
				fail(2, "未知 lib 子命令: %s", args[0])
			}
		},
	})

	// ---------- 知识库 ----------
	register(&command{
		Name:  "knowledge",
		Short: "本地知识库检索（不访问上游）",
		Usage: `mysearch-cli knowledge <query> [--max N]`,
		Run: func(g *global, args []string) {
			fs := parseFlags(args)
			if len(fs.rest) == 0 {
				failHint(2, "缺少查询词", "用法: mysearch-cli knowledge <query>")
			}
			q := strings.Join(fs.rest, " ")
			res, err := newClient(g).do("GET", "/api/knowledge?q="+queryEscape(q)+"&max="+itoa(fs.intVal("max", 10)), nil)
			if err != nil {
				apiFail(err)
			}
			emitFn(g, res)
		},
	})

	// ---------- 抓正文 ----------
	register(&command{
		Name:  "fetch",
		Short: "抓取 URL 正文（moli 真浏览器渲染，只返回不存储）",
		Usage: `mysearch-cli fetch <url> [--chars N]

注意：单发请求，不走 serve 复用；不写入搜索库。`,
		Run: func(g *global, args []string) {
			fs := parseFlags(args)
			if len(fs.rest) == 0 {
				failHint(2, "缺少 URL", "用法: mysearch-cli fetch <url>")
			}
			res, err := newClient(g).do("POST", "/api/webfetch", map[string]any{"url": fs.rest[0]})
			if err != nil {
				apiFail(err)
			}
			if txt, ok := res["text"].(string); ok {
				if n := fs.intVal("chars", 0); n > 0 && len(txt) > n {
					res["text"] = txt[:n]
					res["truncated"] = true
				}
			}
			emitFn(g, res)
		},
	})
}
