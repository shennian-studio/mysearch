# ECH + DoH 正向代理方案（供 moli / mysearch 访问被封境外站点）

## 一、背景与问题

境外搜索源（SearXNG 公共实例等）在 204 机器上**整条链路断连**：

| 环节 | 现象 | 原因 |
|------|------|------|
| 204 直连境外实例 | 全超时 | IPv4 出境断；DNS 解析被污染到 FB/Meta IP 段（如 priv.au → 157.240.1.9） |
| 213 mihomo 境内 via 代理 | 200 | 代理本体正常 |
| 213 mihomo 境外 via 代理 | 000 | 上游订阅节点失效 |
| 213:7890 | 只监听 127.0.0.1 | 204 根本连不上 |
| 213 暴露端口 10000–10026 | 27 个全通 | 可直连，但 priv.au 等实例对该出口段整体 429 限流 |
| moli 直连 priv.au | 25s 超时 | DNS 污染 + SNI 阻断，连不上 |
| moli 走 10000 代理 priv.au | 25s 子资源超时 | 出口被限流 + moli 不支持 ECH |

**根因是两环：**
1. **DNS 污染**——系统 DNS 解析到错 IP，连都连不上。**DoH 解这个。**
2. **SNI 阻断**——就算强制走真实 IP，TLS ClientHello 里的明文 SNI 被切，握手不成立。**ECH（Encrypted Client Hello，加密 SNI）解这个。**

你的 Edge 能直连 priv.au，是因为配了 `https://edge.1molchuan.top/linuxdo` 这个 DoH：DoH 解出真实 IP，同时 HTTPS/SVCB 记录里带回 ECH 配置，Edge 用 ECH 加密 SNI 绕过阻断。

## 二、技术方案：正向 ECH 代理

moli 是 **Rust 自研精简浏览器内核**（非 Chromium），`moli fetch --help` **全文没有任何 ECH / DoH / SNI 选项**，只走系统 DNS。moli 本身**无法**直接加 ECH，也**不能**给 moli 打补丁。

所以方案不是"给 moli 加 ECH"，而是在 moli 前面加一个 **正向 ECH 代理层**：

```
moli (moli fetch --http-proxy http://127.0.0.1:10081)
      │ HTTP/1.1 请求（带完整目标 URL，对代理）
      ▼
┌─────────────────┐  DoH 解析域名（edge.1molchuan.top）   ┌──────────────┐
│   echproxy      │ ───────────────────────────────────►│  目标站点    │
│   (Go, 10081)   │  ECH TLS 握手（加密 SNI）             │  (priv.au等) │
│                 │  发 HTTP GET，收响应                  │              │
└─────────────────┘                                     └──────────────┘
      │ HTTP 响应（HTML/JSON，原封返回）                  │
      ▼                                                 │
   moli 渲染返回的 HTML，输出结果                        │
                                                        │
   moli 本身不碰目标站 TLS，不暴露 moli 指纹             │
```

**两种模式：**
- **带完整 URI 的 HTTP 请求**（推荐）：moli 发 `GET http://<host>/path HTTP/1.1` 到代理，代理内部用 DoH + ECH 抓取，返回响应。moli 不碰目标站 TLS，**moli 的 TLS 指纹不暴露给目标站**，目标站看到的是 echproxy（Go `crypto/tls`）的指纹 + ECH 加密的 SNI。
- **CONNECT 隧道**：moli 对 HTTPS 站点会发 `CONNECT host:443`，建立隧道后 moli 自己做 TLS。moli **不支持 ECH**，SNI 明文，照样被切。该模式下 echproxy 返回 501，提示走 Go 层集成。

## 三、实现：echproxy（Go）

位置：`/tmp/echproxy2/main.go`，监听 `127.0.0.1:10081`，DoH 用 `https://edge.1molchuan.top/linuxdo`。

核心能力：
1. **DoH 解析**（RFC 8484，手工构造 DNS 报文 + base64 URL 编码查询）：绕过系统 DNS 污染，解出真实 A 记录 IP。
2. **HTTPS/SVCB 记录读取**（type 65，key=5 ech）：从 DoH 响应里解出 ECHConfigList。
3. **ECH TLS 握手**：Go 1.26.5 `crypto/tls.Config.EncryptedClientHelloConfigList` 内置 ECH 支持，用 ECH 加密 ClientHello，藏 SNI。
4. **正向 HTTP 代理**：解析客户端请求，内部完成抓取，原封返回响应头 + body。

依赖：仅 Go 标准库（`crypto/tls`、`net/http` 等），无第三方包。

## 四、验证结果

### 4.1 echfetch：Go + DoH + ECH 直连 priv.au（连通验证）

```
[ECH] ACCEPTED priv.au -> 23.140.20.10
[DEBUG] status: 429 Too Many Requests
[DEBUG] body: "Too Many Requests" (17 bytes)
```

- **ECH 握手被目标站接受**（`[ECH] ACCEPTED`），连通层完全打通。
- 收到目标站真实 HTTP 响应头（Server-Timing、Alt-Svc、Strict-Transport-Security 等齐全）。
- 返回 `429 Too Many Requests`，**不是技术不通，是 priv.au 对该出口 IP 限流**（和 curl-ech 的 429 一致）。换出口或换实例即可。

对照：moli 直连 priv.au 25s 超时，curl-ech 直连也是 429（连通但限流）。证明 **DoH + ECH 是绕连接的关键**，而不是"出境断"。

### 4.2 moli 走 echproxy 抓 HTTP 站点（代理整合验证）

```
moli fetch --http-proxy http://127.0.0.1:10081 --dump html "http://example.com/"
exit=0 size=2373  (渲染后 HTML，含 title "Example Domain")
```

代理日志：
```
[proxy] GET http://example.com/ -> status=200 body=577
[proxy] GET http://example.com/s.js -> status=200 body=1963
```

moli 能通过 echproxy 正常渲染页面，**代理层工作正常**。

### 4.3 moli 走 echproxy 抓 HTTPS 站点（moli 固有限制）

moli 对 HTTPS 站点会发 `CONNECT host:443`，建立隧道后 moli **自己做 TLS**，不走代理的 ECH。echproxy 对 CONNECT 返回 501。这是 moli 本身不支持 ECH/DoH 的结果，无法通过简单的正向代理解决。

## 五、集成建议（mysearch）

因为 moli 不支持 ECH，建议 **mysearch Go provider 层直接集成 echproxy 逻辑**，不经过 moli 的 TLS：

1. 将 `/tmp/echproxy2/main.go` 的 `FetchWithECH(rawURL)` 逻辑移植到 mysearch 的 Go provider（如 `internal/search/searxng/` 或新增 `internal/search/echproxy/`）。
2. provider 直接用 Go `crypto/tls` + DoH + ECH 抓取目标站 HTML，返回给 mysearch。
3. moli 继续用于境内源（百度/必应，moli 直连已通，不依赖代理）和不需要 ECH 的场景。
4. 境外源（SearXNG 等）走 mysearch Go 层的 ECH 直连，代理挂时只降权境外源，不拖垮全局。

## 六、局限

- echproxy 对 CONNECT 隧道不插入 ECH（moli 自己做 TLS，HTTPS 站点无法通过此代理绕 SNI 阻断）。需 mysearch Go 层直接集成。
- priv.au 等实例对出口 IP 限流（429），需换出口/换实例，不是代理技术问题。
- echproxy 使用自签/跳过证书验证（`InsecureSkipVerify: true`），仅适用于抓取场景，不适用于需要身份验证的站点。

## 七、相关提交

- moli GitHub issue（功能请求）：https://github.com/lexmount/moli/issues/4775 —— 请求 moli 支持 `--doh-url` 和 ECH，已提交，等官方回应。
