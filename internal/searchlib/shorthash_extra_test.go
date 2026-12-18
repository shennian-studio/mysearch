package searchlib

// shortHash / LuaRanker.invalidate 补测。

import (
	"os"
	"path/filepath"
	"testing"
)

func TestShortHash(t *testing.T) {
	if got := shortHash("abcdefghij"); got != "abcdefgh" {
		t.Errorf("长 hash 应截 8, got %q", got)
	}
	if got := shortHash("abc"); got != "abc" {
		t.Errorf("短 hash 应原样, got %q", got)
	}
	if got := shortHash(""); got != "" {
		t.Errorf("空应空, got %q", got)
	}
}

func TestLuaRankerInvalidate(t *testing.T) {
	p := filepath.Join(t.TempDir(), "rank.lua")
	_ = os.WriteFile(p, []byte("function rank(items, now_ms) return items end"), 0o644)
	r := NewLuaRanker(p, LookupRanker("", DefaultRankParams()))
	if !r.valid {
		t.Fatal("应 valid")
	}
	r.invalidate()
	if r.valid {
		t.Error("invalidate 后应 invalid")
	}
}
