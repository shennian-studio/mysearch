# SearXNG 公共实例清单（2026-12-12 实测）

> 来源：官方注册表 searx.space/data/instances.json（经 mihomo 日本节点 10020 抓取，325KB）
> 对照：GitHub searxng/searx-instances 的 instances.yml（79 个）
> ECH 探测：经 1molchuan DoH 查 HTTPS 记录 key=5 + 本地 echproxy 实测

## 结论速览

- 官方 yml 共 **79** 个，注册表 http 共 **91** 个（含 12 个 .onion 隐藏服务）
- 支持 ECH（HTTPS 记录含 ech 参数）的只有 **3 个**（79 https 实例全量 DoH 探测，0 失败）
- 无 ECH 的 75 个抽样 8 个走 mihomo 日本节点（10020）+ moli：5 个能搜（含 tiekoetter 反超）、2 个超时、1 个半通
- echproxy 实测：priv.au 完整可用（ECH+PoW+结果）；tiekoetter ECH 通但 PoW 在 moli 里算不出；eshnetwork 直连 IP 超时但经代理搜索正常
- 经 mihomo 日本节点（10020）+ moli 复测：eshnetwork 搜索拿到 10 条真实结果（半死但能用）；tiekoetter 搜索页 Portico PoW 卡死（`Hashes checked: 0`）

## 额外实测（echproxy + moli，用户指定 4 站）

| 实例 | ECH记录 | 首页 | 搜索 | 备注 |
|------|---------|------|------|------|
| https://searxng.website | 无 | ✅ | ✅ **22 条结果** | 无 PoW，直连 429（非浏览器）/ moli 正常 |
| https://xka.cz | 无 | ✅ | ✅ **10 条结果** | 无 PoW |
| https://searxng.jaydenha.uk | 无 | ✅ | ✅ **10 条结果** | 无 PoW |
| https://searx.oloke.xyz | 无 | ✅ | ✅ **10 条结果**（纯 HTTP 过 metarefresh 拿 cookie → moli 带 cookie 搜） | Anubis metarefresh 弱挑战纯 HTTP 三步可解；后续必须真浏览器指纹，curl 带 cookie 仍 429。原理见沉淀文档《四点五》 |

> 注：这 4 站的 HTTPS 记录均无 ech 参数（ECH 探测为"无"），但经 echproxy（DoH 解析真实 IP + 普通 TLS 上游）+ moli 均可打开。前 3 站搜索直接可用。

### Anubis 挑战类型（oloke 实测）

oloke 用的是 Anubis 的 **metarefresh**（弱挑战），不是 PoW：挑战页 202 + `Refresh: 2` 头指向 pass-challenge，
等 2 秒后访问该 URL 即发 `techaro.lol-anubis-auth` cookie（7 天有效），**无需任何 JS**。

- PoW 型（priv.au 的 Portico / Anubis fast）：需 SHA-256 暴力的解 nonce，moli 的 Web Crypto 在 tiekoetter 上算不出（`Hashes checked: 0`）
- metarefresh 型（oloke）：纯 HTTP 即可过（等 2s + 一次 GET 拿 auth cookie），但**后续请求必须用真浏览器带 cookie**——curl/python 带上 cookie 仍被 SearXNG 以 429 拒绝（TLS 指纹识别）。实测：python 拿 cookie → `moli --cookie <auth> fetch` → 10 条结果

CSDN 那篇《Python爬虫 绕过Anubis PoW反爬》正文被安全验证挡住未取到，但公开资料（Anubis 官方 FAQ、`anubis-solver` 系开源实现）已确认上述流程。

## ECH 可用实例（优先）

| 实例 | ECH | echproxy 实测 |
|------|-----|--------------|
| https://priv.au | ✅ | ECH=true；curl 429（非浏览器）；**moli 过 PoW 拿到真实结果** |
| https://searx.tiekoetter.com | ✅ | ECH=true；经日本节点+moli 首页可打开，但 Portico PoW（Web Crypto）在 moli 里 `Hashes checked: 0` 算不出来，搜索页卡死。**搜索功能完全不可用** |
| https://searxng.eshnetwork.space | ✅(记录) | ⚠️ **半死**：echproxy 直连那条 IP（173.66.2.41）超时，但经日本节点+moli 搜索正常拿到 10 条结果。站本身活着，只是直连 IP 这条路不通 |

## 双路实测汇总（2026-12-12 全量复测）

| 实例 | ECH记录 | echproxy直连 | mihomo日本节点(10020) | 结论 |
|------|---------|-------------|----------------------|------|
| priv.au | ✅ | ✅ 完整（PoW过） | — | **首选** |
| searx.tiekoetter.com | ✅ | ❌ PoW卡死(0哈希) | ✅ 3条（PoW过了） | 双路互补 |
| searxng.eshnetwork.space | ✅(记录) | ❌ IP超时 | ✅ 10条 | 走代理可用 |
| searx.oloke.xyz | 无 | ⚠️ metarefresh可过但429 | ✅ 10条 | 走代理（或echproxy+cookie+moli） |
| searxng.website | 无 | ✅ 22条 | ✅ 12条 | 双通 |
| xka.cz | 无 | ✅ 10条 | ✅ 10条 | 双通 |
| searxng.jaydenha.uk | 无 | ✅ 10条 | ❌ 超时 | 只ECH通 |
| search.rhscz.eu | 无 | 未测 | ✅ 10条 | 代理可用 |
| search.inetol.net | 无 | ❌ JS墙 | ⚠️ 仅1条 | 基本不可用 |
| paulgo.io | 无 | 429 | ❌ 超时 | 不可用 |

**规律**：同一个站两条路结果可能相反（tiekoetter/jaydenha），因为卡点分别是 PoW 计算环境和出口 IP 信誉，与 ECH 有无无关。75 个无 ECH 实例未逐个实测（抽样 8 个，5 通）。

## 全部官方实例（79）

| # | 实例 | grade | ECH |
|---|------|-------|-----|
| 1 | https://anonsearch.win | A+ | — |
| 2 | https://baresearch.org | A+ | — |
| 3 | https://failsearx.culturanerd.it | A+ | — |
| 4 | https://find.xenorio.xyz | A+ | — |
| 5 | https://grep.vim.wtf | A+ | — |
| 6 | https://kantan.cat | A+ | — |
| 7 | https://libresearch.space | A+ | — |
| 8 | https://opnxng.com | A+ | — |
| 9 | https://oziway.net | A+ | — |
| 10 | https://paulgo.io | A+ | — |
| 11 | https://priv.au | A+ | ✅ |
| 12 | https://sear.lurx.net | A+ | — |
| 13 | https://search.anoni.net | A+ | — |
| 14 | https://search.banke.cloud | A+ | — |
| 15 | https://search.catboy.house | A+ | — |
| 16 | https://search.chocolatemoo53.com | A+ | — |
| 17 | https://search.dnslister.com | D | — |
| 18 | https://search.einfachzocken.eu | D | — |
| 19 | https://search.ethibox.fr | D | — |
| 20 | https://search.femboy.ad | A+ | — |
| 21 | https://search.hbubli.cc | A+ | — |
| 22 | https://search.im-in.space | A+ | — |
| 23 | https://search.incyberia.net | A+ | — |
| 24 | https://search.inetol.net | A+ | — |
| 25 | https://search.jeremyh.xyz | A+ | — |
| 26 | https://search.liuzj.net | A+ | — |
| 27 | https://search.lumy.live | A+ | — |
| 28 | https://search.minus27315.dev | A+ | — |
| 29 | https://search.mizuki.st | D | — |
| 30 | https://search.pereira.is | A+ | — |
| 31 | https://search.pi.vps.pw | A+ | — |
| 32 | https://search.privacyredirect.com | A+ | — |
| 33 | https://search.rhscz.eu | A+ | — |
| 34 | https://search.rowie.at | A+ | — |
| 35 | https://search.seddens.net | - | — |
| 36 | https://search.serpensin.com | A+ | — |
| 37 | https://search.undertale.uk | A+ | — |
| 38 | https://search.unredacted.org | B | — |
| 39 | https://search.utilibre.org | A+ | — |
| 40 | https://search.yuri.llc | A+ | — |
| 41 | https://search.zina.dev | A+ | — |
| 42 | https://searx.dresden.network | C | — |
| 43 | https://searx.idler.me | A+ | — |
| 44 | https://searx.linxx.net | A+ | — |
| 45 | https://searx.mbuf.net | C | — |
| 46 | https://searx.mxchange.org | A+ | — |
| 47 | https://searx.namejeff.xyz | A+ | — |
| 48 | https://searx.oloke.xyz | A+ | — |
| 49 | https://searx.ononoki.org | A+ | — |
| 50 | https://searx.party | A+ | — |
| 51 | https://searx.rajimayur.me | A+ | — |
| 52 | https://searx.redgarden.cv | D | — |
| 53 | https://searx.rhscz.eu | A+ | — |
| 54 | https://searx.ro | A+ | — |
| 55 | https://searx.sev.monster | None | — |
| 56 | https://searx.thefloatinglab.world | A+ | — |
| 57 | https://searx.tiekoetter.com | A+ | ✅ |
| 58 | https://searx.tsmdt.de | D | — |
| 59 | https://searxng.bassblitzed.net | A+ | — |
| 60 | https://searxng.buffon.cloud | A+ | — |
| 61 | https://searxng.canine.tools | - | — |
| 62 | https://searxng.cups.moe | D | — |
| 63 | https://searxng.deggo.fyi | A+ | — |
| 64 | https://searxng.eshnetwork.space | A+ | ✅ |
| 65 | https://searxng.gdebest.net | A+ | — |
| 66 | https://searxng.jaydenha.uk | A+ | — |
| 67 | https://searxng.moonshadow.dev | C | — |
| 68 | https://searxng.paralaxitaentomology.org | A+ | — |
| 69 | https://searxng.shreven.org | A+ | — |
| 70 | https://searxng.site | - | — |
| 71 | https://searxng.tr | D | — |
| 72 | https://searxng.website | A+ | — |
| 73 | https://searxng.wuemeli.com | D | — |
| 74 | https://shrt.win | A+ | — |
| 75 | https://sx.catgirl.cloud | B | — |
| 76 | https://sx.xo.st | A+ | — |
| 77 | https://www.gruble.de | A+ | — |
| 78 | https://www.isci.si | A+ | — |
| 79 | https://xka.cz | A+ | — |

## 注册表独有（不在官方 yml）

- 12 个 `.onion` 隐藏服务（注册表 alternativeUrls），HTTPS 清单未收录
- `https://auth.seddens.net/?rd=https://search.seddens.net`（登录跳转，非搜索入口）
- 官方有但注册表无：`https://search.seddens.net`（重定向到 auth）

## 国外搜索引擎双路实测（ECH 直连 vs mihomo 日本节点）

| 站点 | ECH 直连 | mihomo 日本节点(10020) | 结论 |
|------|---------|------------------------|------|
| Bing（cn.bing.com） | —（国内直连） | — | ✅ 10 条结果（已有 bing-moli） |
| Ecosia | 必应壳（标题"Microsoft 必应"） | Cloudflare "Just a moment" | ❌ 无独立价值（被 Bing 覆盖） |
| Startpage | 超时 | Anubis 挑战页（JS 未载入） | ❌ 两路皆不可用 |
| SearchEncrypt | 超时 | 超时 | ❌ 站点本身不可达 |
| Marginalia | ✅ 等墙后 101 链接 | ✅（同上） | ✅ 已接为 `marginalia-moli` |
| Mojeek | Captcha | — | ❌ 验证码墙 |
| Yandex | 验证码 | 验证码 | ❌ |
| Brave | 验证码页 | — | ❌ |
| Google | 响应头超时 | — | ❌ |
| DuckDuckGo (html) | 等不到结果 | — | ❌ |
| Perplexity | 空壳（纯 SPA） | — | ❌ 服务端零内容 |

**规律**：服务端渲染的（SearXNG/Margialia/国内三站）能过；纯前端 SPA 或验证码墙过不了，与走 ECH 还是 mihomo 无关。

## 聚合机制（mysearch 内置）

mysearch 的 SearXNG 源不再用写死的实例清单，而是**从 searx.space 官方注册表拉取**（6 小时缓存）：

- `GET /api/searxng/instances` → 聚合表（当前 63 个：A+ 61 / B 2），每条带**推荐访问方式**标注
- `POST /api/searxng/test` → 单站真探一次（`{url, mode, query}`，mode = direct / mihomo / ech+moli）
- **按标注自动选出口**：provider 逐站读标注，`mihomo` 的走代理节点，`ech+moli` 的走 echproxy（DoH+ECH），`direct` 走直连
- 出口映射配在实例 `extra.egress`（JSON）：`{"mihomo":"http://192.168.31.213:10020","ech":"http://127.0.0.1:10090"}`
- 注册表源本身在境外，拉取时用 `egress.mihomo`（否则 204 直连不通，会回落内置清单）
- 前端配置页有「SearXNG 聚合实例」区块：列表 + 标注 + 逐站测试按钮

### 挑战处理与"不可用"标注（2026-12-13 更新）

**Anubis 分型在实践中会变**：oloke 早期是 metarefresh（纯 HTTP 可解），现在换成 **Anubis v1.29 PoW 版**
（页面带 `anubis_challenge` / `difficulty` / `algorithm`，HTTP 202）。

实测 **moli 解不了 v1.29 的 PoW**：`--wait-script` 等结果出现，25 秒与 90 秒均超时
（PoW 需要 Web Worker/WASM，moli 的 JS 环境跑不动）。因此这类站实际不可用。

**mysearch 侧的处理**：
- `searxng-moli` 已实现 **metarefresh 预处理**：纯 HTTP 过挑战拿 cookie → 带 cookie 交给 moli 取结果
  （moli 是一次性进程不保留 cookie，所以分工是"HTTP 解 metarefresh、浏览器解 PoW"）
- 嗅探器标注 `mode=blocked` 的实例会被**自动跳过**（不再浪费一次搜索时间）

**嗅探器这轮修的三处**：
1. 探测 URL 从**首页**改为**搜索页**（`/search?q=probe`）—— 挑战只在具体请求上触发，探首页会漏判
2. 挑战检测不再只在 HTTP 200 时做（Anubis 挑战页返回 **202**）
3. `blocked` 的站也写入标注文件（省略会让 mysearch 沿用旧的乐观标注）

### 实测结论（重要）

- **`searxng-moli`（浏览器通道）走聚合表可用**：63 站按标注自动选出口，实测命中 `search.banke.cloud` 拿到真实结果。
- **`searxng`（HTTP/JSON 通道）对这些站无效**：多数实例禁用了 `format=json`（403），且即使 HTML 通道也因 curl 指纹被 429 —— **只有真浏览器能过**。HTTP 通道只对少数开放 API 的实例有效。

### 嗅探器 → 标注文件（闭环，不用改代码）

嗅探器可以直接输出 **mysearch 可直接消费的标注文件**：

```bash
cd /mnt/shared/echproxy
./run/sniff -list instances.txt -proxy http://127.0.0.1:10090 -ca run/ca.pem \
             -annotations /mnt/shared/mysearch/data/annotations.json
```

mysearch 侧指定该文件（两种方式，二选一）：

```bash
# 1) 环境变量（全局生效）
MYSEARCH_ANNOTATIONS=/path/to/annotations.json ./mysearch -config config.json

# 2) 实例 extra（推荐，可按实例配）
#    instances[*].extra.annotations_file = "/path/to/annotations.json"
```

优先级：**外部标注 > 内置 knownModes**。标注文件改动 **5 分钟内生效**（无需重启、无需重新编译），
因为外部标注会在每次返回聚合表时重新套用（包括命中 6 小时缓存的情况）。

标注格式：

```json
{
  "https://priv.au": { "mode": "ech+moli", "note": "none；直连: fail...；代理: 200 (8187 bytes)" },
  "https://xka.cz":  { "mode": "direct",   "note": "none；直连: 200 (8026 bytes)；代理: 200 (8026 bytes)" }
}
```

### 嗅探器（echproxy 仓库 cmd/sniff）

把上述判断做成可复用工具，输出每站推荐方式 + 挑战类型：

```bash
cd /mnt/shared/echproxy && go build -o run/sniff ./cmd/sniff
./run/sniff -list instances.txt -proxy http://127.0.0.1:10090 -ca /mnt/shared/echproxy/run/ca.pem -json out.json
```

判定逻辑：直连 200 → `direct`；代理 200 且有 ECH → `ech+moli`；代理 200 → `mihomo`；有 ECH 记录 → `ech+moli`（需自行配出口）；否则 `blocked`。202/429/403 视为"连上但被拒"，不算可用。
