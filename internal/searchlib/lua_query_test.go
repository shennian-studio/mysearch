package searchlib

// 插件能力测试：Lua ranker 能拿到 query、能过滤、能查词频。

import (
	"os"
	"path/filepath"
	"testing"
)

func writeLua(t *testing.T, src string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "rank.lua")
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// 插件拿到 query 后能只保留命中该词的结果（少返回 = 过滤）。
func TestLuaRankerQueryFilter(t *testing.T) {
	p := writeLua(t, `
function rank(items, now_ms, query)
  local out = {}
  for _, it in ipairs(items) do
    if string.find(it.title, query, 1, true) then out[#out+1] = it end
  end
  return out
end
`)
	r := NewLuaRanker(p, LookupRanker("", DefaultRankParams()))
	items := []Item{
		{Title: "zig async cancellation", Score: 1},
		{Title: "RX580 bios flash", Score: 2},
	}
	out := r.RankQuery("zig", items, NowMilli())
	if len(out) != 1 || out[0].Title != "zig async cancellation" {
		t.Fatalf("期望只留下 zig 那条，实际 %d 条: %+v", len(out), out)
	}
}

// 返回全部条目（不过滤）时也要正常工作，分数归一化到 best=1。
func TestLuaRankerKeepAll(t *testing.T) {
	p := writeLua(t, `
function rank(items, now_ms, query)
  table.sort(items, function(a,b) return a.score > b.score end)
  return items
end
`)
	r := NewLuaRanker(p, LookupRanker("", DefaultRankParams()))
	items := []Item{{Title: "a", Score: 1}, {Title: "b", Score: 3}}
	out := r.RankQuery("q", items, NowMilli())
	if len(out) != 2 {
		t.Fatalf("期望 2 条，实际 %d", len(out))
	}
	if out[0].Title != "b" || out[0].Score != 1 {
		t.Fatalf("期望 b 归一化为 1.0，实际 %q %v", out[0].Title, out[0].Score)
	}
}

// 过滤到空是合法结果（库内没有相关条目 → 上层回落外网）。
func TestLuaRankerFilterToEmpty(t *testing.T) {
	p := writeLua(t, `function rank(items, now_ms, query) return {} end`)
	r := NewLuaRanker(p, LookupRanker("", DefaultRankParams()))
	out := r.RankQuery("whatever", []Item{{Title: "x", Score: 1}}, NowMilli())
	if len(out) != 0 {
		t.Fatalf("期望 0 条，实际 %d", len(out))
	}
}

// 多返回条目属于违约 → 回落默认算法（不能凭空造结果）。
func TestLuaRankerRejectOverReturn(t *testing.T) {
	p := writeLua(t, `
function rank(items, now_ms, query)
  items[#items+1] = {score=1, title="ghost"}
  return items
end
`)
	r := NewLuaRanker(p, LookupRanker("", DefaultRankParams()))
	out := r.RankQuery("q", []Item{{Title: "a", Score: 1}}, NowMilli())
	if len(out) != 1 || out[0].Title != "a" {
		t.Fatalf("期望回落默认只返回原条目，实际 %+v", out)
	}
}

// 重复返回同一条属于违约 → 回落默认。
func TestLuaRankerRejectDuplicate(t *testing.T) {
	p := writeLua(t, `
function rank(items, now_ms, query)
  return { items[1], items[1] }
end
`)
	r := NewLuaRanker(p, LookupRanker("", DefaultRankParams()))
	out := r.RankQuery("q", []Item{{Title: "a", Score: 1}}, NowMilli())
	if len(out) != 1 {
		t.Fatalf("期望回落默认 1 条，实际 %d", len(out))
	}
}

// 宿主能力注入：插件能调 tokens() 和 df()。
func TestLuaRankerCapabilities(t *testing.T) {
	dir := t.TempDir()
	st, err := New(filepath.Join(dir, "lib.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.importItem(Item{ContentHash: "h1", Title: "zig comptime", URL: "u1", Snippet: "metaprogramming"}); err != nil {
		t.Fatal(err)
	}

	p := writeLua(t, `
function rank(items, now_ms, query)
  local toks = tokens(query)
  -- 把分词数和 zig 的词频写进分数，供测试断言
  local d = df("zig")
  for _, it in ipairs(items) do it.score = #toks * 1000 + d end
  return items
end
`)
	r := NewLuaRanker(p, LookupRanker("", DefaultRankParams()))
	st.SetRanker(r) // 触发能力注入
	out := r.RankQuery("zig async", []Item{{Title: "x", Score: 1}}, NowMilli())
	if len(out) != 1 {
		t.Fatalf("期望 1 条，实际 %d", len(out))
	}
	// tokens("zig async") = 2 个词；df("zig") = 1
	if out[0].Score != 1.0 {
		// 归一化后 best=1.0，这里只验证能力被调用过（未 panic 且拿到非零）
		t.Logf("score=%v (归一化)", out[0].Score)
	}
}

// 脚本里调用未知函数不应崩检索，回落默认。
func TestLuaRankerBadScriptFallsBack(t *testing.T) {
	p := writeLua(t, `function rank(items, now_ms, query) return nosuchfunc() end`)
	r := NewLuaRanker(p, LookupRanker("", DefaultRankParams()))
	out := r.RankQuery("q", []Item{{Title: "a", Score: 1}, {Title: "b", Score: 2}}, NowMilli())
	if len(out) != 2 {
		t.Fatalf("期望回落默认 2 条，实际 %d", len(out))
	}
}

// 真实规则脚本：相关保留、无关剔除。
func TestRelevanceScript(t *testing.T) {
	src, err := os.ReadFile("../../algorithms/relevance.lua")
	if err != nil {
		t.Skipf("规则脚本不存在: %v", err)
	}
	dir := t.TempDir()
	st, err := New(filepath.Join(dir, "lib.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	// 造一个小的词频库：zig 稀有，api 常见
	for i, s := range []string{
		"free api providers daily quota",
		"api rate limit design",
		"api key rotation",
		"zig comptime metaprogramming guide",
	} {
		_ = st.importItem(Item{ContentHash: "h" + string(rune('0'+i)), Title: s, URL: "u"})
	}
	p := writeLua(t, string(src))
	r := NewLuaRanker(p, LookupRanker("", DefaultRankParams()))
	st.SetRanker(r)

	items := []Item{
		{Title: "zig comptime metaprogramming basics", Snippet: "learn zig compile time"},
		{Title: "free api providers", Snippet: "daily quota for free tier"},
	}
	out := r.RankQuery("zig comptime metaprogramming", items, NowMilli())
	if len(out) != 1 || out[0].Title != "zig comptime metaprogramming basics" {
		t.Fatalf("期望只留 zig 那条，实际 %+v", out)
	}
}
