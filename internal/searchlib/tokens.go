package searchlib

import (
	"database/sql"
	"encoding/json"
	"os"
	"regexp"
	"sort"
	"strings"
)

// 本文件只提供"能力"：把文本切成可比对的词、统计词在全库出现多少条。
// 判断一条结果相不相关的"规则"不在这里，在排序插件（Lua）里——
// 改阈值/加规则改脚本即可，不用重新编译。

var (
	// relLatinRe 拉丁词：字母/数字开头，中间允许 . + -（保住 gfx803、fine-tuning、v1m.ir）。
	relLatinRe = regexp.MustCompile(`[a-z0-9][a-z0-9.+-]*`)
	// relHanRe 连续汉字串，切成二元（bigram），避免整串中文当一个词。
	relHanRe = regexp.MustCompile(`[\p{Han}]+`)
	// relPartRe 字母段或数字段：用于拆开字母数字连写（RX590 → rx, 590）。
	relPartRe = regexp.MustCompile(`[a-z]+|\d+`)
)

// relStopwords 停用词：几乎每篇内容都有，计入覆盖率会让"常见词凑数"通过。
var relStopwords = map[string]struct{}{
	"a": {}, "an": {}, "the": {}, "of": {}, "for": {}, "to": {}, "and": {}, "or": {},
	"in": {}, "on": {}, "at": {}, "by": {}, "is": {}, "are": {}, "as": {}, "that": {},
	"this": {}, "it": {}, "its": {}, "how": {}, "what": {}, "why": {}, "when": {},
	"where": {}, "which": {}, "who": {}, "be": {}, "been": {}, "with": {}, "from": {},
	"does": {}, "do": {}, "difference": {}, "between": {},
}

// relSuffixes 词干后缀（长后缀在前，避免 s 先吃掉 ions/ion）。
var relSuffixes = []string{"ing", "ions", "ion", "ed", "es", "s"}

// relStem 极简词干归一：injecting/injection 归到 inject，让同一词的变形能对上。
// 只在长度足够时截，避免把 go/es 这类短词截没。
func relStem(t string) string {
	for _, suf := range relSuffixes {
		if len(t) > len(suf)+3 && strings.HasSuffix(t, suf) {
			return t[:len(t)-len(suf)]
		}
	}
	return t
}

// relTokens 把文本切成用于比对的最小词集合（去停用词、词干归一、中文二元）。
func relTokens(s string) map[string]struct{} {
	s = strings.ToLower(s)
	out := make(map[string]struct{}, 24)
	for _, m := range relLatinRe.FindAllString(s, -1) {
		m = strings.Trim(m, ".")
		if len(m) <= 1 { // 单字符拉丁词无区分度
			continue
		}
		if _, ok := relStopwords[m]; ok {
			continue
		}
		// 字母数字连写（RX590、gfx803、bbr2）按段拆开再归一：
		// 查询写 RX590、正文写 "RX 590" 时必须能对上，否则整词不匹配会假性判无关。
		// 拆出至少一个有效段就用拆分段，否则（如纯数字）保留原词。
		if parts := relPartRe.FindAllString(m, -1); len(parts) > 0 {
			kept := false
			for _, p := range parts {
				if len(p) <= 1 {
					continue
				}
				if _, ok := relStopwords[p]; ok {
					continue
				}
				out[relStem(p)] = struct{}{}
				kept = true
			}
			if kept {
				continue
			}
		}
		out[relStem(m)] = struct{}{}
	}
	for _, run := range relHanRe.FindAllString(s, -1) {
		r := []rune(run)
		if len(r) == 1 {
			out[string(r)] = struct{}{}
			continue
		}
		for i := 0; i+1 < len(r); i++ {
			out[string(r[i:i+2])] = struct{}{}
		}
	}
	return out
}

// Tokens 文本分词（供排序插件调用）：返回去重且排序后的词列表。
// 排序保证同输入同输出，脚本里算覆盖率时结果稳定可复现。
func (s *Store) Tokens(text string) []string {
	set := relTokens(text)
	out := make([]string, 0, len(set))
	for t := range set {
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}

// DF 返回某词的文档频率（在多少条内容里出现过）。词频表不可用时返回 0。
func (s *Store) DF(word string) int {
	df := s.dfSnapshot()
	if df == nil {
		return 0
	}
	return df[relStem(strings.ToLower(word))]
}

// dfCacheVersion 词频缓存格式版本：分词规则或结构变化时递增，旧缓存自动作废。
const dfCacheVersion = 1

// dfCache 落盘的词频表。
// MaxID/Count 记录建表时库的状态：加载时只需对 id > MaxID 的新行补分词就能追上，
// 不必每次重启都重新分词全库（8k 行约 2.7s，arm64 手机约 17s）。
type dfCache struct {
	Version int            `json:"version"`
	MaxID   int64          `json:"max_id"`
	Count   int64          `json:"count"`
	DF      map[string]int `json:"df"`
}

// dfCounts 返回库当前的行数与最大 id。
func (s *Store) dfCounts() (n, maxID int64, err error) {
	err = s.db.QueryRow(`SELECT COUNT(*), COALESCE(MAX(id),0) FROM search_lib`).Scan(&n, &maxID)
	return n, maxID, err
}

// tokenizeRows 把 title+snippet 分词后累加进 df。where 为空表示全库。
func (s *Store) tokenizeRows(where string, args []any, df map[string]int) error {
	q := `SELECT COALESCE(title,''), COALESCE(snippet,'') FROM search_lib`
	var rows *sql.Rows
	var err error
	if where == "" {
		rows, err = s.db.Query(q)
	} else {
		rows, err = s.db.Query(q+" WHERE "+where, args...)
	}
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var title, snippet string
		if err := rows.Scan(&title, &snippet); err != nil {
			continue
		}
		for t := range relTokens(title + " " + snippet) {
			df[t]++
		}
	}
	return rows.Err()
}

// loadDFCache 加载落盘词频表，并只对缓存之后新增的行补分词。
// 返回 false 表示缓存不可用（无缓存/版本不符/期间有删除），调用方需全量重建。
func (s *Store) loadDFCache() bool {
	if s.dfCachePath == "" {
		return false
	}
	b, err := os.ReadFile(s.dfCachePath)
	if err != nil {
		return false
	}
	var c dfCache
	if err := json.Unmarshal(b, &c); err != nil {
		return false
	}
	if c.Version != dfCacheVersion || c.DF == nil {
		return false
	}
	n, maxID, err := s.dfCounts()
	if err != nil || maxID < c.MaxID {
		return false
	}
	// 新行数必须正好等于行数增量，缓存才是"只增未删"的。
	// 对不上说明缓存之后有删除（或换过库），增量补不回来 → 交给全量重建。
	var fresh int64
	if maxID > c.MaxID {
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM search_lib WHERE id > ?`, c.MaxID).Scan(&fresh); err != nil {
			return false
		}
	}
	if n != c.Count+fresh {
		return false
	}
	df := c.DF
	if fresh > 0 {
		// 只统计 (c.MaxID, maxID] 这一段：上界必须显式给，
		// 否则这期间再写进来的行会被计入 df、但缓存声称的 MaxID 还没覆盖它，
		// 下次加载就会把它重复统计一次。
		if err := s.tokenizeRows("id > ? AND id <= ?", []any{c.MaxID, maxID}, df); err != nil {
			return false
		}
	}
	s.dfMu.Lock()
	s.df = df
	s.dfDirty = false
	s.dfMu.Unlock()
	// 落盘前复核行数/id 没再变：变了就说明统计区间和实际库对不齐，宁可不写，
	// 下次加载会走全量重建（慢一次，但不会算错）。
	if fresh > 0 {
		if n2, maxID2, err := s.dfCounts(); err == nil && n2 == n && maxID2 == maxID {
			s.saveDFCache(df, maxID, n) // 把缓存推进到最新，下次补得更少
		}
	}
	return true
}

// saveDFCache 把词频表落盘（先写临时文件再 rename，避免写一半崩溃留下坏缓存）。
func (s *Store) saveDFCache(df map[string]int, maxID, count int64) {
	if s.dfCachePath == "" {
		return
	}
	b, err := json.Marshal(dfCache{Version: dfCacheVersion, MaxID: maxID, Count: count, DF: df})
	if err != nil {
		return
	}
	tmp := s.dfCachePath + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return
	}
	_ = os.Rename(tmp, s.dfCachePath)
}

// buildDFLocked 全量重算文档频率（df = 该词出现在多少条内容里）。调用方须持有 dfMu。
// 建完顺手落盘：下次重启直接加载，省掉全库分词。
func (s *Store) buildDFLocked() error {
	n0, maxID0, err0 := s.dfCounts()
	df := make(map[string]int, 1<<14)
	if err := s.tokenizeRows("", nil, df); err != nil {
		return err
	}
	s.df = df
	s.dfDirty = false
	s.dfFailed = false
	// 扫描期间若库有增删，行数/id 对不上：本次表仍可用于当前进程，
	// 但不写缓存——写下去会被下次重启误认成有效。
	if err0 == nil {
		if n1, maxID1, err := s.dfCounts(); err == nil && n1 == n0 && maxID1 == maxID0 {
			s.saveDFCache(df, maxID1, n1)
		}
	}
	return nil
}

// addDF 导入一条后增量更新文档频率（避免每次导入都全库重算）。
func (s *Store) addDF(title, snippet string) {
	s.dfMu.Lock()
	defer s.dfMu.Unlock()
	if s.df == nil { // 还没建过词频表：标记待建，首次查询时重建
		s.dfDirty = true
		return
	}
	for t := range relTokens(title + " " + snippet) {
		s.df[t]++
	}
}

// markDFDirty 标记词频表失效，下次查询时全量重算。
// 只在无法增量维护时用（如扣减统计本身失败）。常规删除走 applyDFDelta，
// 删几行不该让整张表重算——全量重算在 arm64 手机上要十几秒。
func (s *Store) markDFDirty() {
	s.dfMu.Lock()
	s.dfDirty = true
	s.dfMu.Unlock()
}

// tokenDelta 统计一段行被删除后词频表应扣减多少（token → 条数）。
// 必须在删行**之前**调用：行删掉就统计不到了。
func (s *Store) tokenDelta(where string, args ...any) (map[string]int, error) {
	rows, err := s.db.Query(`SELECT COALESCE(title,''), COALESCE(snippet,'') FROM search_lib WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	delta := make(map[string]int)
	for rows.Next() {
		var title, snippet string
		if err := rows.Scan(&title, &snippet); err != nil {
			continue
		}
		for t := range relTokens(title + " " + snippet) {
			delta[t]++
		}
	}
	return delta, rows.Err()
}

// applyDFDelta 把删除量从词频表里扣掉，并落盘，让重启也不必全量重算。
// 表还没建/已失效时不扣：下次查询会按库当前内容重建，结果一样。
func (s *Store) applyDFDelta(delta map[string]int) {
	if len(delta) == 0 {
		return
	}
	s.dfMu.Lock()
	if s.df == nil || s.dfDirty {
		s.dfMu.Unlock()
		return
	}
	for t, n := range delta {
		if cur := s.df[t]; cur <= n {
			delete(s.df, t)
		} else {
			s.df[t] = cur - n
		}
	}
	// 拷一份再解锁：落盘要序列化，不能边序列化边被别人改
	cp := make(map[string]int, len(s.df))
	for k, v := range s.df {
		cp[k] = v
	}
	s.dfMu.Unlock()
	// 缓存里的 Count 要跟着降，否则重启时行数对不上会被判成"有删除"而全量重建
	if n, maxID, err := s.dfCounts(); err == nil {
		s.saveDFCache(cp, maxID, n)
	}
}

// dfSnapshot 取文档频率快照；未就绪时重建。重建失败返回 nil（插件会拿不到稀有词信息）。
func (s *Store) dfSnapshot() map[string]int {
	s.dfMu.Lock()
	defer s.dfMu.Unlock()
	if s.dfDirty || s.df == nil {
		if s.dfFailed {
			return nil
		}
		if err := s.buildDFLocked(); err != nil {
			s.dfFailed = true
			return nil
		}
	}
	return s.df
}
