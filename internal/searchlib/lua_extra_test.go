package searchlib

// LuaRanker.reload 剩余分支补测。

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLuaRankerEmptyPath(t *testing.T) {
	r := NewLuaRanker("", LookupRanker("", DefaultRankParams()))
	if r.valid {
		t.Error("空 path 应 invalid")
	}
}

func TestLuaRankerReadFail(t *testing.T) {
	// 存在目录但不可读（用目录路径当文件）
	dir := t.TempDir()
	p := filepath.Join(dir, "sub")
	_ = os.MkdirAll(p, 0o755)
	r := NewLuaRanker(p, LookupRanker("", DefaultRankParams()))
	if r.valid {
		t.Error("读取失败应 invalid")
	}
}

func TestLuaRankerCompileFail(t *testing.T) {
	p := filepath.Join(t.TempDir(), "rank.lua")
	_ = os.WriteFile(p, []byte("this is not lua !!!"), 0o644)
	r := NewLuaRanker(p, LookupRanker("", DefaultRankParams()))
	if r.valid {
		t.Error("编译失败应 invalid")
	}
}

func TestLuaRankerMissingRankFn(t *testing.T) {
	p := filepath.Join(t.TempDir(), "rank.lua")
	_ = os.WriteFile(p, []byte("local x = 1\n"), 0o644)
	r := NewLuaRanker(p, LookupRanker("", DefaultRankParams()))
	if r.valid {
		t.Error("缺 rank 函数应 invalid")
	}
}
