# ECH 出口节点 + moli 真浏览器：打通被封锁境外搜索站的完整方案

> 探索记录 / 2026-12-11
> 结论先行：**moli（真浏览器）+ ECH 出口节点（Go）= 可访问 DNS 污染 + SNI 阻断的境外搜索站，且能在目标站完成 JS/PoW 验证并拿到真实搜索结果。**

---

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
       └─ echmitm 出口节点（Go）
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
| echmitm 出口节点 | `/tmp/echmitm/main.go` | Go，仅标准库。监听 127.0.0.1:10090 |
| 本地 CA | `/tmp/echmitm/ca.pem` | 自签，moli 用 `--ca-cert` 信任 |
| moli 调用 | `moli fetch --http-proxy http://127.0.0.1:10090 --ca-cert /tmp/echmitm/ca.pem ...` | 加 `--http-proxy` / `--ca-cert` 两个参数即可 |

### 4.2 节点工作流程

1. 接受 CONNECT → 回 `200 Connection Established`
2. 用**本地 CA 签发的目标域名证书**做 TLS 终结（moli 侧握手成功，明文 SNI 在节点处可见）
3. 读出 HTTP 请求（方法/路径/头/体）
4. DoH（RFC 8484）查 A 记录 → 真实 IP；DoH 查 HTTPS 记录(type 65) → ECHConfigList(key=5)
5. `tls.Config{ServerName: host, EncryptedClientHelloConfigList: ech, NextProtos: ["http/1.1"]}` 握手目标站
6. 转发请求，读取响应，原样回给 moli

### 4.3 踩过的坑（都有价值）

| 坑 | 现象 | 解法 |
|----|------|------|
| DNS 解析偏移错 | 拿到 IP 列表为空 | 跳过 question 段是 `off += 4`（qtype 2 + qclass 2），不是 2 |
| SVCB 目标名解析越界 | panic slice out of range | 压缩指针与长度标签分别处理，加边界检查 |
| HTTP/2 帧当 HTTP/1.1 解析 | `malformed HTTP response "\x00\x00\x18\x04..."` | 强制 `NextProtos: ["http/1.1"]`（不与 h2 协商） |
| 代理 CONNECT 隧道走不通 | moli 走 CONNECT 后自己 TLS → `SSL connect error` | **正向代理做不到**：必须 TLS 终结（MITM）才能插入 ECH |
| 日志误判 | 以为 pow.js 没转发 | 是日志被 `cut -c` 截断，实际 `resp=3396 bytes` 成功 |
| 对照站选错 | inetol 走 MITM 失败 | 查 DoH HTTPS 记录：**inetol 无 ech 参数**，priv.au/bing 有 → inetol 只能走 L4 隧道 |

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
moli fetch --http-proxy http://127.0.0.1:10090 --ca-cert /tmp/echmitm/ca.pem \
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

1. **服务器看到的是 Go 的 TLS 指纹**（JA3 可识别 Go 标准库），只有 JS/行为是浏览器的。纯 TLS 指纹风控的站会挂 → 见第七节。
2. **站点得有 ech 参数**（查 DoH HTTPS 记录 key=5）。没有的站只能走 L4 隧道（mihomo 式），那条路只防 DNS/IP 层。
3. **PoW 慢**：`pow_bits: 24` ≈ 1600 万次哈希，moli 算约 1–2 分钟。
4. **MITM 的固有代价**：节点能解密 moli 的流量（本地 CA 私钥在节点上）；节点目前只跑在 204 本机 127.0.0.1。
5. `--ca-cert` 改变了 moli 的信任根，理论上等于信任该 CA 签的一切，需限定 CA 用途。

---

## 七、下一步增强：TLS 指纹伪装（uTLS）

第七节结论：**uTLS 已经支持 ECH，且能与浏览器指纹并存**（推翻"二者不可兼得"的旧认知）。

证据（`refraction-networking/utls` master 分支）：

1. `u_conn.go:557` 使用 `uconn.config.EncryptedClientHelloConfigList` —— **与 Go 标准库 `crypto/tls` 同名同义**（uTLS 是标准库 TLS 的 fork，ECH 直接继承）。
2. 专门的 `ech.go` / `u_ech.go`：HPKE、ECHConfigList 解析、outer/inner ClientHello 构造。
3. 活跃 PR 正在完善：
   - **#432** `fix(ech): build the inner ClientHello of a custom spec from the spec` ← **"ECH + 自定义浏览器指纹"的关键补丁**
   - #430 GREASE ECH payload 长度对齐 BoringSSL
   - #447 每个 GREASE ECH 使用全新 encapsulated key
   - #455 Firefox 158 parrot（240-byte GREASE ECH）
4. 自带浏览器指纹库：`UTLSIdToSpec(id)` → Chrome / Firefox / Edge / Safari ClientHelloSpec parrot（JA3/JA4 伪装），另有 `ShuffleChromeTLSExtensions` 随机化扩展顺序（抗指纹检测）。

**目标**：把 echmitm 上游连接从 Go 原生 `crypto/tls` 换成 **uTLS + `UTLSIdToSpec(HelloChrome_xxx)` + `EncryptedClientHelloConfigList`** → 目标站看到 **Chrome 的 JA3/JA4 + ECH 加密的 SNI**，同时 moli 继续当浏览器跑 JS/PoW。

**注意**：上述 ECH 增强 PR 多数尚未合并（#432/#430/#447/#455 均为 OPEN），master 可用，release v1.8.2（2026-01）未必含全部，需实测。

---

## 八、相关产出

| 产出 | 位置 / 链接 |
|------|------------|
| echmitm 出口节点（Go，仅标准库） | `/tmp/echmitm/main.go` |
| 本地 CA | `/tmp/echmitm/ca.pem` |
| moli 提的 feature issue | https://github.com/lexmount/moli/issues/4775 （请求 moli 支持 `--doh-url` + ECH） |
| 本文档 | `docs/ECH-出口节点-moli方案.md` |

### 复现命令

```bash
# 1) 启动出口节点
cd /tmp/echmitm && go build -o echmitm . && ./echmitm
#    → local CA written to /tmp/echmitm/ca.pem
#    → echmitm listening on 127.0.0.1:10090 (DoH: https://edge.1molchuan.top/linuxdo)

# 2) moli 经节点抓取（浏览器身份 + ECH 出口）
moli fetch --http-proxy http://127.0.0.1:10090 --ca-cert /tmp/echmitm/ca.pem \
  --wait-script "document.querySelectorAll('article.result, #main_results article, #urls .result').length > 0" \
  --dump html "https://priv.au/search?q=go+language"
```

---

## 九、方法论备忘（下次少走弯路）

1. **先问"要解决的是哪一层"**：DNS 污染 / SNI 阻断 / 反爬行为 —— 三层各有各的解法，混着谈必然绕圈。
2. **"客户端做不到"≠"无解"**：ECH 客户端做不了，但可以放在客户端的**上游**（终结 TLS 再重发）。
3. **对照组要选对**：拿一个"本来就该通"的站当对照，才能区分"管道坏了"和"站不支持"。
4. **先查协议能力，再写实现**：DoH HTTPS 记录的 key=5 决定了站点能不能用 ECH，一查便知。
5. **别急着下"死路"结论**：本次先说"moli 跑不了 ECH = 死端"，实际只是"moli 自己跑不了"，出口节点一劳永逸。
6. **日志别截断**：`cut -c1-190` 让我误判 pow.js 转发失败，实际早就成功了。
