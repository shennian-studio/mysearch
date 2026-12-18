package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// mcpCall 调 MCP JSON-RPC
func mcpCall(g *global, method string, params map[string]any) (map[string]any, error) {
	body := map[string]any{"jsonrpc": "2.0", "id": 1, "method": method}
	if params != nil {
		body["params"] = params
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("请求编码失败: %w", err)
	}
	req, err := http.NewRequest("POST", strings.TrimRight(g.baseURL, "/")+"/mcp", bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("构造请求失败: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if g.token != "" {
		req.Header.Set("Authorization", "Bearer "+g.token)
	}
	c := &client{baseURL: g.baseURL, token: g.token, timeout: g.timeout, http: &http.Client{}}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("MCP 请求失败: %w（服务是否在 %s 运行？）", err, g.baseURL)
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("MCP 响应解析失败: %w", err)
	}
	if e, ok := out["error"]; ok {
		return nil, fmt.Errorf("MCP 错误: %v", e)
	}
	res, _ := out["result"].(map[string]any)
	if res == nil {
		return out, nil
	}
	return res, nil
}

func init() {
	// ---------- MCP：列工具 ----------
	register(&command{
		Name:  "mcp-tools",
		Short: "列出 MCP 工具（tools/list）",
		Usage: `mysearch-cli mcp-tools`,
		Run: func(g *global, args []string) {
			res, err := mcpCall(g, "tools/list", nil)
			if err != nil {
				emitErr(1, err.Error(), "")
			}
			emitFn(g, res)
		},
	})

	// ---------- MCP：调工具 ----------
	register(&command{
		Name:  "mcp",
		Short: "调用 MCP 工具（tools/call）",
		Usage: `mysearch-cli mcp <tool_name> [--arg:key=value ...]

示例:
  mysearch-cli mcp search_all --arg:query="golang 教程"
  mysearch-cli mcp search_baidu-moli --arg:query="golang" --arg:max_results=3
  mysearch-cli mcp lib_search --arg:query="golang"
  mysearch-cli mcp search_all --arg-json:max_results=5

参数语法：--arg:key=value（字符串，可重复不同 key）；--arg-json:key=<json>（任意类型）。
可用工具: mysearch-cli mcp-tools`,
		Run: func(g *global, args []string) {
			if len(args) == 0 {
				failHint(2, "缺少工具名", "用法: mysearch-cli mcp <tool_name> [--arg key=value]；工具列表: mysearch-cli mcp-tools")
			}
			tool := args[0]
			fs := parseFlags(args[1:])
			arguments := map[string]any{}
			for k, v := range fs.vals {
				if strings.HasPrefix(k, "arg-json:") {
					key := strings.TrimPrefix(k, "arg-json:")
					var parsed any
					if err := json.Unmarshal([]byte(v), &parsed); err != nil {
						fail(2, "--arg-json:%s 值不是合法 JSON: %v", key, err)
					}
					arguments[key] = parsed
					continue
				}
				if strings.HasPrefix(k, "arg:") {
					key := strings.TrimPrefix(k, "arg:")
					arguments[key] = v
				}
			}
			res, err := mcpCall(g, "tools/call", map[string]any{
				"name":      tool,
				"arguments": arguments,
			})
			if err != nil {
				emitErr(1, err.Error(), "")
			}
			emitFn(g, res)
		},
	})
}
