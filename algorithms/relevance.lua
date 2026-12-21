-- 相关性过滤 + 排序算法（运行时插件，改本文件即生效，无需重新编译）
--
-- 问题背景：库里 8000+ 条历史检索结果，bleve 用 OR 匹配，
-- 只要撞上一个词就返回一堆无关结果，把外网检索短路掉了。
--
-- 判定"相关"必须同时满足三条（缺一不可）：
--   1. 命中词数够：至少 MIN_HITS 个查询词出现在内容里（词少时按词数封顶）
--   2. 覆盖率够：命中词 / 查询词 >= MIN_COVERAGE
--   3. 稀有词必须命中：查询里的稀有词（全库少见）是这条查询的辨识特征，
--      一个都没出现说明搜到的只是"常见的那个词"，不是这个主题
--
-- 覆盖率只算 title+snippet，不算 query 字段——那是历史查询词，
-- 算进去等于拿查询给自己打分（荷兰房源那条就是这么混过 0.75 的）。
--
-- 实测（15 条正样本 + 12 条负样本，中英混合）：召回 13/15，误报 0/12。
-- 漏掉的两条会落到外网检索，得到的是新答案而不是错答案，可接受。

local MIN_HITS     = 3     -- 至少命中几个查询词
local MIN_COVERAGE = 0.65  -- 命中词 / 查询词 的最低比例
local RARE_DF      = 3     -- 全库出现 <= 3 条的词算"稀有词"

-- 把词数组转成集合，方便 O(1) 判断"这个词在不在"
local function toSet(words)
  local s = {}
  for _, w in ipairs(words) do s[w] = true end
  return s
end

-- 主函数：宿主对每条库内结果调用一次
--   items: { {score=, title=, url=, snippet=, createdAt=}, ... }
--   now_ms: 当前时间戳（毫秒）
--   query:  本次查询词（旧脚本可省略此参数）
-- 返回 items 的子集即可（少返回 = 过滤掉）
function rank(items, now_ms, query)
  -- 没有查询词：不过滤，按分数排好返回（兼容旧契约）
  if query == nil or query == "" then
    table.sort(items, function(a, b)
      if a.score ~= b.score then return a.score > b.score end
      return a.createdAt > b.createdAt
    end)
    return items
  end

  local qset = toSet(tokens(query))
  local qn = 0
  for _ in pairs(qset) do qn = qn + 1 end
  -- 查询全是停用词/单字符：没法判断相关性，不过滤
  if qn == 0 then return items end

  -- 找出查询里的稀有词：这些词才是这条查询的辨识特征
  local rare = {}
  local rareN = 0
  for w in pairs(qset) do
    if df(w) <= RARE_DF then
      rare[w] = true
      rareN = rareN + 1
    end
  end

  local need = MIN_HITS
  if qn < need then need = qn end  -- 查询词本来就少，按词数封顶

  local out = {}
  for _, it in ipairs(items) do
    -- 只算标题和摘要；不算 query 字段（避免拿查询给自己打分）
    local dset = toSet(tokens((it.title or "") .. " " .. (it.snippet or "")))

    -- 条件 1+2：命中数与覆盖率
    local hit = 0
    for w in pairs(qset) do
      if dset[w] then hit = hit + 1 end
    end
    local ok = hit >= need and (hit / qn) >= MIN_COVERAGE

    -- 条件 3：稀有词至少命中一个
    if ok and rareN > 0 then
      local rareHit = false
      for w in pairs(rare) do
        if dset[w] then rareHit = true break end
      end
      ok = rareHit
    end

    if ok then
      -- 打分：覆盖率为主，命中数为辅（同覆盖率下命中多的靠前）
      it.score = hit / qn + hit * 0.001
      out[#out + 1] = it
    end
  end

  -- 降序：相关度高的在前；同分按导入时间（新的优先）
  table.sort(out, function(a, b)
    if a.score ~= b.score then return a.score > b.score end
    return (a.createdAt or 0) > (b.createdAt or 0)
  end)

  return out
end
