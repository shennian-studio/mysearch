package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// client HTTP 客户端（复用连接，支持 token 认证）
type client struct {
	baseURL string
	token   string
	timeout int
	http    *http.Client
}

func newClient(g *global) *client {
	return &client{
		baseURL: strings.TrimRight(g.baseURL, "/"),
		token:   g.token,
		timeout: g.timeout,
		http:    &http.Client{Timeout: time.Duration(g.timeout) * time.Second},
	}
}

// do 发请求；method/path/body 语义与 HTTP API 一致
func (c *client) do(method, path string, body any) (map[string]any, error) {
	if c.http == nil {
		c.http = &http.Client{Timeout: time.Duration(c.timeout) * time.Second}
	}
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("请求体编码失败: %w", err)
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, c.baseURL+path, rdr)
	if err != nil {
		return nil, fmt.Errorf("构造请求失败: %w", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求 %s %s 失败: %w（服务是否在 %s 运行？）", method, path, err, c.baseURL)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)

	// 顶层是数组（如 /api/monitor/providers 返回数组）→ 包一层，保持输出恒为 JSON 对象
	var arrOut []any
	if err := json.Unmarshal(raw, &arrOut); err == nil {
		if resp.StatusCode >= 400 {
			return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
		}
		return map[string]any{"items": arrOut}, nil
	}

	// 非 JSON（少见）→ 原样返回
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		if resp.StatusCode >= 400 {
			return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
		}
		return map[string]any{"raw": string(raw)}, nil
	}
	if resp.StatusCode >= 400 {
		msg := ""
		if e, ok := out["error"].(string); ok {
			msg = e
		} else {
			msg = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		return out, &apiError{Status: resp.StatusCode, Msg: msg}
	}
	return out, nil
}

// apiError HTTP 错误（带状态码，便于 CLI 给出不同退出码）
type apiError struct {
	Status int
	Msg    string
}

func (e *apiError) Error() string { return e.Msg }

// emit 输出 JSON（AI 友好）
// emitFn 输出（可替换，测试捕获 stdout 结果）。
var emitFn = emit

func emit(g *global, v any) {
	var b []byte
	var err error
	if g.pretty {
		b, err = json.MarshalIndent(v, "", "  ")
	} else {
		b, err = json.Marshal(v)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "{\"error\":%q}\n", err.Error())
		os.Exit(1)
	}
	fmt.Println(string(b))
}

// emitErrFn 错误输出（可替换，测试捕获避免 os.Exit）。
var emitErrFn = emitErr

// emitErr 错误输出（统一结构）
func emitErr(code int, msg, hint string) {
	out := map[string]any{"error": msg}
	if hint != "" {
		out["hint"] = hint
	}
	b, _ := json.Marshal(out)
	fmt.Fprintln(os.Stderr, string(b))
	os.Exit(code)
}
