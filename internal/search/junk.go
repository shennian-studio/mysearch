// Package search 定义跨引擎统一的搜索结果结构与基础工具。
package search

import (
	"net/url"
	"regexp"
	"strings"
)

// adRe 通用广告块特征：class 含 ad / ec_ad / ad_wrapper / data-isad / 推广 / 广告 / sponsor 等。
// 各引擎 SERP 的推广/广告结果块通常带这些标记，可用于解析层过滤。
var adRe = regexp.MustCompile(`(?i)\bad\b|ec_ad|ad_wrapper|data-isad|data-ad|sponsor|推广|广告|赞助`)

// IsAdBlock 判断一个结果块 HTML 片段是否为推广/广告。
// 各供应商在 Parse 时按需调用，跳过命中的广告块。
func IsAdBlock(block string) bool {
	return adRe.MatchString(block)
}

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
