# SearXNG 公共实例清单（2026-12-12 实测）

> 来源：官方注册表 searx.space/data/instances.json（经 mihomo 日本节点 10020 抓取，325KB）
> 对照：GitHub searxng/searx-instances 的 instances.yml（79 个）
> ECH 探测：经 1molchuan DoH 查 HTTPS 记录 key=5 + 本地 echproxy 实测

## 结论速览

- 官方 yml 共 **79** 个，注册表 http 共 **91** 个（含 12 个 .onion 隐藏服务）
- 支持 ECH（HTTPS 记录含 ech 参数）的只有 **3 个**
- 其中 echproxy 实测 ECH 握手成功的 **3 个**（含 eshnetwork 记录层），但真正能完整搜索的只有 **priv.au**
- searx.tiekoetter.com：ECH 通、首页可开，但 PoW（Web Crypto）在 moli 里算不完
- searxng.eshnetwork.space：IP 直连超时，**任何客户端都打不开**（用户浏览器直连同样失败）

## ECH 可用实例（优先）

| 实例 | ECH | echproxy 实测 |
|------|-----|--------------|
| https://priv.au | ✅ | ECH=true；curl 429（非浏览器）；**moli 过 PoW 拿到真实结果** |
| https://searx.tiekoetter.com | ✅ | ECH=true；首页 moli 可打开，但 Portico PoW（Web Crypto）在 moli 里算不完（`Working on the proof` 一直转），搜索拿不到结果 |
| https://searxng.eshnetwork.space | ✅(记录) | ❌ **不可用**：DoH 有 ECH 记录，但真实 IP `173.66.2.41:443` 直连超时（502），任何客户端都打不开 |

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
