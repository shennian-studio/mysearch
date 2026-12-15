package searchlib

import (
	"os"
	"path/filepath"
	"testing"
)

func writeTempLua(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "rank.lua")
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLuaRankerReordersByCreatedAt(t *testing.T) {
	p := writeTempLua(t, `
function rank(items, now_ms)
  for _, it in ipairs(items) do
    it.score = it.score + (it.createdAt - now_ms)
  end
  table.sort(items, function(a, b) return a.score > b.score end)
  return items
end
`)
	r := NewLuaRanker(p, LookupRanker("", DefaultRankParams()))
	if !r.valid {
		t.Fatal("lua ranker should be valid")
	}
	// createdAt 更大（更新）应排前：high 的 createdAt 更新，基准分相同
	now := NowMilli()
	items := []Item{
		{Title: "low", Score: 0.5, CreatedAt: now - 3600*1000},
		{Title: "high", Score: 0.5, CreatedAt: now},
	}
	out := r.Rank(items, now)
	if out[0].Title != "high" {
		t.Fatalf("expected newer createdAt first, got %q", out[0].Title)
	}
	if out[0].Score < out[1].Score {
		t.Fatalf("expected normalized score descending: %v %v", out[0].Score, out[1].Score)
	}
}

func TestLuaRankerFallbackOnMissing(t *testing.T) {
	r := NewLuaRanker("/nonexistent/rank.lua", LookupRanker("", DefaultRankParams()))
	if r.valid {
		t.Fatal("missing script should be invalid")
	}
	items := []Item{{Title: "a", Score: 1.0}, {Title: "b", Score: 0.5}}
	out := r.Rank(items, NowMilli())
	if len(out) != 2 {
		t.Fatalf("fallback should return all items, got %d", len(out))
	}
}

func TestLuaRankerFallbackOnRuntimeError(t *testing.T) {
	p := writeTempLua(t, `
function rank(items, now_ms)
  error("boom")
end
`)
	r := NewLuaRanker(p, LookupRanker("", DefaultRankParams()))
	items := []Item{{Title: "a", Score: 1.0}}
	out := r.Rank(items, NowMilli())
	if len(out) != 1 {
		t.Fatalf("runtime error should fall back, got %d", len(out))
	}
}
