package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"strconv"
)

// ---------- 小工具 ----------

func queryEscape(s string) string { return url.QueryEscape(s) }

func itoa(n int) string { return strconv.Itoa(n) }

func jsonUnmarshal(raw []byte, v any) error { return json.Unmarshal(raw, v) }

// apiFail API 错误 → 统一退出码与提示
func apiFail(err error) {
	if ae, ok := err.(*apiError); ok {
		hint := ""
		switch {
		case ae.Status == 404:
			hint = "确认端点是否存在，或服务是否为目标版本"
		case ae.Status == 405:
			hint = "该端点要求特定 HTTP 方法"
		case ae.Status >= 500:
			hint = "查看服务端日志: mysearch-cli logs --tail 50"
		}
		emitErrFn(1, ae.Msg, hint)
		return
	}
	emitErrFn(1, err.Error(), "")
}

func init() {
	// ---------- 健康/状态 ----------
	register(&command{
		Name:  "health",
		Short: "健康检查（存活探针 + 鉴权自检）",
		Usage: `mysearch-cli health

同时检查两件事：
  /healthz    存活探针（豁免鉴权，任何人都能探活）
  /api/status 鉴权自检（需要 token；token 错误会返回 401 → 本命令失败）

输出示例:
  {"alive":true,"auth_ok":true,"ok":true,"version":"v0.1.0","pid":123}`,
		Run: func(g *global, args []string) {
			c := newClient(g)
			alive, err := c.do("GET", "/healthz", nil)
			if err != nil {
				apiFail(err)
			}
			out := map[string]any{"alive": true}
			for k, v := range alive {
				out[k] = v
			}
			// 鉴权自检：受保护的端点能通 = token 正确
			if st, err := c.do("GET", "/api/status", nil); err == nil {
				out["auth_ok"] = true
				if v, ok := st["ok"]; ok {
					out["ok"] = v
				}
			} else {
				out["auth_ok"] = false
				out["auth_error"] = err.Error()
			}
			emitFn(g, out)
		},
	})

	register(&command{
		Name:  "status",
		Short: "运行状态（网关/进程/配置路径）",
		Usage: `mysearch-cli status`,
		Run: func(g *global, args []string) {
			res, err := newClient(g).do("GET", "/api/service/status", nil)
			if err != nil {
				apiFail(err)
			}
			emitFn(g, res)
		},
	})

	// ---------- 运维动作 ----------
	register(&command{
		Name:  "service",
		Short: "服务控制（reload/restart/status）",
		Usage: `mysearch-cli service reload     # 重载配置（实例/模板/代理池热更新）
  mysearch-cli service restart    # 重启网关
  mysearch-cli service status     # 进程状态`,
		Run: func(g *global, args []string) {
			if len(args) == 0 {
				failHint(2, "缺少子命令", "可用: reload / restart / status")
			}
			c := newClient(g)
			switch args[0] {
			case "reload":
				res, err := c.do("POST", "/api/service/reload", map[string]any{})
				if err != nil {
					apiFail(err)
				}
				emitFn(g, res)
			case "restart":
				res, err := c.do("POST", "/api/service/restart", map[string]any{})
				if err != nil {
					apiFail(err)
				}
				emitFn(g, res)
			case "status":
				res, err := c.do("GET", "/api/service/status", nil)
				if err != nil {
					apiFail(err)
				}
				emitFn(g, res)
			default:
				fail(2, "未知 service 子命令: %s", args[0])
			}
		},
	})

	// ---------- moli 浏览器管理 ----------
	register(&command{
		Name:  "moli",
		Short: "moli 真浏览器管理（status/start/stop/restart/enforce/instances/test）",
		Usage: `mysearch-cli moli status              # 可执行检测 + 版本 + 进程内存
  mysearch-cli moli start|stop|restart  # serve 生命周期
  mysearch-cli moli enforce            # 立即施限（tab 超限 / RSS 超限）
  mysearch-cli moli instances          # SearXNG 聚合实例表
  mysearch-cli moli test --url URL --mode direct|mihomo|ech`,
		Run: func(g *global, args []string) {
			if len(args) == 0 {
				failHint(2, "缺少子命令", "可用: status / start / stop / restart / enforce / instances / test")
			}
			c := newClient(g)
			switch args[0] {
			case "status":
				res, err := c.do("GET", "/api/moli/status", nil)
				if err != nil {
					apiFail(err)
				}
				emitFn(g, res)
			case "start", "stop", "restart":
				res, err := c.do("POST", "/api/moli/control?action="+args[0], map[string]any{})
				if err != nil {
					apiFail(err)
				}
				emitFn(g, res)
			case "enforce":
				res, err := c.do("POST", "/api/moli/enforce", map[string]any{})
				if err != nil {
					apiFail(err)
				}
				emitFn(g, res)
			case "instances":
				res, err := c.do("GET", "/api/searxng/instances", nil)
				if err != nil {
					apiFail(err)
				}
				emitFn(g, res)
			case "test":
				fs := parseFlags(args[1:])
				body := map[string]any{
					"url":  fs.get("url", ""),
					"mode": fs.get("mode", "direct"),
				}
				if q := fs.get("query", ""); q != "" {
					body["query"] = q
				}
				res, err := c.do("POST", "/api/searxng/test", body)
				if err != nil {
					apiFail(err)
				}
				emitFn(g, res)
			default:
				fail(2, "未知 moli 子命令: %s", args[0])
			}
		},
	})

	// ---------- 监控 ----------
	register(&command{
		Name:  "monitor",
		Short: "监控数据（overview/providers/blocks/lib/memory/processes）",
		Usage: `mysearch-cli monitor overview    # 请求计数/成功率/状态块
  mysearch-cli monitor providers   # 供应商健康与冷却
  mysearch-cli monitor blocks      # 熔断/封禁记录
  mysearch-cli monitor lib         # 搜索库监控
  mysearch-cli monitor memory      # 记忆库监控
  mysearch-cli monitor processes   # 系统进程内存`,
		Run: func(g *global, args []string) {
			if len(args) == 0 {
				failHint(2, "缺少子命令", "可用: overview / providers / blocks / lib / memory / processes")
			}
			path := "/api/monitor/" + args[0]
			if args[0] == "processes" {
				path = "/api/memory/processes"
			}
			res, err := newClient(g).do("GET", path, nil)
			if err != nil {
				apiFail(err)
			}
			emitFn(g, res)
		},
	})

	// ---------- 日志 ----------
	register(&command{
		Name:  "logs",
		Short: "JSONL 搜索日志",
		Usage: `mysearch-cli logs [--tail N] [--file NAME]`,
		Run: func(g *global, args []string) {
			fs := parseFlags(args)
			path := "/api/logs"
			q := []string{}
			if n := fs.intVal("tail", 0); n > 0 {
				q = append(q, "tail="+itoa(n))
			}
			if f := fs.get("file", ""); f != "" {
				q = append(q, "file="+queryEscape(f))
			}
			if len(q) > 0 {
				path += "?" + joinQuery(q)
			}
			res, err := newClient(g).do("GET", path, nil)
			if err != nil {
				apiFail(err)
			}
			emitFn(g, res)
		},
	})

	// ---------- 配置与模板 ----------
	register(&command{
		Name:  "config",
		Short: "查看配置（settings 完整 / config 快照）",
		Usage: `mysearch-cli config            # 完整设置（模板/实例/代理池/Web 偏好）
  mysearch-cli config snapshot   # 运行时配置快照`,
		Run: func(g *global, args []string) {
			path := "/api/settings"
			if len(args) > 0 && args[0] == "snapshot" {
				path = "/api/config"
			}
			res, err := newClient(g).do("GET", path, nil)
			if err != nil {
				apiFail(err)
			}
			emitFn(g, res)
		},
	})

	register(&command{
		Name:  "templates",
		Short: "模板清单",
		Usage: `mysearch-cli templates`,
		Run: func(g *global, args []string) {
			res, err := newClient(g).do("GET", "/api/templates", nil)
			if err != nil {
				apiFail(err)
			}
			emitFn(g, res)
		},
	})

	// ---------- 代理池 ----------
	register(&command{
		Name:  "proxy",
		Short: "代理池操作（preview/import/test）",
		Usage: `mysearch-cli proxy preview --file mihomo.yaml   # 预览 listeners（不写任何东西）
  mysearch-cli proxy import  --file mihomo.yaml   # 创建成代理池（只改 mysearch 配置）
  mysearch-cli proxy test    --url http://127.0.0.1:7890  # 连通性测试`,
		Run: func(g *global, args []string) {
			if len(args) == 0 {
				failHint(2, "缺少子命令", "可用: preview / import / test")
			}
			c := newClient(g)
			fs := parseFlags(args[1:])
			switch args[0] {
			case "preview", "import":
				body := map[string]any{
					"mode":    fs.get("mode", "local"),
					"prefix":  fs.get("prefix", ""),
					"replace": fs.boolVal("replace"),
				}
				if f := fs.get("file", ""); f != "" {
					raw, err := os.ReadFile(f)
					if err != nil {
						fail(2, "读取文件失败: %v", err)
					}
					body["content"] = string(raw)
					body["mode"] = "file"
				} else {
					body["path"] = fs.get("path", "/etc/mihomo/config.yaml")
				}
				res, err := c.do("POST", "/api/proxy/mihomo/"+args[0], body)
				if err != nil {
					apiFail(err)
				}
				emitFn(g, res)
			case "test":
				body := map[string]any{"proxyUrl": fs.get("url", "")}
				if n := fs.intVal("timeout", 8000); n > 0 {
					body["timeoutMs"] = n
				}
				res, err := c.do("POST", "/api/proxy/test", body)
				if err != nil {
					apiFail(err)
				}
				emitFn(g, res)
			default:
				fail(2, "未知 proxy 子命令: %s", args[0])
			}
		},
	})
}

func joinQuery(q []string) string {
	out := ""
	for i, s := range q {
		if i > 0 {
			out += "&"
		}
		out += s
	}
	return out
}

var _ = fmt.Sprintf
