# docs — 文档索引

本目录是 mysearch 的文档区。按用途分类索引；**部署/架构/API 参考见仓库根
[README.md](../README.md)**，这里是探索与方案沉淀。

## 部署

| 文档 | 内容 |
|---|---|
| [部署指南.md](部署指南.md) | 完整部署：mysearch + moli + echproxy + mihomo + searxng 的安装/配置/启动 |

## 方案与调研

| 文档 | 内容 |
|---|---|
| [ECH-出口节点-moli方案.md](ECH-出口节点-moli方案.md) | ECH 出口节点 + moli 真浏览器：打通被封锁境外的方案（450 行详案） |
| [ECH-代理方案.md](ECH-代理方案.md) | ECH + DoH 正向代理方案（供 moli / mysearch 访问境外） |
| [moli调研结论-自用定位.md](moli调研结论-自用定位.md) | moli 的定位结论：serve（常驻 CDP）vs cli（一次性），强弱依赖决策 |
| [moli与ECH指纹体系沉淀.md](moli与ECH指纹体系沉淀.md) | moli / moli-stealth / echproxy 指纹体系沉淀（指纹、UA、TLS 细节） |
| [searxng公共实例清单.md](searxng公共实例清单.md) | SearXNG 公共实例清单（2026-12-12 实测，含可用性/延迟） |

## 反思

| 文档 | 内容 |
|---|---|
| [反思-时效与去重.md](反思-时效与去重.md) | 开发反思：时效与去重（这轮里犯的错，沉淀为原则） |
| [搜索库定位转变.md](搜索库定位转变.md) | 搜索库从"缓存层"改为"独立历史档案"：原因、实测数据、配置开关 |
| [搜索策略-额度优先与灵活组合.md](搜索策略-额度优先与灵活组合.md) | 默认只问一个源（省额度）；minResults/maxProviders 折中；provider 逗号列表点名组合 |

## 其他

- `algorithms/README.md`（仓库根）：Lua 自定义排序脚本契约
