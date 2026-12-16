// Package score 给搜索结果打可信度分（0-100），供沉淀/展示。
// 结果越多、独立引擎越多、带 answer 越可信；知识只积累不消亡。
package score

import (
	"mysearch/internal/search"
)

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
