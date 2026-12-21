package searchlib

import (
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

// buildDFLocked 全量重算文档频率（df = 该词出现在多少条内容里）。调用方须持有 dfMu。
func (s *Store) buildDFLocked() error {
	rows, err := s.db.Query(`SELECT COALESCE(title,''), COALESCE(snippet,'') FROM search_lib`)
	if err != nil {
		return err
	}
	defer rows.Close()
	df := make(map[string]int, 1<<14)
	for rows.Next() {
		var title, snippet string
		if err := rows.Scan(&title, &snippet); err != nil {
			continue
		}
		for t := range relTokens(title + " " + snippet) {
			df[t]++
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	s.df = df
	s.dfDirty = false
	s.dfFailed = false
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

// markDFDirty 内容被删除/批量去重后标记词频表失效，下次查询时重建。
func (s *Store) markDFDirty() {
	s.dfMu.Lock()
	s.dfDirty = true
	s.dfMu.Unlock()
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
