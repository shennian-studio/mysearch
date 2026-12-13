// Package searchlib 实现"自建搜索库"：各来源（搜索沉淀、手动导入）各自
// 归一化到统一字段，找最大公约数，轻量摘要不存全文。
//
// 字段风格参考 9router open-sse/handlers/search/normalizers.js 的 makeResult：
//   title / url / display_url / snippet / position / score(0-1) / published_at /
//   favicon_url + metadata.* + citation.* + provider_raw
//
// 搜索库核心区别于普通搜索缓存：
//   - 内容由用户/搜索沉淀主动积累，不依赖外部 API 实时调用
//   - 不存全文，只存轻量 snippet，全文由专门 fetch 流程另行处理
//   - 靠 content_hash 去重，防止重复导入同一条
package searchlib

import "time"

// PublishedAtString 把 PublishedAt 转成 RFC3339 字符串指针，供 gateway 构造 search.Result。
func (it *Item) PublishedAtString() *string {
	if it.PublishedAt == 0 {
		return nil
	}
	s := time.UnixMilli(it.PublishedAt).UTC().Format(time.RFC3339)
	return &s
}

// Item 搜索库单条条目，9router makeResult 风格。
type Item struct {
	ID             int64
	ContentHash    string   // 内容指纹，去重用，必填
	Title          string   // 标题，必填
	URL            string   // 原始链接，可空（本地笔记可能无 URL）
	DisplayURL     string   // 去协议/www/查询串
	Snippet        string   // 轻量摘要，检索展示用，必填
	Position       int      // 排名位置，默认 0
	Score          float64  // 0-1 归一化相关性分
	PublishedAt    int64    // 内容时间（UnixMilli）
	FaviconURL     string   // 图标，可空
	MetaAuthor     string   // metadata.author
	MetaLanguage   string   // metadata.language
	MetaSourceType string   // metadata.source_type（web/document/note...）
	MetaImageURL   string   // metadata.image_url
	CiteProvider   string   // citation.provider，导入来源，必填
	CiteRetrievedAt int64   // citation.retrieved_at，导入时间（UnixMilli）
	CiteRank       int      // citation.rank，原始排名
	ProviderRaw    string   // provider_raw，原始 JSON 快照
	HitCount       int      // 被检索命中次数
	LastHitAt      int64    // 最后命中时间
	CreatedAt      int64    // 创建时间
	UpdatedAt      int64    // 最后修改时间
}

// SearchResult 检索返回的单条结果。
type SearchResult struct {
	Item   Item
	Rank   int // 本次检索中的排名
	Score  float64
}

// SearchPage 检索分页结果。
type SearchPage struct {
	Items  []SearchResult
	Total  int
	Query  string
}

// NormalizeScore 把任意分值归一化到 0-1。
func NormalizeScore(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// NowMilli 当前 Unix 毫秒。
func NowMilli() int64 {
	return time.Now().UnixMilli()
}
