# algorithms — 自定义排序/评分脚本

`internal/searchlib` 的 LuaRanker 支持用 Lua 脚本做搜索结果的自定义排序。
把脚本放到 `algorithms/`（或 config 的 `algorithmScript` 路径），实现一个
`rank(items, now_ms)` 函数即可接入。

## 脚本契约

```lua
-- 就地改 it.score，并按 score 降序返回 items
function rank(items, now_ms)
  for _, it in ipairs(items) do
    -- it.score 是引擎原始分；it.hitCount 是历史点击次数
    it.score = it.score + it.hitCount * 0.3
  end
  table.sort(items, function(a, b) return a.score > b.score end)
  return items
end
```

- 入参 `items`：结果数组，每项至少含 `score`（引擎原始分）、`hitCount`（历史点击次数）
- 入参 `now_ms`：当前毫秒时间戳（可用于时效加权）
- 返回值：排序后的 items（就地写 `it.score` 后返回）
- 脚本缺 `rank` 函数、语法错误或运行时 panic：`LuaRanker` 会回落默认排序，不阻塞搜索

## 内置脚本

- `by_hits.lua`：示例——被点得多的结果优先（`hit_count` 越高越靠前）

## 注意

Lua 环境是沙箱（无文件/网络访问，仅标准 math/string/table）。不要依赖引擎
私有的字段，契约只保证 `score` 与 `hitCount`。
