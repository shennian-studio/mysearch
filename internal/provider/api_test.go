package provider

import (
	"testing"

	"mysearch/internal/search"
)

// makeOut：过滤空 URL/标题、max 限制、非 map 跳过、Engine 标记。
func TestMakeOut(t *testing.T) {
	items := []any{
		map[string]any{"t": "结果A", "u": "https://a.com"},
		map[string]any{"t": "结果B", "u": "https://b.com"},
		map[string]any{"t": "无URL", "u": ""},          // 空 URL 滤
		map[string]any{"t": "", "u": "https://c.com"}, // 空标题滤
		"不是map", // 非 map 跳过
	}
	mapper := func(m map[string]any, i int) search.Result {
		return search.Result{Title: str(m["t"]), URL: str(m["u"]), Position: i + 1}
	}
	out := makeOut(items, 10, "brave", mapper)
	if len(out.Results) != 2 {
		t.Fatalf("期望 2 条，得 %d: %+v", len(out.Results), out.Results)
	}
	if out.Results[0].Title != "结果A" || out.Results[0].Engine != "brave" {
		t.Errorf("结果A错: %+v", out.Results[0])
	}
	if out.Results[1].Title != "结果B" {
		t.Errorf("结果B错: %+v", out.Results[1])
	}
	if out.Provider != "brave" {
		t.Errorf("provider 错: %q", out.Provider)
	}
}

func TestMakeOutMax(t *testing.T) {
	items := make([]any, 10)
	for i := range items {
		items[i] = map[string]any{"t": "t", "u": "https://x.com"}
	}
	mapper := func(m map[string]any, i int) search.Result {
		return search.Result{Title: "t", URL: "https://x.com"}
	}
	if got := makeOut(items, 3, "serper", mapper); len(got.Results) != 3 {
		t.Errorf("max=3 期望 3 条，得 %d", len(got.Results))
	}
}

func TestNumStrArrTypeAssert(t *testing.T) {
	if num(float64(42)) != 42 {
		t.Errorf("num(float64) 应 42")
	}
	if num("x") != 0 {
		t.Errorf("num(string) 应 0")
	}
	if str("hello") != "hello" {
		t.Errorf("str 错")
	}
	if str(5) != "" {
		t.Errorf("str(int) 应空")
	}
	if a := arr([]any{1, 2}); len(a) != 2 {
		t.Errorf("arr 错")
	}
	if arr("x") != nil {
		t.Errorf("arr(non-slice) 应 nil")
	}
}
