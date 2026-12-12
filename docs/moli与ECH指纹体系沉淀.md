# moli / moli-stealth / echproxy 指纹体系沉淀

> 时间：2026-12-11 夜
> 用途：把"moli 是什么、moli-stealth 是什么、echproxy 解决什么、三者数据流如何衔接、目标站到底看到什么指纹"这条链路的所有认知一次性沉淀，避免下次重新调研。
> 关联文档：`docs/ECH-出口节点-moli方案.md`（完整方案）、`docs/ECH-代理方案.md`（早期正向代理尝试）、`docs/moli调研结论-自用定位.md`（moli 自用边界）。

---

## 一、三个东西各是什么

### 1. moli（主线，lexmount/moli）
- **Rust 自研无头浏览器内核**：V8（JS）+ html5ever（HTML）+ Stylo（CSS/布局）+ Taffy（盒模型）+ AnyRender/Vello CPU（软件渲染）。
- **不是 Chromium 包装、不是 WebKit 包装**。自研所有权模型。
- **传输层用 libcurl**（C 库）做 HTTP/HTTPS/WebSocket。curl 的 TLS ClientHello + HTTP/2 帧特征在反爬眼里是"机器人指纹"。
- 单二进制 ~40MB，CDP / WebDriver / BiDi 三协议，ARM64 有官方 aarch64-unknown-linux-gnu 包。
- 核心哲学："Structure first, pixels on demand"——平时只维护 DOM+样式，不维护像素。截图/渲染是临时构建一次就丢，没有 GPU 合成器，没有 retained paint。所以资源占用只有 Chrome 的 ~15%。
- **不支持 ECH / DoH**（DNS 走系统 resolver，TLS 明文 SNI）。`moli fetch --help` 全文没有 ECH/DoH/SNI 选项。
- 主线活跃（5000+ commits），moli-stealth fork 已停更。

### 2. moli-stealth（Stravia-AI/moli-stealth）
- **Chikage（Solo dev，中国）对 moli 的 fork**，2026-09-03 创建，**2026-09-12 最后 push，之后停更**。
- 核心改动：**把 libcurl 传输层换成纯 Rust 原生 `moli-stealth-net`**（基于 BoringSSL），并对齐 Chrome 152.0.7977.82 的 TLS/HTTP2 指纹。
- 配套 fork 3 个底层依赖：`btls`（BoringSSL，4158 C exports 前缀化 + Chrome GREASE + ML-DSA 后量子签名）、`http2`（0.5.20，per-request HEADERS priority）、`ratchet`（1.2.1，WS permessage-deflate 消息边界）。
- 默认 `--stealth chrome`：TLS cipher 顺序、curves、签名算法、ALPN、HTTP/2 SETTINGS（header table、max-concurrent-streams、window size、frame size、header list size）、UA/Client Hints 全部对齐 Chrome 152。
- 有 `transport_probe` 工具：同时起真 Chrome 和 moli，对同一本地 HTTPS 端点做 3 直连 + 3 代理，抓 ClientHello 和 h2 帧逐字节比对——零语义差异。
- **没有出 release 包**（fork 不是发布版本），ARM64 没验证过（btls C++ 交叉编译在 chroot 里是坑）。
- 砍掉了主线一批模块：moli-curl（被 stealth-net 替代）、moli-audio、moli-csp、moli-sqlite、moli-svg-dom、moli-video 等。

### 3. echproxy（Go，自己写的，在 mysearch 项目里）
- **TLS 终结型 ECH 出口节点**。监听 127.0.0.1:10090。
- 解决两个问题：
  1. **DNS 污染**（系统 DNS 把目标域名解析到错 IP）→ 用 DoH（RFC 8484）解真实 A 记录。
  2. **SNI 阻断**（TLS ClientHello 里明文 SNI 被审查切）→ 用 ECH（Encrypted Client Hello，Go 1.26 标准库 `crypto/tls.Config.EncryptedClientHelloConfigList` 原生支持）。
- 双代理模式：
  - **CONNECT 隧道**（for moli）：moli 发 `CONNECT host:443` → echproxy 用本地 CA 签目标域名证书做 TLS 终结 → 解出 HTTP 请求 → DoH 取 IP + ECHConfigList → 用 uTLS/Go 重新握手目标站 → 转发。moli 用 `--ca-cert` 信任本地 CA。
  - **绝对 URI 正向代理**（for Node/Bun fetch）：普通 HTTP 客户端发 `GET https://host/path`，echproxy 直接抓取返回，无需信任 CA。
- 指纹模式（`-fingerprint`）：
  - `stdlib`（默认）：Go `crypto/tls`，一眼认出 Go（1514B / 11 扩展）。
  - `chrome`：uTLS `HelloChrome_133`（1781B / 18 扩展，含 ECH/ALPS/PSK/session_ticket/padding，与真 Chrome 一致）。
  - `firefox`：uTLS `HelloFirefox_99`。
- CA 持久化（重启不换 CA，客户端不用重新信任）+ `/ca.pem` 下载端点 + `/healthz`。
- 全链路验证：priv.au PoW（`val=290325`，moli 真 V8 跑出来的）→ POST → 302 + captcha_token → 15/25/26 条真实搜索结果。

---

## 二、数据流：到底谁看到谁的指纹

**这是最关键的认知。搞清楚"中间审查 / 目标站"各看到什么。**

### 当前架构（裸 moli + echproxy，MITM 模式）

```
moli（浏览器：V8/DOM/JS/PoW/行为）
  │  moli 发 CONNECT host:443 给 echproxy
  │  moli 在隧道里自己做 TLS（信任本地 CA）
  ▼
echproxy 节点（127.0.0.1:10090，Go 单二进制）
  │  ① 终结 moli 的 TLS（本地 CA 签目标域名证书）→ 解出 HTTP 请求
  │  ② DoH（RFC 8484）取真实 A 记录 IP（绕 DNS 污染）
  │  ③ DoH 查 HTTPS/SVCB 记录（type=65, key=5）取 ECHConfigList（绕 SNI 阻断）
  │  ④ 用 Go/uTLS 重新发起对目标站的 TLS 握手（带 ECH）
  │     - stdlib 模式：Go 标准库指纹
  │     - chrome 模式：uTLS Chrome_133 指纹
  ▼
目标站（priv.au / bing / 其他）
  看到：uTLS Chrome_133 的 TLS 指纹 + ECH 加密的 SNI + moli 真浏览器的 JS 行为
```

### 各观察者看到什么

| 观察者 | 看到的 SNI | 看到的 TLS 指纹 | 看到的 JS/行为 |
|--------|-----------|---------------|---------------|
| **中间审查**（DNS 污染/SNI 阻断方） | **加密的**（ECH outer 无域名） | Go/uTLS 的 outer hello | 看不到 |
| **目标站服务器** | 解密后见真域名（ECH 本就是给服务器设计的） | **echproxy 重发的 uTLS Chrome_133**（1781B/18 扩展） | **moli 的**（真 V8/DOM/JS） |
| **moli → echproxy 段** | 明文 SNI（moli 自己做 TLS） | **moli 自己的 TLS 指纹（libcurl 的 curl 特征）** | 只有本地 echproxy 看到，**echproxy 是你自己的节点，它不检测客户端指纹** |

**核心结论**：
- **目标站永远看不到 moli 的 curl 指纹**——被 echproxy 的 TLS 终结切掉了，echproxy 用 uTLS 重发。
- **moli → echproxy 段虽然露了 curl 指纹，但这段在本地 127.0.0.1，没有任何第三方观察者会检测。**
- 所以 moli 用什么 TLS 栈（curl / BoringSSL），对目标站**零影响**。

### 如果换成 moli-stealth + echproxy

| 段 | 裸 moli + echproxy | moli-stealth + echproxy |
|----|------------------|----------------------|
| moli → echproxy 的 TLS 指纹 | libcurl（curl 特征，但本地无观察者） | BoringSSL + Chrome_152 指纹（但本地无观察者） |
| echproxy → 目标站 的 TLS 指纹 | uTLS Chrome_133（不变） | uTLS Chrome_133（不变） |
| 目标站看到的 JS/行为 | moli 真浏览器（不变） | moli 真浏览器（不变） |
| DNS 污染 | echproxy DoH 解（不变） | echproxy DoH 解（不变） |
| SNI 阻断 | echproxy ECH 解（不变） | echproxy ECH 解（不变） |

**结论：目标站看到的指纹完全不变**（还是 echproxy 重发的 uTLS Chrome_133）。moli-stealth 的"Chrome TLS 指纹对齐"能力**被 echproxy 覆盖了**，因为 echproxy 在 moli 和目标站之间做了一次 TLS 终结 + 重新建连。

### 唯一让 moli-stealth 有用的场景

**当 echproxy 不在 moli 和目标站之间时**——也就是 moli **直连**目标站、不经过 TLS 终结代理的场景。那种场景下 moli 自己的 TLS 指纹直接暴露给目标站，moli-stealth 的 Chrome 指纹才有意义。

但你的架构里 echproxy **永远在中间**（做 DoH+ECH+指纹重发），所以 moli 的直连 TLS 指纹永远被遮蔽。

**所以：现在换 moli-stealth 对"目标站看到的指纹"零增益。等哪天把 echproxy 从"TLS 终结"退化成"纯 L4 透传"（为了省 CA 分发、或支持没 ECH 记录的站走纯 IP 路径）时，再考虑 moli-stealth。**

---

## 三、JS 环境指纹 / Canvas / WebGL（当前最大的暴露面）

### moli 主线已做好的
- `navigator.webdriver` = `false`（引擎层决定，非 patch，无 race）
- `__cdc_` / phantom / casper flags 不存在（原生实现）
- 完整 Web API 面：WebDriver 构造器、WebGL 1/2、canvas、plugins、mimeTypes、localStorage/sessionStorage 等

### moli-stealth 没做的（Chikage 明确声明）
- 不做 JS 环境伪装（"not a claim that every Chrome fingerprint or rendering surface is reproduced"）
- 不做 Canvas / WebGL 像素级对齐
- 不做 GPU 渲染（架构上放弃，换"轻快省资源"）

### 你的环境（手机 chroot + ARM64）的真实情况
- **GPU 是 Mali/Adreno，但 chroot 里用不了**（没有 DRM 节点、无头无 surface）
- 实际只有 CPU 渲染这条路（AnyRender/Vello）
- WebGL `getParameter(VENDOR)` / `getParameter(RENDERER)` 返回的是 **CPU 渲染器标识，不是 ANGLE (Qualcomm/Adreno/Mali)**
- Canvas 2D `toDataURL()` 的 hash 跟 Chrome on Android 的 Skia 渲染结果不同（字体 hinting/抗锯齿/子像素都不同）

### 指纹是"组合"不是"单点"
反爬做环境一致性校验时，查的是一个相互印证的关系网：

| 维度 | 真手机（骁龙 8Gen1）应该的值 |
|------|---------------------------|
| `navigator.userAgent` | `Linux; Android 14; <具体机型>` |
| `Sec-CH-UA` | `Chrome/xxx` + `Android/xx` |
| `navigator.platform` | `Linux armv8`（Android 13+） |
| `hardwareConcurrency` | 8（8 核 SoC） |
| `deviceMemory` | 8 |
| WebGL vendor | `Google Inc. (Google)` |
| WebGL renderer | `ANGLE (Qualcomm, Adreno (tm) 740, EGL/1.5)` |
| Canvas 2D hash | 该机型 + 该 Android 版本的 Skia 渲染结果 |
| 屏幕 / DPR | 具体机型值 |
| 时区 / locale | 跟机型地区自洽 |

**单 patch WebGL 字符串不够**——如果 canvas hash 还是 moli CPU 渲染的结果，跟"骁龙 8Gen1 的 Adreno 740"对不上，照样穿帮。

### 务实结论
- 90% 的站查 TLS 指纹 + UA 一致性 + 行为节奏 + cookie 链 + 登录态，**不查 canvas hash**
- 少数强盾（Cloudflare 高配、DataDome、部分国内大厂）会做 canvas/webgl 像素比对
- **真正决定成败的是 JS 行为层**（你的 moli 真 V8 跑 JS，这是 HTTP 逆向永远给不了的）。TLS 指纹 + 行为真实 = 你的最大优势
- **Canvas 像素 hash 是真正的天花板**：CPU 渲染 vs GPU 渲染，Skia vs Vello，结果不同，patch 字符串解决不了。要么接受"这几个站过不了"，要么那几个站单独走真设备

---

## 四、ECH / DoH 支持情况

| 能力 | 主线 moli | moli-stealth | 你的 echproxy |
|------|----------|--------------|-------------|
| DoH（DNS over HTTPS） | ❌ 系统 resolver | ❌ 没改 | ✅ 手写 RFC 8484 |
| ECH（Encrypted Client Hello） | ❌ | ❌ | ✅ Go 1.26 `EncryptedClientHelloConfigList` + uTLS |
| `--http-host-resolve`（手动 host→IP 固定） | ✅ | ✅ | 不需要（echproxy 自己做 DoH） |

**ECH/DoH 对你的实际价值**：不只是"隐私"，是**直连被半墙封锁的境外站**（DNS 污染 + SNI 阻断都解了）。

**站点是否支持 ECH 的判定**：查目标域名的 DoH HTTPS 记录（type=65）里有没有 SVCB param **key=5**。有就能走 ECH，没有只能走 L4 隧道（mihomo 式，只防 DNS/IP 层）。

---

## 四点五、Anubis 挑战分型与分工求解（2026-12-12 更新）

### 背景

SearXNG 公共实例里不少站挂了 **Anubis**（TecharoHQ 的开源反爬，proof-of-work 挑战）。实测发现 Anubis 不是一种挑战，是一个**挑战框架**，按 `algorithm` 字段分型，求解难度天差地别。此前把 oloke 的 429 误判为"实例限流"，实际是**两个独立的门**叠加，拆开看才清楚。

### 原理：Anubis 的三类挑战

Anubis 在反向代理层拦截"像浏览器的请求"（UA 含 `Mozilla`），下发挑战，过关后发签名 JWT cookie（`techaro.lol-anubis-auth`，默认 7 天，Ed25519 签名，绑定 IP 与规则 hash）。三种算法：

| 类型 | 机制 | 难度 | 需要什么客户端 |
|------|------|------|---------------|
| **metarefresh** | 挑战页带 `Refresh: 2; url=...pass-challenge?challenge=...&id=...`，客户端**等 2 秒后**跳过去拿 cookie | 极低（无任何计算） | 纯 HTTP 即可，连 JS 都不需要 |
| **fast / slow (PoW)** | 浏览器用 Web Worker 并行暴破 `SHA256(randomData+nonce)`，找到前导零达标的 nonce（难度 4 ≈ 6.5 万次哈希，6 ≈ 1670 万次） | 秒~分钟级 | 必须能跑 JS + Web Crypto 的浏览器 |

**关键**：metarefresh 的慢不是计算，是设计——它就是个定时器。等满 2 秒访问 pass-challenge 就发 cookie，**不需要浏览器、不需要算力**。

### 原理：为什么 curl 带上 cookie 还是 429

cookie 只是第一道门。SearXNG 实例本身对**请求指纹**有第二道门：

- curl / python 的 TLS ClientHello 是 OpenSSL/Go 的形状，和 UA 声明的浏览器对不上
- 任何 SearXNG 公共实例对裸 curl 都直接 429（实测 79 个里的抽样全部如此，与有没有 Anubis 无关）
- **必须用真浏览器指纹（moli 的 V8 + echproxy 的 uTLS Chrome）发请求**，cookie 只是入场券

所以完整链路是**两步分工**：

```
第 1 步（过挑战）: 纯 HTTP 客户端 → 202 + Refresh 头 → 等 2s → pass-challenge → 拿到 auth cookie
第 2 步（过内容门）: moli 带 --cookie <auth> 搜目标页 → 真浏览器指纹 → 拿到真实结果
```

第 1 步不需要 moli（也不该用 moli，moli 等的是 JS 结果页，会一直等不到）；第 2 步不需要算挑战（cookie 已在手），但**必须用 moli**（指纹门）。

### 实测证据（searx.oloke.xyz，2026-12-12）

```
1) GET /search → 202，Refresh: 2; url=/.within.website/x/cmd/anubis/api/pass-challenge?challenge=...&id=...&redir=...
2) 等 2s → GET pass-challenge → Set-Cookie: techaro.lol-anubis-auth-... ✅
3) curl 带 cookie 再请求 → 429（TLS 指纹被识别）
4) moli --cookie <auth> fetch /search → 10 条真实结果 ✅
```

对照组：priv.au 用的是 Portico PoW（另一套），moli 里能直接算完（SHA-256 暴破），不需要第 1 步分离。

### 方法论（下次别再重走）

1. **429 先分层**：先看是挑战层（202/Refresh）还是内容层（指纹 429）。两个 429 长得一样，解法完全不同。
2. **metarefresh 不要等浏览器**：它就是个 2 秒定时器，moli 的 `--wait-script` 等结果页永远等不到（页面永远停在挑战页）。纯 HTTP 三步走（GET→等→pass-challenge）10 秒搞定。
3. **cookie 不是通行证，是入场券**：拿到 cookie 后仍须真浏览器指纹发请求。curl/python 永远过不了第二道门。
4. **挑战参数在页面里，不在文档里**：`#anubis_challenge` JSON（`rules.algorithm` / `difficulty`）+ 响应头 `Refresh`，是唯二可信来源。不要背公开教程里的拼写（CSDN 等二手资料经常写错参数名）。

---

## 五、ARM64 支持（手机 chroot 场景）

- **主线 moli 有现成 `moli-aarch64-unknown-linux-gnu` 预编译包**，直接下就能用。
- 主线还专门做了鸿蒙 ARM64（`scripts/build-ohos-arm64.sh`，V8 编译 DrumBrake 解释器归档）——团队认真在搞手机端。
- **moli-stealth 没有出 release 包**（纯实验 fork），btls（BoringSSL）在 ARM64 上没验证过，要自己交叉编译（CMake + C++ 工具链 + Go 1.27）。
- **echproxy 是 Go 单二进制**，ARM64 交叉编译无压力（`GOARCH=arm64 go build`）。

---

## 六、Stravia-AI / Chikage 背景（一句话）

- Solo dev，中国。组织 2026-07 创建，4 个公开仓库。
- 核心产品 **StraviaPlatform**（⭐115）：本地自托管 Agent 基础设施，一个端口接所有 AI 客户端，带计费/团队管控/Wasm 插件市场/Tauri 桌面壳。
- **moli-stealth 是他的一次性实验**（9 月做完网络层对齐就停了，精力转去 StraviaPlatform）。
- 他做的 benchmark 仓库（codex-relay-benchmark / reasoning-relay-benchmark）是在对标转发工具（CLIProxyAPI / sub2api / CC Switch）。
- 跟你（myapi + myrelay + mysearch + mycast + moli + echproxy）对比：他做"平台"，你做"模块"。核心网关层面你并不弱，你多了代理池/SSH 下发/搜索记忆层/echproxy 出口节点这些他没有的维度。

---

## 七、决策清单（下次别再重新想）

1. **用不用 moli-stealth？** 不用。你的 echproxy 覆盖了它最值钱的网络层指纹能力（uTLS 在出口重发），还多了 DNS 污染 + SNI 阻断两层。moli-stealth 已停更、无 ARM64 包、btls 交叉编译有坑。
2. **换 moli-stealth 会改变目标站看到的指纹吗？** 不会。echproxy 在中间做 TLS 终结 + uTLS 重发，目标站看到的是 echproxy 的 uTLS Chrome_133，跟 moli 用什么 TLS 栈无关。
3. **什么时候才需要 moli-stealth？** 当你把 echproxy 从 MITM（TLS 终结）退化成 L4 透传时。那时 moli 的 TLS 直接暴露给目标站，才需要 moli 自己的 Chrome 指纹。
4. **JS 环境指纹（Canvas/WebGL）能 patch 吗？** WebGL vendor/renderer 字符串可以 patch（1 天活）。Canvas 像素 hash 是 CPU vs GPU 渲染的根本差异，patch 字符串解决不了——要么接受"强盾站过不了"，要么那几个站单独走真设备。
5. **你的架构最大优势是什么？** moli 真 JS 执行（PoW 能过）+ echproxy 的 ECH/DoH（能连被封站）+ uTLS 指纹（目标站看到 Chrome）。这三块组合是 moli-stealth 单干给不了的。
6. **待办**：① echproxy 接进 mysearch 的 `searxngmoli` provider（moli_bin + ech_proxy + ech_ca 三字段）；② uTLS 等 master ECH 增强 PR 合并后升版（Chrome_155 + 修 `HelloCustom` 长度错 411/379 坑）；③ h2 帧指纹仍是已知短板（`x/net/http2` 的 SETTINGS 非 Chrome，对严格 h2 风控的站有暴露面）；④ **Anubis 分工求解**（见四点五）：`searxngmoli` provider 增加 metarefresh 预处理——遇 202 先纯 HTTP 过挑战拿 cookie，再带 cookie 交 moli 搜；PoW 型（priv.au Portico）不走此路，moli 直接算。
