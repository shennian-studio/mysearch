-- 示例自定义排序：被点得多的结果优先（hit_count 越高越靠前）
-- 契约：rank(items, now_ms) 就地写 it.score，并按 score 降序返回 items
function rank(items, now_ms)
  for _, it in ipairs(items) do
    it.score = it.score + it.hitCount * 0.3
  end
  table.sort(items, function(a, b) return a.score > b.score end)
  return items
end
