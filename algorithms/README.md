# algorithms — 自定义排序/过滤脚本

`internal/searchlib` 的 LuaRanker 支持用 Lua 脚本做搜索结果的**自定义排序和过滤**。
把脚本放到 `algorithms/`（或 config 的 `algorithmScript` 路径），实现一个
`rank(items, now_ms, query)` 函数即可接入。

改脚本即生效（按 mtime 热重载），**不需要重新编译**。设置页把算法选成 `lua`
并填脚本路径即可。

## 脚本契约

```lua
function rank(items, now_ms, query)
  -- items[i] = { score=, title=, url=, snippet=, createdAt= }
  -- query: 本次查询词
  local out = {}
  for _, it in ipairs(items) do
    if 相关(it, query) then out[#out+1] = it end
  end
  table.sort(out, function(a, b) return a.score > b.score end)
  return out
end
```

- 入参 `items`：结果数组，每项含 `score`（引擎原始分）、`title`、`url`、
  `snippet`、`createdAt`（导入时间，毫秒）
- 入参 `now_ms`：当前毫秒时间戳（可用于时效加权）
- 入参 `query`：本次查询词。**省略该参数也能跑**（旧脚本兼容），但那样只能排序、
  不能过滤
- 返回值：`items` 的子集，就地写 `it.score` 后返回。**少返回 = 过滤掉**
  （返回空表是合法的，上层会回落外网检索）

### 违约保护

以下情况 `LuaRanker` 会回落默认算法，不阻塞搜索：

- 返回条数**多于**输入（不能凭空造结果）
- 同一条结果返回多次
- 返回了脚本自己新建的表（而非入参里的表）
- 脚本缺 `rank` 函数、语法错误、运行时出错

### 宿主注入的辅助函数

脚本可直接调用这两个函数（不用自己实现分词）：

```lua
tokens(text)  -- → 词数组：小写、去停用词、去单字符、词干归一、中文按二元切分
df(word)      -- → 该词在全库多少条内容里出现过（判断"稀有词"）
```

`tokens` 返回的数组已去重并排序，同样的输入永远得到同样的输出。

## 内置脚本

- `by_hits.lua`：示例——只排序不过滤（演示最小契约）
- `relevance.lua`：**相关性过滤**——解决"库内 OR 匹配只撞上一个词就返回一堆
  无关结果、把外网检索短路掉"的问题。规则和阈值都写在脚本头部，改数字即可，
  不用重新编译

## 注意

Lua 环境是沙箱（无文件/网络访问，仅 base/table/string/math/debug 标准库）。
不要依赖引擎私有字段，契约只保证上面列出的字段。
