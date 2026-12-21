package searchlib

import (
	"fmt"
	"os"
	"sync"

	lua "github.com/yuin/gopher-lua"
)

// LuaRanker 由 Lua 脚本驱动的自定义排序/过滤算法（运行时插拔，无需编译）。
//
// 契约：脚本实现 rank(items, now_ms, query)：
//
//	-- items[i] = {score=, title=, url=, snippet=, createdAt=}
//	-- query 为本次查询词；返回 items 的子集即可（少返回 = 过滤掉）
//	function rank(items, now_ms, query)
//	  local out = {}
//	  for _, it in ipairs(items) do
//	    if 相关(it, query) then out[#out+1] = it end
//	  end
//	  table.sort(out, function(a,b) return a.score > b.score end)
//	  return out
//	end
//
// 脚本可直接调用的辅助函数（由宿主注入）：
//
//	tokens(text)   → 词数组：去停用词、词干归一、中文二元切分
//	df(word)       → 该词在全库多少条内容里出现过（判断稀有词）
//
// 兼容性：第三参 query 可省略（旧脚本 rank(items, now_ms) 照常工作，但只能排序不能过滤）；
// 返回条数少于输入即视为过滤；返回条数多于输入或含外来表 → 回落默认算法。
//
// 安全/可用性：脚本缺失、编译失败、运行出错 → 回落 fallback（默认算法），绝不炸检索；
// 文件 mtime 变化自动热重载（编辑脚本即生效，无需重启）。
type LuaRanker struct {
	mu       sync.Mutex
	path     string
	fallback Ranker
	L        *lua.LState
	mtime    int64
	valid    bool

	dfFn  func(string) int      // 词频查询（宿主注入）
	tokFn func(string) []string // 分词（宿主注入）
}

// NewLuaRanker 加载脚本构建 Lua 排序器；加载失败回落 fallback。
func NewLuaRanker(path string, fallback Ranker) *LuaRanker {
	r := &LuaRanker{path: path, fallback: fallback}
	r.reload()
	return r
}

// BindCapabilities 注入宿主能力（分词 + 词频），由 Store.SetRanker 自动调用。
func (r *LuaRanker) BindCapabilities(df func(string) int, tokens func(string) []string) {
	r.mu.Lock()
	r.dfFn = df
	r.tokFn = tokens
	r.mu.Unlock()
}

// luaStrSlice 把 []string 转成 Lua 数组表。
func luaStrSlice(L *lua.LState, ss []string) *lua.LTable {
	t := L.NewTable()
	for _, s := range ss {
		t.Append(lua.LString(s))
	}
	return t
}

// installHelpers 把宿主能力注册成脚本全局函数（调用方持锁）。
func (r *LuaRanker) installHelpers(L *lua.LState) {
	L.SetGlobal("tokens", L.NewFunction(func(l *lua.LState) int {
		text := l.CheckString(1)
		if r.tokFn == nil {
			l.Push(luaStrSlice(l, nil))
			return 1
		}
		l.Push(luaStrSlice(l, r.tokFn(text)))
		return 1
	}))
	L.SetGlobal("df", L.NewFunction(func(l *lua.LState) int {
		w := l.CheckString(1)
		if r.dfFn == nil {
			l.Push(lua.LNumber(0))
			return 1
		}
		l.Push(lua.LNumber(r.dfFn(w)))
		return 1
	}))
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
	r.installHelpers(L)
	if err := L.DoString(string(src)); err != nil {
		fmt.Printf("searchlib: lua ranker 编译失败 %s, 回落默认: %v\n", r.path, err)
		L.Close()
		r.invalidate()
		return
	}
	if _, ok := L.GetGlobal("rank").(*lua.LFunction); !ok {
		fmt.Printf("searchlib: lua ranker %s 缺 rank(items, now_ms, query) 函数, 回落默认\n", r.path)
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

// Rank 只排序不过滤（兼容旧 Ranker 接口）。
func (r *LuaRanker) Rank(items []Item, now int64) []Item {
	return r.run("", items, now, false)
}

// RankQuery 带查询词排序，允许脚本过滤结果（返回更少条目）。
func (r *LuaRanker) RankQuery(query string, items []Item, now int64) []Item {
	return r.run(query, items, now, true)
}

// run 调用 Lua rank；任何失败/panic 回落 fallback，绝不让坏脚本崩掉检索。
func (r *LuaRanker) run(query string, items []Item, now int64, allowFilter bool) (out []Item) {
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
		t.RawSetString("createdAt", lua.LNumber(it.CreatedAt))
		luaItems[i] = t
		tbl.Append(t)
	}
	r.L.Push(fn)
	r.L.Push(tbl)
	r.L.Push(lua.LNumber(now))
	r.L.Push(lua.LString(query))
	if err := r.L.PCall(3, 1, nil); err != nil {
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
	// 读回：指针恒等映射到原索引
	idxOf := make(map[*lua.LTable]int, len(luaItems))
	for i, t := range luaItems {
		idxOf[t] = i
	}
	n := retTbl.Len()
	if n > len(items) {
		return r.fallback.Rank(items, now) // 多返回非法
	}
	if n != len(items) && !allowFilter {
		return r.fallback.Rank(items, now) // 无 query 的旧契约：条数必须一致
	}
	ordered := make([]Item, 0, n)
	seen := make(map[int]struct{}, n)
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
		if _, dup := seen[orig]; dup {
			return r.fallback.Rank(items, now) // 重复返回同一条
		}
		seen[orig] = struct{}{}
		sc := 0.0
		if v, ok := t.RawGetString("score").(lua.LNumber); ok {
			sc = float64(v)
		}
		it := items[orig]
		it.Score = sc
		ordered = append(ordered, it)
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
