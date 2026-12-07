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

// Rate 给一次新搜索结果打分（0-100），沉淀到记忆层时的初始可信度。
// 规则：结果越多越可信；有多个独立引擎命中更可信；有 answer/summary 加分。
func Rate(out search.Outcome) int {
	s := 40
	n := len(out.Results)
	switch {
	case n >= 8:
		s += 30
	case n >= 4:
		s += 20
	case n >= 2:
		s += 10
	case n == 1:
		s += 5
	}
	engines := map[string]bool{}
	for _, r := range out.Results {
		if r.Engine != "" {
			engines[r.Engine] = true
		}
	}
	if len(engines) >= 3 {
		s += 15
	} else if len(engines) >= 2 {
		s += 8
	}
	if out.Answer != "" {
		s += 10
	}
	if s > 100 {
		s = 100
	}
	if s < 0 {
		s = 0
	}
	return s
}
