package score

import (
	"testing"

	"mysearch/internal/search"
)

func mkResults(n int, engines ...string) []search.Result {
	out := make([]search.Result, n)
	for i := range out {
		out[i] = search.Result{Title: "t", URL: "https://e.com/x", Engine: ""}
		if len(engines) > 0 {
			out[i].Engine = engines[i%len(engines)]
		}
	}
	return out
}

func TestRateResultCountTiers(t *testing.T) {
	p := DefaultParams()
	cases := []struct {
		n    int
		want int
	}{
		{0, 40}, {1, 45}, {2, 50}, {3, 50}, {4, 60}, {7, 60}, {8, 70}, {10, 70},
	}
	for _, c := range cases {
		got := Rate(search.Outcome{Results: mkResults(c.n)}, p)
		if got != c.want {
			t.Errorf("n=%d 期望 %d 得 %d", c.n, c.want, got)
		}
	}
}

func TestRateEngineBonus(t *testing.T) {
	p := DefaultParams()
	// 1 结果 + 2 个独立引擎 → Base+Step1+Engine2
	got := Rate(search.Outcome{Results: mkResults(2, "a", "b")}, p)
	if got != 50+8 {
		t.Errorf("2 引擎期望 %d 得 %d", 58, got)
	}
	// 3 独立引擎 → +Engine3
	got = Rate(search.Outcome{Results: mkResults(3, "a", "b", "c")}, p)
	if got != 50+15 {
		t.Errorf("3 引擎期望 %d 得 %d", 65, got)
	}
}

func TestRateAnswerAndCap(t *testing.T) {
	p := DefaultParams()
	got := Rate(search.Outcome{Answer: "有答案"}, p)
	if got != 50 {
		t.Errorf("Answer 期望 40+10=50 得 %d", got)
	}
	// 理论上限：40+30(step8)+15(engine3)+10(answer)=95，cap 100 不截断
	got = Rate(search.Outcome{Answer: "x", Results: mkResults(10, "a", "b", "c")}, p)
	if got != 95 {
		t.Errorf("上限期望 95 得 %d", got)
	}
	// 自定义 Max 截断：95 → 90
	p.Max = 90
	got = Rate(search.Outcome{Answer: "x", Results: mkResults(10, "a", "b", "c")}, p)
	if got != 90 {
		t.Errorf("自定义 cap 期望 90 得 %d", got)
	}
}

func TestRateNoNegative(t *testing.T) {
	p := DefaultParams()
	p.Base = -10 // 防回归：不应出负分
	got := Rate(search.Outcome{}, p)
	if got < 0 {
		t.Errorf("不应为负: %d", got)
	}
}
