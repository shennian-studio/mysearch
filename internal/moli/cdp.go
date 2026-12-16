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
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	gws "github.com/gorilla/websocket"
)

// errCaptchaPage 表示抓到的页面是反爬验证码页（提前结束等待用）。
var errCaptchaPage = errors.New("cdp: 反爬验证码页")

// ErrCaptcha 表示抓到的页面是反爬验证码页且自愈（清 cookie 重试）失败。
// 上层可用 errors.Is 识别，按验证码级冷却隔离该引擎
// （参考 searxng 的 SearxEngineCaptchaException：验证码 → 单独挂起时长，不放大）。
var ErrCaptcha = errors.New("moli: 反爬验证码页")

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

	// 记录导航前的文档版本戳（href + timeOrigin）：探测验证码页时用它判断
	// "浏览器是否已经跳到新页面"，避免把上一个页面的内容当成当前页。
	prevStamp := c.docStamp()
	if _, err := c.call("Page.navigate", map[string]any{"url": rawURL}); err != nil {
		return "", fmt.Errorf("cdp navigate: %w", err)
	}
	if opts.WaitSelector != "" {
		if err := c.waitSelector(opts.WaitSelector, registrableHost(hostOf(rawURL)), prevStamp, opts.Timeout); err != nil {
			if errors.Is(err, errCaptchaPage) {
				// 反爬验证码页：立刻返回该页，由上层识别后快速失败/清 cookie 重试
				return c.pageHTML(registrableHost(hostOf(rawURL))), nil
			}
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
//
// 等待期间会周期性探测反爬验证码页：命中即提前返回 errCaptchaPage，
// 避免在"永远等不到选择器"的拦截页上空耗整个超时（360 的访问异常页就是这种）。
func (c *cdpConn) waitSelector(sel, expectedHost, prevStamp string, timeout time.Duration) error {
	if timeout <= 0 {
		timeout = 25 * time.Second
	}
	deadline := time.Now().Add(timeout)
	expr := fmt.Sprintf("document.querySelector(%q)?1:0", sel)
	errStreak := 0
	lastProbe := time.Time{}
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
		// 探测验证码页。只有文档已切换（版本戳变化）才探测，
		// 否则会把导航前残留的旧页面误判成当前站的拦截页。
		if time.Since(lastProbe) >= 1500*time.Millisecond {
			lastProbe = time.Now()
			href, stamp, html := c.pageSnapshot(expectedHost)
			if stamp != "" && stamp != prevStamp && IsCaptchaPage(html) {
				return errCaptchaPage
			}
			_ = href
		}
		time.Sleep(300 * time.Millisecond)
	}
	return fmt.Errorf("cdp: selector %q 超时 after %s", sel, timeout)
}

// pageHTML 取当前页面 outerHTML；expectedHost 非空时先确认浏览器已导航
// 到目标站点（防止导航过程中还停留在上一个页面）。
//
// 校验用"主域后缀"而非完全相等：反爬页常跳到同主域的独立验证域
// （如 www.so.com → qcaptcha.so.com，两者主域都是 so.com），
// 此时仍应识别为当前站点的拦截页，而不是当作别的站点。
func (c *cdpConn) pageHTML(expectedHost string) string {
	_, _, html := c.pageSnapshot(expectedHost)
	return html
}

// pageSnapshot 取当前页面的 href、文档版本戳与 HTML。
//
// expectedHost 非空时只接受同站点（主域相同）的页面；文档版本戳由
// href + performance.timeOrigin 组成，每次导航都会变化（含同 URL 刷新）。
func (c *cdpConn) pageSnapshot(expectedHost string) (href, stamp, html string) {
	expr := "(function(){var h=document.documentElement.outerHTML;" +
		"return location.href+'\\n'+performance.timeOrigin+'\\n'+h;})()"
	if expectedHost != "" {
		expr = fmt.Sprintf("(location.hostname===%q||location.hostname.endsWith(%q))?(function(){var h=document.documentElement.outerHTML;"+
			"return location.href+'\\n'+performance.timeOrigin+'\\n'+h;})():\"\"", expectedHost, "."+expectedHost)
	}
	res, err := c.call("Runtime.evaluate", map[string]any{
		"expression":    expr,
		"returnByValue": true,
	})
	if err != nil {
		return "", "", ""
	}
	parts := strings.SplitN(evalString(res), "\n", 3)
	if len(parts) < 3 {
		return "", "", ""
	}
	return parts[0], parts[0] + "|" + parts[1], parts[2]
}

// docStamp 取当前文档的版本戳（href|timeOrigin）。
func (c *cdpConn) docStamp() string {
	res, err := c.call("Runtime.evaluate", map[string]any{
		"expression":    "location.href+'|'+performance.timeOrigin",
		"returnByValue": true,
	})
	if err != nil {
		return ""
	}
	return evalString(res)
}

// hostOf 取 URL 的主机名（用于校验页面是否已导航到目标站点）。
func hostOf(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

// registrableHost 取可注册主域（去 www 等前缀）：www.so.com → so.com。
// 用于让 qcaptcha.so.com 这类同主域验证页也能匹配上。
func registrableHost(host string) string {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if ip := net.ParseIP(host); ip != nil {
		return host
	}
	parts := strings.Split(host, ".")
	if len(parts) <= 2 {
		return host
	}
	return strings.Join(parts[len(parts)-2:], ".")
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

// ClearCookiesForOrigin 清除指定 origin（scheme://host）下的 cookie，
// 不影响浏览器里其他站点的会话。
//
// 背景：serve 是常驻浏览器，所有站点共用一套 cookie jar。某个引擎的 cookie
// 被判定为爬虫后会持续触发验证码页（实测搜狗），此时只需重置该域的 cookie
// 即可恢复，不必连坐清掉其他引擎的会话（借鉴 searxng「每引擎独立 cookie 会话」）。
func ClearCookiesForOrigin(serveURL, origin string) error {
	if origin == "" {
		return fmt.Errorf("cdp clear cookies: empty origin")
	}
	return cdpCommand(serveURL, "Storage.clearDataForOrigin", map[string]any{
		"origin":       origin,
		"storageTypes": "cookies",
	})
}

// ClearAllCookies 清除浏览器全部 cookie（兜底：按域清理仍无效时使用）。
func ClearAllCookies(serveURL string) error {
	return cdpCommand(serveURL, "Network.clearBrowserCookies", map[string]any{})
}

// cdpCommand 连上 page target 发一条 CDP 命令并丢弃结果（用于状态类命令）。
// 与 CDPFetch 共用 cdpFetchMu，避免与正在进行的 navigate 抢同一个 target。
func cdpCommand(serveURL, method string, params map[string]any) error {
	cdpFetchMu.Lock()
	defer cdpFetchMu.Unlock()

	targetWS, err := findPageTarget(serveURL)
	if err != nil {
		return err
	}
	d := gws.Dialer{HandshakeTimeout: 5 * time.Second}
	conn, _, err := d.Dial(targetWS, nil)
	if err != nil {
		return fmt.Errorf("cdp dial %s: %w", targetWS, err)
	}
	defer conn.Close()
	c := &cdpConn{ws: conn, next: 1}
	_, err = c.call(method, params)
	return err
}
