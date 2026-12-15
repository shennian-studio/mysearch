// Package score 实现"奇技淫巧"：搜索前先查本地库，给可信度打分。
// 高可信直接返回缓存；低可信原样请上游。知识只积累不消亡。
package score

import (
	"sort"

	"mysearch/internal/memory"
	"mysearch/internal/search"
)

// Decision 中间层决策
type Decision struct {
	UseCache   bool
	Outcome    *search.Outcome
	Candidates []memory.FTSHit
	Key        string
}

// Evaluate 搜索前评估：
// 1) 精确语义命中 → 用 confidenceMin 阈值决定是否直接返回
// 2) 未精确命中 → FTS 倒排候选，取最高分，超过阈值则返回
// confidenceMin/threshold 由配置给出（0-100）
func Evaluate(store *memory.Store, key, query string, confidenceMin, threshold int) Decision {
	d := Decision{Key: key}
	if store == nil {
		return d
	}
	// 1) 精确命中（同一 query）：直接返回，无需阈值。
	//    阈值只用于 FTS 模糊命中——同 query 重复搜索是最强复用信号。
	if out, ok := store.Lookup(key); ok {
		d.UseCache = true
		d.Outcome = out
		return d
	}
	// 2) 倒排候选
	hits := store.SearchFTS(query, 10)
	d.Candidates = hits
	if len(hits) == 0 {
		return d
	}
	// 排序：confidence 主，hit_count 次，last_hit_at 次之
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].Confidence != hits[j].Confidence {
			return hits[i].Confidence > hits[j].Confidence
		}
		if hits[i].HitCount != hits[j].HitCount {
			return hits[i].HitCount > hits[j].HitCount
		}
		return hits[i].LastHitAt > hits[j].LastHitAt
	})
	best := hits[0]
	if best.Confidence >= threshold {
		if out, _, _ := store.ByID(best.ID); out != nil {
			d.UseCache = true
			d.Outcome = out
		}
	}
	return d
}

// Params 置信度算法公开参数（无魔法，全部由配置提供）。
type Params struct {
	Base    int // 基线分（0-100）
	Step8   int // 结果数 >=8 加分
	Step4   int // 结果数 >=4 加分
	Step2   int // 结果数 >=2 加分
	Step1   int // 结果数 ==1 加分
	Engine3 int // 独立引擎数 >=3 加分
	Engine2 int // 独立引擎数 >=2 加分
	Answer  int // 带 answer/summary 加分
	Max     int // 上限（0-100）
}

// DefaultParams 置信度默认参数，等价历史行为。
func DefaultParams() Params {
	return Params{Base: 40, Step8: 30, Step4: 20, Step2: 10, Step1: 5, Engine3: 15, Engine2: 8, Answer: 10, Max: 100}
}

// Rate 给一次新搜索结果打分（0-100），沉淀到记忆层时的初始可信度。
// 规则：结果越多越可信；有多个独立引擎命中更可信；有 answer/summary 加分。
func Rate(out search.Outcome, p Params) int {
	s := p.Base
	n := len(out.Results)
	switch {
	case n >= 8:
		s += p.Step8
	case n >= 4:
		s += p.Step4
	case n >= 2:
		s += p.Step2
	case n == 1:
		s += p.Step1
	}
	engines := map[string]bool{}
	for _, r := range out.Results {
		if r.Engine != "" {
			engines[r.Engine] = true
		}
	}
	if len(engines) >= 3 {
		s += p.Engine3
	} else if len(engines) >= 2 {
		s += p.Engine2
	}
	if out.Answer != "" {
		s += p.Answer
	}
	if p.Max > 0 && s > p.Max {
		s = p.Max
	}
	if s < 0 {
		s = 0
	}
	return s
}
