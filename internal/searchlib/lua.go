package searchlib

import (
	"fmt"
	"os"
	"sync"

	lua "github.com/yuin/gopher-lua"
)

// LuaRanker 由 Lua 脚本驱动的自定义排序算法（运行时插拔，无需编译）。
//
// 面向可用性的契约：把脚本放到 algorithmScript 路径，实现一个 rank(items, now_ms) 函数：
//
//	-- items[i] = {score=, title=, url=, snippet=, hitCount=, lastHitAt=}
//	function rank(items, now_ms)
//	  for _, it in ipairs(items) do
//	    it.score = it.score + it.hitCount * 0.1
//	  end
//	  table.sort(items, function(a,b) return a.score > b.score end)
//	  return items
//	end
//
// 脚本就地给每项写 score 并按降序返回 items（返回输入表本身即可）。
// 安全/可用性：脚本缺失、编译失败、运行出错 → 回落 fallback（默认算法），绝不炸检索；
// 文件 mtime 变化自动热重载（编辑脚本即生效，无需重启）。
type LuaRanker struct {
	mu       sync.Mutex
	path     string
	fallback Ranker
	L        *lua.LState
	mtime    int64
	valid    bool
}

// NewLuaRanker 加载脚本构建 Lua 排序器；加载失败回落 fallback。
func NewLuaRanker(path string, fallback Ranker) *LuaRanker {
	r := &LuaRanker{path: path, fallback: fallback}
	r.reload()
	return r
}

// reload 重读脚本（调用方持锁）。失败置 invalid → Rank 回落 fallback。
func (r *LuaRanker) reload() {
	if r.path == "" {
		r.invalidate()
		return
	}
	st, err := os.Stat(r.path)
	if err != nil {
		fmt.Printf("searchlib: lua ranker 缺失 %s, 回落默认: %v\n", r.path, err)
		r.invalidate()
		return
	}
	src, err := os.ReadFile(r.path)
	if err != nil {
		fmt.Printf("searchlib: lua ranker 读取失败 %s, 回落默认: %v\n", r.path, err)
		r.invalidate()
		return
	}
	// 临时 VM 校验：能编译执行且 rank 是函数（DoString 会定义全局）
	L := lua.NewState()
	L.OpenLibs() // 基础库（base/table/string/math/debug 等）；不含 os/io/package 危险库
	if err := L.DoString(string(src)); err != nil {
		fmt.Printf("searchlib: lua ranker 编译失败 %s, 回落默认: %v\n", r.path, err)
		L.Close()
		r.invalidate()
		return
	}
	if _, ok := L.GetGlobal("rank").(*lua.LFunction); !ok {
		fmt.Printf("searchlib: lua ranker %s 缺 rank(items, now_ms) 函数, 回落默认\n", r.path)
		L.Close()
		r.invalidate()
		return
	}
	if r.L != nil {
		r.L.Close()
	}
	r.L = L // 持有校验通过的 VM（保持打开）
	r.mtime = st.ModTime().UnixMilli()
	r.valid = true
	fmt.Printf("searchlib: lua ranker 已加载 %s\n", r.path)
}

func (r *LuaRanker) invalidate() {
	if r.L != nil {
		r.L.Close()
		r.L = nil
	}
	r.valid = false
}

// Rank 调用 Lua rank；任何失败/panic 回落 fallback，绝不让坏脚本崩掉检索。
func (r *LuaRanker) Rank(items []Item, now int64) (out []Item) {
	if len(items) == 0 {
		return items
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	defer func() {
		if recover() != nil {
			// 脚本 VM 异常：失效并回落默认，保持服务可用
			fmt.Printf("searchlib: lua ranker panic, 回落默认 (path=%s)\n", r.path)
			if r.L != nil {
				r.L.Close()
				r.L = nil
			}
			r.valid = false
			out = r.fallback.Rank(items, now)
		}
	}()
	// mtime 变化 → 热重载
	if st, err := os.Stat(r.path); err == nil && r.valid && st.ModTime().UnixMilli() != r.mtime {
		r.reload()
	}
	if !r.valid || r.L == nil {
		return r.fallback.Rank(items, now)
	}
	fn, ok := r.L.GetGlobal("rank").(*lua.LFunction)
	if !ok {
		return r.fallback.Rank(items, now)
	}
	// 构造 items 表（保持与 Go 切片并行，靠指针恒等回读）
	tbl := r.L.NewTable()
	luaItems := make([]*lua.LTable, len(items))
	for i, it := range items {
		t := r.L.NewTable()
		t.RawSetString("score", lua.LNumber(it.Score))
		t.RawSetString("title", lua.LString(it.Title))
		t.RawSetString("url", lua.LString(it.URL))
		t.RawSetString("snippet", lua.LString(it.Snippet))
		t.RawSetString("hitCount", lua.LNumber(it.HitCount))
		t.RawSetString("lastHitAt", lua.LNumber(it.LastHitAt))
		luaItems[i] = t
		tbl.Append(t)
	}
	r.L.Push(fn)
	r.L.Push(tbl)
	r.L.Push(lua.LNumber(now))
	if err := r.L.PCall(2, 1, nil); err != nil {
		fmt.Printf("searchlib: lua ranker 运行失败, 回落默认: %v\n", err)
		if top := r.L.GetTop(); top > 0 {
			r.L.Pop(top)
		}
		return r.fallback.Rank(items, now)
	}
	ret := r.L.Get(-1)
	r.L.Pop(1)
	if ret.Type() != lua.LTTable {
		return r.fallback.Rank(items, now)
	}
	retTbl := ret.(*lua.LTable)
	// 读回：指针恒等映射到原索引，取每项 score
	idxOf := make(map[*lua.LTable]int, len(luaItems))
	for i, t := range luaItems {
		idxOf[t] = i
	}
	n := retTbl.Len()
	if n != len(items) {
		return r.fallback.Rank(items, now)
	}
	ordered := make([]Item, len(items))
	maxScore := 0.0
	for i := 1; i <= n; i++ {
		raw := retTbl.RawGetInt(i)
		t, ok := raw.(*lua.LTable)
		if !ok {
			return r.fallback.Rank(items, now)
		}
		orig, ok := idxOf[t]
		if !ok {
			return r.fallback.Rank(items, now) // 脚本新建了表而非就地改，契约不合
		}
		sc := 0.0
		if v, ok := t.RawGetString("score").(lua.LNumber); ok {
			sc = float64(v)
		}
		ordered[i-1] = items[orig]
		ordered[i-1].Score = sc
		if sc > maxScore {
			maxScore = sc
		}
	}
	// 归一化 best=1.0（与内置一致）
	if maxScore > 0 {
		for i := range ordered {
			if ordered[i].Score > 0 {
				ordered[i].Score = ordered[i].Score / maxScore
			}
		}
	}
	return ordered
}
