package score

import (
	"path/filepath"
	"testing"

	"mysearch/internal/memory"
	"mysearch/internal/search"
)

func newStore(t *testing.T) *memory.Store {
	t.Helper()
	st, err := memory.Open(filepath.Join(t.TempDir(), "m.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func TestRateMoreResultsHigher(t *testing.T) {
	one := Rate(search.Outcome{Results: []search.Result{{Title: "a"}}}, DefaultParams())
	many := Rate(search.Outcome{Results: []search.Result{
		{Title: "a"}, {Title: "b"}, {Title: "c"}, {Title: "d"}, {Title: "e"},
	}}, DefaultParams())
	if many <= one {
		t.Errorf("more results should score higher: %d vs %d", many, one)
	}
}

func TestRateMultipleEnginesBonus(t *testing.T) {
	single := Rate(search.Outcome{Results: []search.Result{
		{Title: "a", Engine: "bing"}, {Title: "b", Engine: "bing"},
	}}, DefaultParams())
	multi := Rate(search.Outcome{Results: []search.Result{
		{Title: "a", Engine: "bing"}, {Title: "b", Engine: "baidu"}, {Title: "c", Engine: "ddg"},
	}}, DefaultParams())
	if multi <= single {
		t.Errorf("multiple engines should score higher: %d vs %d", multi, single)
	}
}

func TestRateAnswerBonus(t *testing.T) {
	base := search.Outcome{Results: []search.Result{{Title: "a"}}}
	withAnswer := base
	withAnswer.Answer = "答案"
	if Rate(withAnswer, DefaultParams()) <= Rate(base, DefaultParams()) {
		t.Error("answer should add score")
	}
}

func TestRateBounds(t *testing.T) {
	if got := Rate(search.Outcome{}, DefaultParams()); got < 0 || got > 100 {
		t.Errorf("score out of range: %d", got)
	}
	huge := search.Outcome{
		Answer: "a",
		Results: []search.Result{
			{Title: "1", Engine: "e1"}, {Title: "2", Engine: "e2"}, {Title: "3", Engine: "e3"},
			{Title: "4", Engine: "e4"}, {Title: "5", Engine: "e5"}, {Title: "6", Engine: "e6"},
			{Title: "7", Engine: "e7"}, {Title: "8", Engine: "e8"}, {Title: "9", Engine: "e9"},
			{Title: "10", Engine: "e10"},
		},
	}
	if got := Rate(huge, DefaultParams()); got > 100 {
		t.Errorf("score should cap at 100, got %d", got)
	}
}

func TestEvaluateExactHitUsesCache(t *testing.T) {
	st := newStore(t)
	key := memory.SemanticKey("go 语言", nil)
	payload := `{"results":[{"title":"Go 官网","url":"https://go.dev"}],"provider":"bing"}`
	_ = st.Save(key, "go 语言", "bing", payload, "{}", 90)

	d := Evaluate(st, key, "go 语言", 80, 60)
	if !d.UseCache {
		t.Fatal("exact hit should use cache")
	}
	if d.Outcome == nil || len(d.Outcome.Results) != 1 {
		t.Fatalf("cached outcome missing: %+v", d.Outcome)
	}
	if !d.Outcome.FromCache {
		t.Error("outcome should be marked FromCache")
	}
}

func TestEvaluateMissDoesNotUseCache(t *testing.T) {
	st := newStore(t)
	d := Evaluate(st, memory.SemanticKey("nothing", nil), "nothing", 80, 60)
	if d.UseCache {
		t.Error("miss should not use cache")
	}
}

func TestEvaluateFTSCandidateBelowThreshold(t *testing.T) {
	st := newStore(t)
	// 低可信度的相近条目
	_ = st.Save(memory.SemanticKey("golang 教程", nil), "golang 教程", "bing", `{"results":[]}`, "{}", 30)
	d := Evaluate(st, memory.SemanticKey("golang 教程 2", nil), "golang 教程", 80, 70)
	if d.UseCache {
		t.Error("candidate below threshold should not be cached")
	}
	if len(d.Candidates) == 0 {
		t.Error("candidates should still be reported")
	}
}

func TestEvaluateFTSCandidateAboveThreshold(t *testing.T) {
	st := newStore(t)
	_ = st.Save(memory.SemanticKey("golang 教程", nil), "golang 教程", "bing",
		`{"results":[{"title":"Go","url":"https://go.dev"}]}`, "{}", 95)
	d := Evaluate(st, memory.SemanticKey("golang 教程 x", nil), "golang 教程", 80, 70)
	if !d.UseCache {
		t.Error("candidate above threshold should be used")
	}
	if d.Outcome == nil {
		t.Error("outcome should be resolved")
	}
}

func TestEvaluateNilStore(t *testing.T) {
	d := Evaluate(nil, "k", "q", 80, 60)
	if d.UseCache {
		t.Error("nil store must not use cache")
	}
}
