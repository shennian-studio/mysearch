// Package moli 提供与 Moli 无头浏览器 CDP 服务器的轻量客户端。
// 只做“导航到 URL、等待加载、取渲染后 HTML”这最小一条链路，
// 不做指纹伪装、不做反爬绕过，对应 mysearch 自用定位。
package moli

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/websocket"
)

// Client 是 Moli CDP 客户端。base 形如 http://127.0.0.1:9222。
type Client struct {
	base string
	hc   *http.Client
}

func New(base string) *Client {
	if !strings.HasPrefix(base, "http") {
		base = "http://" + base
	}
	base = strings.TrimSuffix(base, "/")
	return &Client{base: base, hc: &http.Client{Timeout: 10 * time.Second}}
}

// ListTargets 返回目录列表（用于探测服务是否存活）。
func (c *Client) ListTargets() ([]map[string]any, error) {
	resp, err := c.hc.Get(c.base + "/json")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var out []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return out, nil
}

// pageInfo 是 /json 条目的精简映射。
type pageInfo struct {
	ID                 string `json:"id"`
	Type               string `json:"type"`
	WebSocketDebuggerUrl string `json:"webSocketDebuggerUrl"`
}

// NewPage 从 /json 目录取一个可用页面，返回其 WebSocket 调试地址。
// Moli 不支持 /json/new，故复用目录中已有页面（通常是 about:blank）。
func (c *Client) NewPage() (string, error) {
	targets, err := c.ListTargets()
	if err != nil {
		return "", fmt.Errorf("list targets: %w", err)
	}
	if len(targets) == 0 {
		return "", fmt.Errorf("no page targets available")
	}
	// 优先选 type=page 的第一个
	var first map[string]any
	for _, t := range targets {
		if tp, _ := t["type"].(string); tp == "page" {
			first = t
			break
		}
	}
	if first == nil {
		first = targets[0]
	}
	ws, _ := first["webSocketDebuggerUrl"].(string)
	if ws == "" {
		return "", fmt.Errorf("no webSocketDebuggerUrl in target: %v", first)
	}
	return ws, nil
}

// Page 是一个打开的页面，通过 WebSocket 执行 CDP 命令。
type Page struct {
	ws   *websocket.Conn
	mu   sync.Mutex
	next int
}

func newPage(wsURL, origin string) (*Page, error) {
	ws, err := websocket.Dial(wsURL, "", origin)
	if err != nil {
		return nil, fmt.Errorf("dial cdp websocket: %w", err)
	}
	return &Page{ws: ws}, nil
}

// send 发送一条 CDP 命令，返回命令 id。
func (p *Page) send(method string, params map[string]any) (int, error) {
	p.mu.Lock()
	p.next++
	id := p.next
	msg := map[string]any{"id": id, "method": method, "params": params}
	b, _ := json.Marshal(msg)
	err := websocket.Message.Send(p.ws, string(b))
	p.mu.Unlock()
	if err != nil {
		return 0, err
	}
	return id, nil
}

// recv 读取一条消息，返回解码后的 map。
func (p *Page) recv(v any) error {
	var raw string
	if err := websocket.Message.Receive(p.ws, &raw); err != nil {
		return err
	}
	return json.Unmarshal([]byte(raw), v)
}

// close 关闭 WebSocket。
func (p *Page) close() error {
	return p.ws.Close()
}

// cdpResp 是 CDP 返回/事件的通用结构。
type cdpResp struct {
	ID     int         `json:"id,omitempty"`
	Method string      `json:"method,omitempty"`
	Params interface{} `json:"params,omitempty"`
	Result interface{} `json:"result,omitempty"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    any    `json:"data,omitempty"`
	} `json:"error,omitempty"`
}

// waitFor 循环读消息，直到 method 匹配或超时。
func (p *Page) waitFor(method string, timeout time.Duration) (*cdpResp, error) {
	deadline := time.Now().Add(timeout)
	for {
		remain := time.Until(deadline)
		if remain <= 0 {
			return nil, fmt.Errorf("timeout waiting for %s", method)
		}
		if err := p.ws.SetReadDeadline(deadline); err != nil {
			return nil, err
		}
		var msg cdpResp
		if err := p.recv(&msg); err != nil {
			return nil, err
		}
		if msg.Method == method {
			return &msg, nil
		}
		// 忽略其他事件，继续等
	}
}

// drainEvents 读取并丢弃当前积压的所有 WebSocket 消息（非阻塞，best effort）。
func (p *Page) drainEvents() {
	_ = p.ws.SetReadDeadline(time.Now().Add(50 * time.Millisecond))
	for {
		var dummy cdpResp
		if err := p.recv(&dummy); err != nil {
			break
		}
	}
	_ = p.ws.SetReadDeadline(time.Time{})
}

// navigateAndHTML 加载 URL，等待 DOM 就绪，返回页面外层 HTML。
func (p *Page) navigateAndHTML(rawURL string, wait time.Duration) (string, error) {
	// 启用 Page 域，以便收到加载事件
	if _, err := p.send("Page.enable", nil); err != nil {
		return "", fmt.Errorf("page.enable: %w", err)
	}
	// 清空可能积压的旧事件（如 about:blank 的 domContentEventFired）
	p.drainEvents()

	// 导航
	if _, err := p.send("Page.navigate", map[string]any{"url": rawURL}); err != nil {
		return "", fmt.Errorf("page.navigate: %w", err)
	}

	// 等待 domContentEventFired（DOM 即可，不必等全部资源加载完）
	if _, err := p.waitFor("Page.domContentEventFired", wait); err != nil {
		return "", fmt.Errorf("wait for dom content: %w", err)
	}

	// 取渲染后 HTML
	resID, err := p.send("Runtime.evaluate", map[string]any{
		"expression":    `document.documentElement.outerHTML`,
		"returnByValue": true,
	})
	if err != nil {
		return "", fmt.Errorf("runtime.evaluate: %w", err)
	}

	// 等待匹配该 id 的返回
	deadline := time.Now().Add(wait)
	for {
		remain := time.Until(deadline)
		if remain <= 0 {
			return "", fmt.Errorf("timeout waiting for evaluate result id=%d", resID)
		}
		if err := p.ws.SetReadDeadline(deadline); err != nil {
			return "", err
		}
		var msg cdpResp
		if err := p.recv(&msg); err != nil {
			return "", err
		}
		if msg.ID == resID {
			if msg.Error != nil {
				return "", fmt.Errorf("evaluate error: %s", msg.Error.Message)
			}
			res, _ := msg.Result.(map[string]any)
			if res == nil {
				return "", fmt.Errorf("evaluate returned nil result")
			}
			result, _ := res["result"].(map[string]any)
			if result == nil {
				return "", fmt.Errorf("evaluate result has no inner result: %v", res)
			}
			val, _ := result["value"].(string)
			return val, nil
		}
		// 忽略其他事件，继续等
	}
}

// SearchBing 便捷入口：给定 Bing 搜索 URL，返回渲染后 HTML。
func (c *Client) SearchBing(rawURL string, wait time.Duration) (string, error) {
	wsURL, err := c.NewPage()
	if err != nil {
		return "", err
	}
	page, err := newPage(wsURL, c.base)
	if err != nil {
		return "", err
	}
	defer page.close()
	return page.navigateAndHTML(rawURL, wait)
}
