# ECH 出口节点 + moli 真浏览器：打通被封锁境外搜索站的完整方案

> 探索记录 / 2026-12-11
> 结论先行：**moli（真浏览器）+ ECH 出口节点（Go）= 可访问 DNS 污染 + SNI 阻断的境外搜索站，且能在目标站完成 JS/PoW 验证并拿到真实搜索结果。**

---

> **更名说明（2026-12-12）**：本文档中的 `echmitm` 已统一更名为 **`echproxy`**（目录、module、命令、日志全改）。下文如有历史叙述提到旧名，以 `echproxy` 为准。

## 一、问题起点

mysearch 需要用 moli 真浏览器抓取百度（百度 SERP 是 JS 渲染页，纯 HTTP 拿不到结果）。随后延伸出更大的需求：**SearXNG 公共实例等境外搜索源，在本机整条链路都连不上。**

实测诊断（204 机器）：

| 环节 | 现象 | 原因 |
|------|------|------|
| 204 直连 8 家 SearXNG 公共实例 | 全超时 | IPv4 出境断；DNS 污染（priv.au → FB/Meta 段 157.240.1.9） |
| 213 mihomo 境内 via 代理 | 200 | 代理本体正常 |
| 213 mihomo 境外 via 代理 | 000 | 上游订阅节点失效 |
| 213:7890 | 只监听 127.0.0.1 | 204 连不上 |
| 213 暴露端口 10000–10026 | 27 个全通、204 可直连 | 可用；但 priv.au 等站对该出口段 429 |
| moli 直连 priv.au | 25s 超时 | DNS 污染 + SNI 阻断 |
| moli 走 213:10000 代理 priv.au | 25s 子资源超时 / 429 | 出口限流 + moli 不支持 ECH |
| curl-ech（DoH + ECH）直连 priv.au | **429（连上了）** | 连接层已通，是"不是浏览器"被识别 |
| **真浏览器 Edge + DoH(edge.1molchuan.top)** | **直连成功** | DoH 解析 + ECH 加密 SNI + 真浏览器指纹 |

**关键对照**：Edge 能直连而 curl-ech 不行 → 差别不在"能不能连通"，而在"**对方眼里你是什么**"。

---

## 二、核心认知（探索中最关键的三个结论）

### 结论 1：根因是两环，不是一环

1. **DNS 污染** —— 系统 DNS 把 priv.au 解析到 FB/Meta IP 段，连接根本建立不起来。**DoH 解这个。**
2. **SNI 阻断** —— 即便强制走真实 IP，TLS ClientHello 里的明文 SNI 被审查切掉，握手不成立。**ECH（Encrypted Client Hello，加密 SNI）解这个。**

Edge 之所以通，是因为 DoH（`https://edge.1molchuan.top/linuxdo`）同时提供：真实 A 记录 + HTTPS/SVCB 记录里的 ECHConfigList。

### 结论 2：moli 自己跑不了 ECH，但**不需要它跑**

- moli 是 **Rust 自研精简浏览器内核**（V8 + Stylo + Taffy + html5ever，非 Chromium、非 WebKit）。
- `moli fetch --help` **全文没有任何 ECH / DoH / SNI 选项**，只走系统 DNS。
- moli 对 `https://` 站点**自己做 TLS 握手**（明文 SNI）。
- 任何**不终结 TLS** 的中间层（mihomo 那种 L4 转发）都看不到也改不了 ClientHello，**插不进 ECH**。
- moli 仓库 **739 个 fork，无人实现 ECH**；官方 issue 里 ECH/DoH 相关仅本次提交的 #4775。

**但是**：ECH 发生在 ClientHello 里，而 ClientHello 是**客户端**生成的 —— 这不代表没救，只代表**救法不在 moli 内，而在 moli 的上游**。

### 结论 3：解法是"出口节点"，不是"改造浏览器"

让 moli 前面多一个 **TLS 终结型出口节点**，节点自己完成 DoH + ECH，moli 只看到"我配了个代理"：

```
moli（浏览器身份：V8/JS/DOM/指纹/行为）
  └─ --http-proxy http://<节点>:10090 --ca-cert <本地CA>.pem
       └─ echproxy 出口节点（Go）
            ├─ 终结 moli 的 TLS（用本地 CA 签的目标域名证书）→ 解出 HTTP 请求
            ├─ DoH 取真实 IP（edge.1molchuan.top）
            ├─ 取 HTTPS/SVCB 记录的 ECHConfigList
            ├─ Go crypto/tls + ECH 握手连目标站（加密 SNI）
            └─ 转发请求/响应
                 └─ 目标站：看到 ECH 加密的 ClientHello + 真实浏览器行为
```

**moli 全程仍是浏览器**（JS、PoW、DOM 都是它跑的），出口节点只是"换了一条网络路径"。

---

## 三、为什么必须是 moli（而不是 gofetch）

目标站的反爬是**行为级**的，不是简单的 UA 检查。priv.au 的 PoW 直接测**浏览器 HTML 解析细节**：

```js
window.__sc__ = {h:'...', s:function(){
  let jsa = 506;
  let f4 = num => { const el=document.createElement('div');
                    el.innerHTML = `<table><tr><p>6f5d</p></tr></table>`;
                    return num + el.innerHTML.length; };
  let f5 = num => { ... el.innerHTML = `<li>0d16c250<div></li><li></div`; ... };
  let f9 = num => { ... el.innerHTML = `<div></p>`; ... };
  jsa=f0(jsa); jsa=f1(jsa); ... jsa=f9(jsa);   // 10 步
  return jsa; }};
```

这些**畸形 HTML** 的容错解析行为在不同引擎里结果不同 —— gofetch / Go 标准库 HTML parser 永远算不对。实测 moli 算出 `val=290325`（不同 challenge 值不同），并**主动 POST 提交**：

```
[upstream POST body] HTTP/1.1 302 Found
  location: /search?q=go+language&captcha_pass=eyJleHAiOjE3OTY5ODE1MTd9.5164c75e...
  set-cookie: captcha_token=eyJleHAiOjE3OTY5OTQwMDB9.7a93124d421b9f9dce994bfce4f0a...
```

**这坐实了核心判断**：ECH/DoH 是网络层的事，应该做成出口节点；**moli 是执行者，不能被替换** —— 换成 Go HTTP 客户端就变成"恶臭的 gofetch"，既拿不到结果，也会被识别。

---

## 四、实现

### 4.1 关键组件

| 组件 | 位置 | 说明 |
|------|------|------|
| echproxy 出口节点 | `echproxy/echproxy.go` | Go，仅标准库。监听 127.0.0.1:10090 |
| 本地 CA | `/tmp/echproxy/ca.pem` | 自签，moli 用 `--ca-cert` 信任 |
| moli 调用 | `moli fetch --http-proxy http://127.0.0.1:10090 --ca-cert /tmp/echproxy/ca.pem ...` | 加 `--http-proxy` / `--ca-cert` 两个参数即可 |

### 4.2 节点工作流程

1. 接受 CONNECT → 回 `200 Connection Established`
2. 用**本地 CA 签发的目标域名证书**做 TLS 终结（moli 侧握手成功，明文 SNI 在节点处可见）
3. 读出 HTTP 请求（方法/路径/头/体）
4. DoH（RFC 8484）查 A 记录 → 真实 IP；DoH 查 HTTPS 记录(type 65) → ECHConfigList(key=5)
5. `tls.Config{ServerName: host, EncryptedClientHelloConfigList: ech, NextProtos: ["http/1.1"]}` 握手目标站
6. 转发请求，读取响应，原样回给 moli

### 4.3 踩过的坑（都有价值）

> **2026-12-13 补记（单元测试抓出的两个潜伏 bug）**：
> 1. **DNS 压缩指针循环 → 栈溢出崩溃节点**：`readDNSName` 的 `visited` map 原来在**每次递归调用内新建**，自检形同虚设；畸形 DNS 响应（指针自指）会无限递归 → `fatal error: stack overflow` → 节点进程崩溃。修复：`visited` 跨递归共享（`readDNSNameVisited`）。
> 2. **SVCB 压缩指针 → ECH 漏检**：解析 HTTPS(SVCB) 记录时只把 `rdata` 切片传给 name 解析器，而 SVCB 的 target name 若是压缩指针，其偏移**相对整个 DNS 消息** → 在切片内解析越界 → 整条记录被静默跳过 → **拿不到 ECH 配置**（节点会降级成明文 SNI，随即被 SNI 阻断）。修复：以整个响应为缓冲区解析 name，再把位置换算回 rdata 内偏移。
>
> 这两个 bug 都是**单元测试当场抓出来的**（`echproxy_test.go`），此前生产环境没暴露：priv.au 的 SVCB target 是内联编码才没触发。


| 坑 | 现象 | 解法 |
|----|------|------|
| DNS 解析偏移错 | 拿到 IP 列表为空 | 跳过 question 段是 `off += 4`（qtype 2 + qclass 2），不是 2 |
| SVCB 目标名解析越界 | panic slice out of range | 压缩指针与长度标签分别处理，加边界检查 |
| HTTP/2 帧当 HTTP/1.1 解析 | `malformed HTTP response "\x00\x00\x18\x04..."` | 强制 `NextProtos: ["http/1.1"]`（不与 h2 协商） |
| 代理 CONNECT 隧道走不通 | moli 走 CONNECT 后自己 TLS → `SSL connect error` | **正向代理做不到**：必须 TLS 终结（MITM）才能插入 ECH |
| 日志误判 | 以为 pow.js 没转发 | 是日志被 `cut -c` 截断，实际 `resp=3396 bytes` 成功 |
| 对照站选错 | inetol 走 MITM 失败 | 查 DoH HTTPS 记录：**inetol 无 ech 参数**，priv.au/bing 有 → inetol 只能走 L4 隧道 |
| http 目标误走 TLS | 绝对 URI 代理 `http://example.com/` 超时（`dial …:80 i/o timeout`） | `forwardUpstream` 必须按 scheme 分流：https 走 ECH-TLS，http 走明文 TCP（`dialPlain`） |
| curl CONNECT 握手失败 | `tls: bad record MAC` | curl 不信任新生成 CA —— 这是预期；`curl --cacert <ca.pem>` 或浏览器 `--ca-cert` 即可。CA 需持久化复用，否则每次重启都要重新分发 |

### 4.4 站点是否支持 ECH 的判定方法

查目标域名的 DoH HTTPS 记录（type=65）里有没有 SVCB param **key=5**：

```
priv.au              → 有 ech ✅
www.bing.com         → 有 ech ✅
search.inetol.net    → 无 ech ❌  → 只能走 L4 隧道（mihomo 式）
```

---

## 五、验证结果（全链路打通）

```
moli fetch --http-proxy http://127.0.0.1:10090 --ca-cert /tmp/echproxy/ca.pem \
  --wait-script "document.querySelectorAll('article.result, #main_results article, #urls .result').length > 0" \
  --dump html "https://priv.au/search?q=go+language"
```

结果：

```
exit=0  size=89863
article: 15  h3: 15
```

真实结果 15 条：

| # | 标题 | URL |
|---|------|-----|
| 1 | The Go Programming Language | https://go.dev/ |
| 2 | Go (programming language) - Wikipedia | https://en.wikipedia.org/wiki/Go_(programming_language) |
| 3 | Go Tutorial - W3Schools | https://www.w3schools.com/go/ |
| 4 | Documentation - The Go Programming Language | https://go.dev/doc/ |
| 5 | What do you use Go for? : r/golang - Reddit | https://www.reddit.com/r/golang/comments/u43i4u/... |
| 7 | Why Golang might be worth it. - Medium | https://medium.com/@danielabatibabatunde1/... |
| 8 | Go 语言教程 \| 菜鸟教程 | https://www.runoob.com/go/go-tutorial.html |

**每一步都有节点日志佐证**：

```
[mitm] CONNECT priv.au
[upstream] GET priv.au/captcha?q=go+language&asset=pow.js&captcha_challenge=... echAccepted=true resp=3396 bytes
[upstream] POST priv.au/captcha echAccepted=true resp=1657 bytes
          → HTTP/1.1 302 Found + set-cookie: captcha_token=...
```

| 验证点 | 结果 |
|--------|------|
| ECH 握手 | ✅ `echAccepted=true`（每次上游请求） |
| moli 信任本地 CA | ✅ `--ca-cert` 生效 |
| **moli 自己跑 PoW** | ✅ `val=290325`（HTML parser 指纹探针） |
| PoW 提交 | ✅ moli 主动 POST → 302 + captcha_token |
| 最终搜索结果 | ✅ 15 条真实结果 |
| 全程无系统改动 | ✅ 只在 /tmp，无 resolv.conf / 系统 DNS 改动 |

---

## 六、已知局限

1. ~~**服务器看到的是 Go 的 TLS 指纹**~~ → **已解决**（见第七节：uTLS Chrome 指纹模式）。`-fingerprint chrome` 时服务器看到的是 Chrome 的 JA3/JA4。
2. **站点得有 ech 参数**（查 DoH HTTPS 记录 key=5）。没有的站只能走 L4 隧道（mihomo 式），那条路只防 DNS/IP 层。
3. **PoW 慢**：`pow_bits: 24` ≈ 1600 万次哈希，moli 算约 1–2 分钟。
4. **MITM 的固有代价**：节点能解密 moli 的流量（本地 CA 私钥在节点上）；节点目前只跑在 204 本机 127.0.0.1。
5. `--ca-cert` 改变了 moli 的信任根，理论上等于信任该 CA 签的一切，需限定 CA 用途。

---

## 七、TLS 指纹伪装（uTLS）—— 已完成

**核心结论：ECH + 浏览器 JA3 指纹可以兼得**（此前"二者不可兼得"的判断是错的，已推翻）。

### 7.1 为什么可以兼得

uTLS（`github.com/refraction-networking/utls`）是 Go 标准库 `crypto/tls` 的 fork，**ECH 直接继承标准库实现**：

- `u_conn.go:568` 使用 `uconn.config.EncryptedClientHelloConfigList` —— **与标准库 `crypto/tls` 同名同义**。
- 专门的 `ech.go` / `u_ech.go`：HPKE、ECHConfigList 解析、outer/inner ClientHello 构造。
- 自带浏览器指纹库：`UTLSIdToSpec(id)` → Chrome / Firefox / Edge / Safari ClientHelloSpec parrot（JA3/JA4 伪装），另有 `ShuffleChromeTLSExtensions` 随机化扩展顺序（抗指纹检测）。
- Chrome parrot spec 内置 `BoringGREASEECH()`（模拟浏览器声明支持 ECH）；当 `config.EncryptedClientHelloConfigList` 有真配置时，真 ECH 接管。

**版本选择**：release **v1.8.2**（`go 1.24`）即可用，**不需要 Go 1.27**（只有 master 分支要求 1.27+）。
master 上的 ECH 增强 PR（#432 inner ClientHello from spec、#430 GREASE payload 长度、#447 fresh encapsulated key、#455 Firefox 158 parrot）多数未合并，release 不含，但**原生 parrot ID 路径不受影响**（见 7.4 坑 3）。

### 7.2 指纹对比（实测 JA3）

抓 ClientHello 本地计算（`/tmp/utls_probe/finger/`）：

| | CH 大小 | 扩展数 | 扩展列表 | 识别度 |
|---|---------|--------|---------|--------|
| Go 标准库 `crypto/tls` | 1514B | 11 | 0-11-65281-23-18-5-10-13-50-16-43-51 | 一眼认出 Go |
| uTLS `HelloChrome_133` | 1781B | **18** | 39578-18-65281-43-10-**65037(ECH)**-13-11-5-16-0-**35(session_ticket)**-45(PSK)-23-51-**27(padding)**-**17613(ALPS)**-14906 | 真 Chrome 扩展集 |

### 7.3 实现与验证

`echproxy/main.go` 新增指纹模式：

```bash
echproxy -fingerprint stdlib    # Go 原生（默认）
echproxy -fingerprint chrome    # uTLS HelloChrome_133
echproxy -fingerprint firefox   # uTLS HelloFirefox_99
```

关键代码路径：
1. `dialECH` 在指纹模式下用 `utls.UClient(raw, cfg, id)` + `cfg.EncryptedClientHelloConfigList = ech`
2. `forwardUpstream` 检测 `NegotiatedProtocol == "h2"` → 转 `forwardHTTP2`
3. `forwardHTTP2` 用 `http2.Transport{DialTLSContext: 返回已握手的 uTLS 连接}` 发 h2 请求，再把响应转成 HTTP/1.1 原始格式回给 moli

**端到端验证（Chrome 指纹模式）**：

```
[utls] priv.au handshake ok: ECH=true alpn="h2" version=304
[upstream h2] GET priv.au/captcha?q=... echAccepted=true status=200 OK resp=5738 bytes
[upstream h2] POST priv.au/captcha echAccepted=true status=302 Found resp=467 bytes
[upstream h2] GET priv.au/search?q=java+基础&captcha_pass=... status=200 OK
→ 7 条真实结果（菜鸟教程 / 廖雪峰 / CSDN）
```

即：**服务器看到 Chrome 的 TLS 指纹 + ECH 加密的 SNI，同时 moli 继续以浏览器身份跑 JS/PoW**。

### 7.4 本节踩的坑

| 坑 | 现象 | 解法 |
|----|------|------|
| 1. 探针直连域名 | 解析到污染 IP（`2a03:2880:...` FB 段）→ i/o timeout | ECH 场景**必须先 DoH 解析真实 IP**，探针漏了这步（与 echproxy 同理） |
| 2. uTLS master 要 Go 1.27 | `go: module ./utls requires go >= 1.27` | 用 release **v1.8.2**（`go 1.24`），ECH 功能已完整 |
| 3. `HelloCustom` + ECH 崩 | `utls: unexpected ClientHello length. Expected: 411. Got: 379` | **必须用原生 parrot ID**（`HelloChrome_133`），不能用 `HelloCustom` —— 这正是 uTLS PR #432 要修的 bug（inner ClientHello 必须从同一 spec 构建） |
| 4. ALPN 改不动 | 设 `alpn=[http/1.1]` 但协商结果仍是 `alpn="h2"` | Chrome parrot 的 `ALPNExtension.writeToUConn` 会写回 `uc.config.NextProtos`，且握手时覆盖 —— **放弃对抗，改为支持 h2**（真实 Chrome 本来也用 h2，服务器看到 h2 反而更像浏览器） |
| 5. h2 请求 404 / 308 | `URL.Path` 带了 query → 404；只放路径 → 308 | `URL.Path` 放路径部分、`URL.RawQuery` 放 query（`pathOnly()` / `rawQuery()` 两个辅助函数） |
| 6. `http2.Transport.NewClientConn` 签名 | 返回 2 值；且 `ClientConn` 无公开 `NewStream` | 用 `http2.Transport{DialTLSContext: 返回已握手连接}` + `RoundTrip` |

### 7.5 新增依赖

```
github.com/refraction-networking/utls v1.8.2
golang.org/x/net v0.51.0   (http2)
```

### 7.6 与 wreq（myrelay 现有指纹库）对比

myrelay（`meilan-phone1:/opt/myrelay`，Bun/TS）用的是 **`wreq-js` 3.3.0** —— Rust `wreq` 的 N-API 绑定，BoringSSL 底座，自带**浏览器 TLS 指纹模拟（JA3/JA4）**。myrelay 另用外部 `curl-ech` 二进制补 ECH（Bun/Node 均无内置 ECH）。

| 对比项 | **wreq-js（myrelay 现有）** | **uTLS（本方案）** | 优势方 |
|--------|---------------------------|------------------|--------|
| 浏览器档位新鲜度 | Chrome 到 **138** | Chrome **133**（v1.8.2 release） | wreq（更新 5 个版本） |
| TLS 指纹精细度 | **BoringSSL 原生** + 完整 Chrome 拟真开关：`alpsProtocols` / `alpsUseNewCodepoint` / `sessionTicket` / `preSharedKey` / `permuteExtensions` / `greaseEnabled` / `enableOcspStapling` / `enableSignedCertTimestamps` / `enableEchGrease` | ClientHello spec 复刻（JA3/JA4 与真浏览器一致），无运行时开关 | wreq |
| **真 ECH（加密 SNI）** | ❌ **仅 GREASE ECH**（源码注释：*"send a GREASE ECH extension when no supported ECH configuration is available"*，即无真配置时的占位） | ✅ **Go 1.26 标准库真 ECH**（实测 `echAccepted=true`） | **uTLS** |
| DoH | ❌ 仅 hickory-resolver（传统 DNS） | ✅ 自实现 RFC 8484 | **uTLS** |
| h2 帧指纹 | ✅ BoringSSL/h2 真实实现 | ❌ `x/net/http2`（SETTINGS 指纹非 Chrome） | wreq |
| 语言栈 | Rust 核心 + JS 绑定 | 纯 Go | 各有所长 |

**结论**：两者**互补而非替代**。
- wreq 强在"像 Chrome"（BoringSSL 级拟真、档位更新、h2 帧也像）
- 本方案强在"能连上"（真 ECH + DoH 是 wreq 完全没有的）
- myrelay 若要两者兼得：**ECH 由 echproxy 提供**（TLS 终结 + ECH 重发），**指纹由 wreq 负责** —— 但注意技术障碍：ECH 必须在 ClientHello 里，而 ClientHello 由客户端生成；echproxy 终结 TLS 后由节点发起连接，wreq 的指纹优势会随之丢失（除非 echproxy 支持"指纹可插拔"或 wreq 自行实现真 ECH）

### 7.7 纠正：uTLS "不够强"的准确说法

**uTLS 在 TLS/ClientHello 指纹层面够强** —— parrot 是从真实浏览器抓包复刻，JA3/JA4 与真 Chrome 完全一致，不是"近似"。

准确的能力边界：

| 能力 | uTLS | 说明 |
|------|------|------|
| ClientHello 字节（JA3/JA4） | ✅ 与真浏览器一致 | 实测 Chrome_133：1781B / 18 扩展（65037=ECH、17613=ALPS、27=padding、45=PSK、35=session_ticket） |
| ALPS / OCSP / SCT 等运行时开关 | ❌ | 这是 BoringSSL 的运行时能力，uTLS 是静态模板 |
| h2 层（SETTINGS/窗口/优先级） | ❌ | 与 uTLS 无关，属 `x/net/http2` 的能力边界 |
| 档位更新 | 落后 5 版 | v1.8.2 = Chrome_133；master 有 Chrome_155 但要 Go 1.27 |
| ECH 增强（PR #432 等） | 未合并 | master 才含 |

**对本场景的影响评估**：
- ALPS/OCSP/SCT 等开关**不影响本场景**（对方主要看 JS/行为 + TLS 指纹是否像浏览器）
- h2 帧指纹是 `x/net/http2` 的短板，不是 uTLS 的；但 Chrome parrot 协商出 h2 恰与真浏览器一致
- **真正决定成败的是 JS 层**：priv.au 的 PoW 是畸形 HTML 解析探针（`innerHTML` 容错解析），只有真浏览器内核（moli）算得对 —— 实测 moli 算出 `val=290325` 并 POST 换到 captcha_token。**TLS 指纹是加分项，JS 才是及格线。**

**因此不必为"更强指纹"更换 uTLS。** 低成本升级路径：等 uTLS master 的 ECH 增强 PR 合并后升版（获得 Chrome_138/155 + 正确的 ECH inner spec 构建）。

### 7.8 Go 生态指纹库全景（2026-12 实测查证）

调研范围：uTLS / tls-client / goech / cf-go / wreq（非 Go 但作对照）。

| 库 | Star | 真 ECH | 指纹档位 | 底座 | 结论 |
|----|------|--------|---------|------|------|
| **uTLS**（本方案在用） | ★2667 | ✅ **真 ECH** —— `config.EncryptedClientHelloConfigList`（与标准库同名字段） | Chrome_133 / Firefox_99（v1.8.2 release）；master 有 Chrome_155 但要求 Go 1.27 | Go `crypto/tls` fork | **Go 生态唯一能真 ECH 的** |
| **tls-client** | ★1976 | ❌ 仅 **GREASE ECH** —— `GREASEEncryptedClientHelloExtension` + `CandidateCipherSuites`，无 config 注入路径 | Chrome 111/112/115、Firefox 102-110、Safari 15/16 | **自有 uTLS fork**（`bogdanfinn/utls v1.8.2-barnius`，多 `u_hpke.go`） | 上层封装好（`http.Client` 风格 + JA3 字符串动态构造），但档位更旧、ECH 只是占位 |
| **goech** | ★13 | 只做 ECH **config 解析/生成**（不做握手） | — | `cloudflare/circl/hpke` | 工具库；本方案已自行实现同等功能 |
| **cf-go**（Cloudflare） | — | 曾提供 cf-go TLS 层 | — | BoringSSL | 现状不明，Cloudflare 已转向其他方向 |
| wreq（BoringSSL，非 Go） | — | ❌ 仅 GREASE ECH | Chrome_138 | Rust | 不属 Go 生态；见 7.6 对比 |

**结论：Go 生态里没有比 uTLS 更狠的。**
- uTLS 是唯一在 Go 里能真 ECH 的（Go 1.26 标准库自带 ECH 实现，uTLS 直接继承）
- tls-client 功能看着更全（`http.Client` 风格 + JA3 字符串动态构造 + 自有 uTLS fork），但 **ECH 是占位**，且档位反而更旧（Chrome 115 vs uTLS 133）
- wreq/BoringSSL 那层更强，但属 Rust 生态

**三个可选的小改进（都不急）**：
1. uTLS master 的 ECH 增强 PR 合并后升版 → Chrome_138/155 + 正确的 ECH inner spec（正是本方案踩过的 `HelloCustom` 长度错 411/379 那个坑的修复）
2. 需要 Chrome_138+ 档位又不想等 master，可借用 `tls-client` 的 profiles 数据（它自己 fork 的 spec，混用需谨慎）
3. 借鉴 `tls-client` 的 `ja3.go` 思路：**不用固定档位，而是从目标站抓到的 JA3 字符串反推构造** —— 对"精确匹配某个特定浏览器版本"的场景更强

---

## 八、当前状态结论（2026-12-11 收尾）

### 8.1 技术链路（已跑通）

```
moli（浏览器身份：V8 / DOM / JS / 行为 / PoW）
  │ HTTP CONNECT + TLS（moli 用 --ca-cert 信任节点 CA）
  ▼
echproxy 节点（Go，单静态二进制）
  │ 终结 moli 的 TLS（本地 CA 签目标域名证书）→ 解出 HTTP 请求
  │ DoH（RFC 8484）→ 真实 IP，绕开 DNS 污染
  │ DoH HTTPS 记录（type 65, key=5）→ ECHConfigList
  │ uTLS Chrome_133 + EncryptedClientHelloConfigList → 真 ECH（加密 SNI）+ Chrome 指纹
  │ HTTP/2 上游（x/net/http2）
  ▼
目标站：看到 Chrome 的 TLS 指纹 + 真浏览器的 JS 行为
```

### 8.2 各观察者视角

| 观察者 | 看到 SNI | 看到 TLS 指纹（JA3/JA4） | 看到 JS/行为 |
|--------|---------|------------------------|------------|
| 中间审查 | **加密的**（ECH outer，无域名） | Go/uTLS outer hello | 看不到 |
| 目标站服务器 | 解密后见真域名（ECH 本就为服务器设计） | **uTLS Chrome_133**（1781B / 18 扩展 / 含 ALPS+padding+PSK+session_ticket） | **moli 的**（真 V8、真 DOM、真 JS 引擎） |

### 8.3 已验证成果

- ECH 握手：`echAccepted=true`（每次上游请求）
- moli 信任本地 CA：`--ca-cert` 生效
- **moli 自己跑通 PoW**：`val=290325`（畸形 HTML 解析探针，只有真浏览器算得对）→ 主动 POST → 302 + captcha_token
- 真实搜索结果：priv.au 多次实测 15 / 25 / 7 条（go.dev、Wikipedia、W3Schools、菜鸟教程、廖雪峰、CSDN…）
- 指纹对比：Go 标准库 1514B/11 扩展 vs uTLS Chrome 1781B/18 扩展
- 三种模式：`stdlib` / `chrome` / `firefox`

### 8.4 关键认知（沉淀）

1. **根因是两环**：DNS 污染（DoH 解）+ SNI 阻断（ECH 解）
2. **moli 自己跑不了 ECH，但不需要它跑** —— ECH 放在上游出口节点（TLS 终结代理）
3. **moli 不可替代**：目标站的 PoW 是 HTML-parser 级探针，gofetch 永远算不对；**TLS 指纹是加分项，JS 才是及格线**
4. **uTLS 够用**：Go 生态唯一能真 ECH 的，JA3/JA4 与真浏览器一致
5. **ECH 与指纹可兼得**（此前"二选一"的判断已被推翻并纠正）

### 8.5 待办与可选方向

| 项 | 状态 | 说明 |
|----|------|------|
| 节点解耦为独立 module | ✅ **已完成（2026-12-12）** | 代码已拆至独立仓库 `github.com/chentianxiong123/echproxy`（module 同路径，`README.md` 在仓内）；mysearch 仅通过配置（`ech_proxy`/`ech_ca`）在运行时连接节点进程，不在编译期引用，未来整目录搬走即可独立仓库；mysearch 主模块不再引用 |
| 节点独立发行 | **值得做** | 已具备单二进制/零外部依赖/CLI 参数化；myrelay（Bun 无内置 ECH）可复用以替换 `curl-ech` 外部依赖 |
| DoH 多端点 + 故障切换 | ✅ **已完成** | 逗号分隔多端点轮询，失败自动换；`dialECH` 逐 IP 试拨容错；`/healthz` 带各端点失败计数。**警告**：部分公共 DoH 返回审查后答案（实测阿里 DoH 对 priv.au 返回假 IP `148.163.48.215` 且无 ECH → SNI 切断），多端点只能当兜底，默认只用可信端点 |
| h2 连接池复用 | ✅ **已完成** | 按 (host, port) 缓存 `http2.Transport`，moli 抓 SERP 十几个子资源只握手一次（实测 9 次复用 / 1 次握手） |
| 日志脱敏 | ✅ **已完成** | POST 只打状态行，不落响应头原文（`captcha_token` 等不进日志） |
| SOCKS5 入口 | ✅ **已完成（2026-12-12）** | 与 HTTP 同端口首字节分流（`0x05`=SOCKS5）；CONNECT 到域名走 TLS 终结+ECH，IP 字面量直连透传；明文 HTTP 按首字节 peek 分流（`0x16`=TLS） |
| ECH 兜底开关 | ✅ **已完成** | `-ech-fallback`：带 ECH 全 IP 失败时清 ECH 重试普通 TLS（明文 SNI） |
| DoH 负缓存 | ✅ **已完成** | 空响应记 60s 负缓存（`name/qtype`），避免反复往返 |
| 并发限流 | ✅ **已完成** | `-max-concurrent` 信号量（默认不限），超限关连接 |
| CA 链约束 | ✅ **已完成** | `MaxPathLen=1`（只能签叶子）+ 有效期 90 天（原 365 天，叶子证书仍 24h） |
| CA 导出 / 健康检查 / 配置 / 日志 | 需补 | 独立发行的基本要求 |
| 接进 mysearch（searxngmoli） | ✅ **已完成（2026-12-12）** | `internal/search/searxngmoli` provider + `searxng-moli` 模板（实例可配 `instances/moli_bin/ech_proxy/ech_ca`）；moli 包新增 `FetchHTMLOpts`（Proxy/CACert/WaitScript） |
| uTLS 升 master | 可选 | 等 ECH 增强 PR 合并，解决 `HelloCustom` 长度错问题 + 新档位 |
| h2 帧指纹 | 已知短板 | 当前用 `x/net/http2`（非 Chrome 的 SETTINGS 指纹）；对严格 h2 帧风控的站仍有暴露面 |

> **2026-12-11 续（正向代理模式补齐）**：节点新增绝对 URI 正向代理模式（http 明文走 DoH 真实 IP，https 走 ECH），`GET /healthz` 与 `GET /ca.pem` 端点，CA 持久化复用。实测：`curl -x http://127.0.0.1:10090 http://example.com/` → 200；`curl --cacert ca.pem -x … https://priv.au/search` → 429（curl 非浏览器，**这证明连通而非失败**）；moli 走 CONNECT → PoW 302 通过，26 条真实结果。

---

## 九、相关产出

| 产出 | 位置 / 链接 |
|------|------------|
| **echproxy 出口节点（库，独立 module）** | `echproxy/echproxy.go`（DoH 多端点 + SVCB/ECHConfigList + 本地 CA 持久化 + TLS 终结 + ECH 重发 + uTLS 指纹 + h2 连接池；独立 `go.mod`） |
| **echproxy 命令** | `echproxy/cmd/echproxy/main.go`（`-listen / -doh / -ca / -cakey / -fingerprint`） |
| echproxy README | `echproxy/README.md` |
| 本地 CA | `/tmp/echproxy/ca.pem`（节点启动时生成） |
| JA3 对比探针 | `/tmp/utls_probe/finger/`（抓 ClientHello 本地算 JA3） |
| uTLS ECH 探针 | `/tmp/utls_probe/probe/`（DoH + uTLS + ECH 握手验证） |
| moli 提的 feature issue | https://github.com/lexmount/moli/issues/4775 （请求 moli 支持 `--doh-url` + ECH） |
| 本文档 | `docs/ECH-出口节点-moli方案.md` |

### 复现命令

```bash
# 1) 启动出口节点（浏览器指纹模式；独立 module）
cd /mnt/shared/mysearch/echproxy && go build -o /tmp/echproxy ./cmd/echproxy
/tmp/echproxy -fingerprint chrome -ca /tmp/echproxy/ca.pem
#    → local CA written to /tmp/echproxy/ca.pem
#    → echproxy listening on 127.0.0.1:10090 (DoH: https://edge.1molchuan.top/linuxdo, fingerprint: chrome)

# 2) moli 经节点抓取（浏览器身份 + ECH 出口）
moli fetch --http-proxy http://127.0.0.1:10090 --ca-cert /tmp/echproxy/ca.pem \
  --wait-script "document.querySelectorAll('article.result, #main_results article, #urls .result').length > 0" \
  --dump html "https://priv.au/search?q=go+language"
```

---

## 十、方法论备忘（下次少走弯路）

1. **先问"要解决的是哪一层"**：DNS 污染 / SNI 阻断 / 反爬行为 —— 三层各有各的解法，混着谈必然绕圈。
2. **"客户端做不到"≠"无解"**：ECH 客户端做不了，但可以放在客户端的**上游**（终结 TLS 再重发）。
3. **对照组要选对**：拿一个"本来就该通"的站当对照，才能区分"管道坏了"和"站不支持"。
4. **先查协议能力，再写实现**：DoH HTTPS 记录的 key=5 决定了站点能不能用 ECH，一查便知。
5. **别急着下"死路"结论**：本次先说"moli 跑不了 ECH = 死端"，实际只是"moli 自己跑不了"，出口节点一劳永逸。
6. **日志别截断**：`cut -c1-190` 让我误判 pow.js 转发失败，实际早就成功了。
7. **"做不到"要限定边界**：说"uTLS 不支持 ECH"前，先去看它当前 release 的代码（`v1.8.2` 早就支持），别拿旧知识下结论。
8. **协议协商后要打印实际值**：以为 ALPN 设成 http/1.1 了，但 `NegotiatedProtocol` 仍是 h2 —— 打印协商结果，而不是打印自己的配置。
9. **别跟标准行为硬碰**：改不动 ALPN 时，正确做法是支持 h2（真实 Chrome 也用 h2），而不是强行降级。
10. **上游库有 fork 时先看版本要求**：master 要 Go 1.27，release v1.8.2 只要 Go 1.24 —— 优先用 release，功能已经齐了。
11. **跨项目复用前先查对方的实际能力**：myrelay 的 `wreq-js` 有完整 Chrome 拟真（BoringSSL），但源码注释显示**只有 GREASE ECH、无真 ECH** —— 能力边界要看源码/注释，不能看宣传。
12. **分清"层"再比强弱**：uTLS 是 ClientHello 模板层、wreq 是完整 TLS 栈层；"谁更强"取决于比哪一层，以及本场景真正吃哪一层（这里是 JS 层）。
13. **凭据要持久化**：节点重启若重生成 CA，客户端信任立即失效。CA 证书+私钥必须落盘复用，并提供下载端点（`/ca.pem`）方便分发。
14. **代理要认两种客户端形态**：浏览器发 CONNECT 建隧道（需 CA 信任）；Node/Bun fetch 发绝对 URI（无需 CA）。两种都要支持，缺一就漏掉一类用户。
