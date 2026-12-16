// Package moli — cdp.go：moli serve 的 CDP 会话抓取。
//
// 与 CLI fetch（每次一次性进程）不同，CDP fetch 连 moli serve 的 CDP target WebSocket，
// 经常驻浏览器会话抓取：
//   - cookie 复用：browser 会话保留 cookie，不每次新（serve 长驻，cookie 不再每次重新过挑战）。
//   - 渲染稳：浏览器常驻无冷启动，百度 SERP 不每次重新 JS 渲染（避开 CLI 偶发 25s selector 超时）。
//
// 用 github.com/gorilla/websocket（读完整消息帧，大 HTML 帧可达 1MB+ 无问题；x/net/websocket 大帧会卡）。
// 手写 CDP JSON-RPC（Page.navigate / Runtime.evaluate 等 selector / Runtime.evaluate 取 outerHTML）。
// 只读抓取，不注入脚本、不做任何导航以外的副作用。
package moli

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	gws "github.com/gorilla/websocket"
)

// cdpFetchMu 串行化 CDPFetch：serve 会话是同一个 page target，并发 navigate 会冲突。
// 用户要求单次抓取（不并发），此锁保证即使上层误并发也不会打架。
var cdpFetchMu sync.Mutex

// CDPFetch 经 serve CDP 会话抓取 URL，返回渲染后的 HTML。
// opts.WaitSelector 非空时轮询等待该选择器出现（最多 opts.Timeout）。
func CDPFetch(serveURL, rawURL string, opts Opts) (string, error) {
	cdpFetchMu.Lock()
	defer cdpFetchMu.Unlock()

	targetWS, err := findPageTarget(serveURL)
	if err != nil {
		return "", err
	}
	d := gws.Dialer{HandshakeTimeout: 5 * time.Second}
	conn, _, err := d.Dial(targetWS, nil)
	if err != nil {
		return "", fmt.Errorf("cdp dial %s: %w", targetWS, err)
	}
	defer conn.Close()
	c := &cdpConn{ws: conn, next: 1}

	if _, err := c.call("Page.navigate", map[string]any{"url": rawURL}); err != nil {
		return "", fmt.Errorf("cdp navigate: %w", err)
	}
	if opts.WaitSelector != "" {
		if err := c.waitSelector(opts.WaitSelector, opts.Timeout); err != nil {
			return "", err
		}
	}
	// 取渲染后的 DOM（outerHTML）；returnByValue 让 result.value 是字符串。
	res, err := c.call("Runtime.evaluate", map[string]any{
		"expression":    "document.documentElement.outerHTML",
		"returnByValue": true,
	})
	if err != nil {
		return "", fmt.Errorf("cdp evaluate: %w", err)
	}
	return evalString(res), nil
}

// cdpConn 是 CDP JSON-RPC 连接（id 递增，按 id 匹配响应）。
type cdpConn struct {
	ws   *gws.Conn
	next int
}

// cdpResp 是 CDP JSON-RPC 响应（只取需要的字段）。
type cdpResp struct {
	ID     int             `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// call 发一条 CDP 命令，等对应 id 的响应返回 result。
func (c *cdpConn) call(method string, params map[string]any) (json.RawMessage, error) {
	id := c.next
	c.next++
	msg, _ := json.Marshal(map[string]any{"id": id, "method": method, "params": params})
	// gorilla 发文本消息（ReadMessage 读完整帧，大 HTML 无问题）
	if err := c.ws.WriteMessage(gws.TextMessage, msg); err != nil {
		return nil, err
	}
	c.ws.SetReadDeadline(time.Now().Add(15 * time.Second))
	for {
		_, p, err := c.ws.ReadMessage()
		if err != nil {
			return nil, err
		}
		var resp cdpResp
		if err := json.Unmarshal(p, &resp); err != nil {
			continue // 忽略非 JSON 帧（事件等）
		}
		if resp.ID != id {
			continue // 忽略其他 id 的响应/事件
		}
		if resp.Error != nil {
			return nil, fmt.Errorf("cdp %s: %s", method, resp.Error.Message)
		}
		return resp.Result, nil
	}
}

// waitSelector 轮询 Runtime.evaluate 直到选择器出现或超时。
// 连续 errCountMax 次 evaluate 失败视为连接断开（不再空转 25s）。
func (c *cdpConn) waitSelector(sel string, timeout time.Duration) error {
	if timeout <= 0 {
		timeout = 25 * time.Second
	}
	deadline := time.Now().Add(timeout)
	expr := fmt.Sprintf("document.querySelector(%q)?1:0", sel)
	errStreak := 0
	for time.Now().Before(deadline) {
		res, err := c.call("Runtime.evaluate", map[string]any{"expression": expr, "returnByValue": true})
		if err != nil {
			// 导航中 evaluate 可能短暂失败（页面切换）；连续失败视为连接断开。
			errStreak++
			if errStreak >= 3 {
				return fmt.Errorf("cdp waitSelector %q: %w", sel, err)
			}
			time.Sleep(300 * time.Millisecond)
			continue
		}
		errStreak = 0
		if evalString(res) == "1" {
			return nil
		}
		time.Sleep(300 * time.Millisecond)
	}
	return fmt.Errorf("cdp: selector %q 超时 after %s", sel, timeout)
}

// evalString 从 Runtime.evaluate 结果取 result.value 字符串。
// CDP 响应结构：{"result":{"result":{"value":"...","type":"..."}}}。
func evalString(res json.RawMessage) string {
	var v struct {
		Result struct {
			Value json.RawMessage `json:"value"`
		} `json:"result"`
	}
	if json.Unmarshal(res, &v) != nil {
		return ""
	}
	var s string
	if json.Unmarshal(v.Result.Value, &s) == nil {
		return s
	}
	return string(v.Result.Value)
}

// findPageTarget 经 GET /json 找 type=page 的 target WebSocket URL。
func findPageTarget(serveURL string) (string, error) {
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get(serveURL + "/json")
	if err != nil {
		return "", fmt.Errorf("cdp /json: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	var ts []struct {
		Type string `json:"type"`
		WS   string `json:"webSocketDebuggerUrl"`
	}
	if err := json.Unmarshal(body, &ts); err != nil {
		return "", fmt.Errorf("cdp /json decode: %w", err)
	}
	for _, t := range ts {
		if t.Type == "page" && t.WS != "" {
			return t.WS, nil
		}
	}
	return "", fmt.Errorf("cdp: no page target at %s", serveURL)
}
