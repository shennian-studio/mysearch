// Package search 定义跨引擎统一的搜索结果结构与基础工具。
package search

import (
	"net/url"
	"strings"
)

// IsBlockedDomain 判断 rawURL 是否命中块名单：host 精确等于 b 或以其 ".b" 结尾（子域也拦）。
// 块名单为空时不做过滤（不过滤不是 bug，是显式关闭）。
func IsBlockedDomain(rawURL string, blocked []string) bool {
	if rawURL == "" || len(blocked) == 0 {
		return false
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	for _, b := range blocked {
		b = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(b, ".")))
		if b == "" {
			continue
		}
		if host == b || strings.HasSuffix(host, "."+b) {
			return true
		}
	}
	return false
}

// FilterBlocked 从结果集中原地剔除命中块名单的条目（返回复用底层切片）。
// 用于入库前与返回前：垃圾不进搜索结果，也不进搜索库。
func FilterBlocked(results []Result, blocked []string) []Result {
	if len(blocked) == 0 {
		return results
	}
	out := results[:0]
	for _, r := range results {
		if !IsBlockedDomain(r.URL, blocked) {
			out = append(out, r)
		}
	}
	return out
}
