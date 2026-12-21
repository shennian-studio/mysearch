package searchlib

import (
	"math"
	"sort"
)

// RankParams 排序算法公开参数（无魔法，全部由配置提供）。
type RankParams struct {
	DecayTauDays float64 // 时间衰减 τ（天）；0 = 不做时间衰减
	DecayWeight  float64 // 时效权重系数：decayScore = exp(-天数/τ) * DecayWeight
}

// DefaultRankParams 排序默认参数，等价历史行为（τ=30 天，权重 0.1）。
func DefaultRankParams() RankParams { return RankParams{DecayTauDays: 30, DecayWeight: 0.1} }

// Ranker 检索结果打分排序算法。
// 解耦：Store 的检索流程只调用 Ranker，不关心具体打分规则；
// 换算法 = 换 Ranker 实现（注册到 registry 或直接注入），不碰检索代码。
type Ranker interface {
	// Rank 按本次查询实时相关度 + 衰减命中权重降序，并把 Score 归一化到 0-1（best=1.0）。
	Rank(items []Item, now int64) []Item
}

// QueryRanker 可选接口：排序器需要看到查询词（做相关性过滤/打分）。
// 实现它则 Store 调用 RankQuery（允许返回更少的条目 = 过滤掉不相关结果），
// 否则调用 Rank（只排序，条数不变）。
type QueryRanker interface {
	Ranker
	RankQuery(query string, items []Item, now int64) []Item
}

// CapabilityBinder 可选接口：排序器需要宿主能力（分词、词频）时实现。
// Store.SetRanker 会自动注入，插件不必知道 Store 的存在。
type CapabilityBinder interface {
	BindCapabilities(df func(string) int, tokens func(string) []string)
}

// defaultRanker 默认排序：实时相关度 + 时间衰减命中权重。
type defaultRanker struct{ p RankParams }

func (r *defaultRanker) Rank(items []Item, now int64) []Item {
	if len(items) == 0 {
		return items
	}
	tau := r.p.DecayTauDays
	if tau <= 0 {
		tau = 1e9 // 时间不衰减：exp(-days/1e9) ≈ 1
	}
	weight := r.p.DecayWeight
	if weight < 0 {
		weight = 0
	}
	sort.Slice(items, func(i, j int) bool {
		si := items[i].Score + decayScore(items[i], now, tau, weight)
		sj := items[j].Score + decayScore(items[j], now, tau, weight)
		if si != sj {
			return si > sj
		}
		// 同分按导入时间：越新越优先（知识时效）
		return items[i].CreatedAt > items[j].CreatedAt
	})
	// 归一化：最好匹配 = 1.0，其余按比例（Score 现为本次查询的实时相关度）
	if items[0].Score > 0 {
		max := items[0].Score
		for i := range items {
			if items[i].Score > 0 {
				items[i].Score = items[i].Score / max
			}
		}
	}
	return items
}

// decayScore 时效权重：距导入时间越久越低（指数 τ）。知识库时效 = 内容何时导入（created_at）。
func decayScore(it Item, now int64, tauDays, weight float64) float64 {
	if it.CreatedAt <= 0 {
		return 0
	}
	days := float64(now-it.CreatedAt) / (24.0 * 3600.0 * 1000.0)
	if days < 0 {
		days = 0
	}
	return math.Exp(-days/tauDays) * weight
}

// rankerRegistry 排序算法注册表：名字 → 工厂。默认 "default"。
// 加自定义算法 = 注册一个工厂；配置 algorithm 名字即可选用，不碰检索代码。
var rankerRegistry = map[string]func(RankParams) Ranker{
	"default": func(p RankParams) Ranker { return &defaultRanker{p} },
}

// LookupRanker 按名取排序算法；未知名字回落 default（配置错误不炸检索）。
func LookupRanker(name string, p RankParams) Ranker {
	if name != "" {
		if f, ok := rankerRegistry[name]; ok {
			return f(p)
		}
	}
	return rankerRegistry["default"](p)
}

// RegisterRanker 注册自定义排序算法（供解耦扩展；内置 default 无需注册）。
func RegisterRanker(name string, factory func(RankParams) Ranker) {
	if name != "" && factory != nil {
		rankerRegistry[name] = factory
	}
}
