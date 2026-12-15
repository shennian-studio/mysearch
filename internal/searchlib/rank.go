package searchlib

import (
	"math"
	"sort"
)

// RankParams 排序算法公开参数（无魔法，全部由配置提供）。
type RankParams struct {
	DecayTauDays float64 // 时间衰减 τ（天）；0 = 不做时间衰减（hit_count 权重仍生效）
	DecayWeight  float64 // 命中权重系数：decayScore = exp(-days/τ) * HitCount * DecayWeight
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
		return items[i].LastHitAt > items[j].LastHitAt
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

// decayScore 命中权重：距上次命中越久越低（指数 τ），hit_count 越高越高。
func decayScore(it Item, now int64, tauDays, weight float64) float64 {
	if it.LastHitAt <= 0 {
		return 0
	}
	days := float64(now-it.LastHitAt) / (24.0 * 3600.0 * 1000.0)
	if days < 0 {
		days = 0
	}
	return math.Exp(-days/tauDays) * float64(it.HitCount) * weight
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
