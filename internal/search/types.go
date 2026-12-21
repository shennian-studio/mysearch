// Package search 定义统一搜索数据模型与 provider 契约（照搬 myrelay 的 SearchResult）。
package search

import (
	"context"
	"strings"
)

// Result 归一化后的单条搜索结果（对齐 myrelay SearchResult）
type Result struct {
	Title       string  `json:"title"`
	URL         string  `json:"url"`
	DisplayURL  string  `json:"display_url"`
	Snippet     string  `json:"snippet"`
	Position    int     `json:"position"`
	PublishedAt *string `json:"published_at"`
	FaviconURL  *string `json:"favicon_url,omitempty"`
	Score       float64 `json:"score,omitempty"`
	SourceType  string  `json:"source_type,omitempty"`
	ImageURL    *string `json:"image_url,omitempty"`
	// ContentHash 搜索库内容指纹，用于去重与删除；外网源命中时为空
	ContentHash string `json:"content_hash,omitempty"`
	// Engine 标记来自哪个上游引擎（bing/ddg/searxng...），记忆层特化存储用
	Engine string `json:"engine,omitempty"`
	// Query 来源查询（provenance）：这条结果由哪个搜索带入库
	Query string `json:"query,omitempty"`
}

// Outcome 一次搜索的完整结果
type Outcome struct {
	Results      []Result       `json:"results"`
	TotalResults *int           `json:"total_results,omitempty"`
	Answer       string         `json:"answer,omitempty"`
	Raw          map[string]any `json:"raw,omitempty"`
	// Provider 实际命中的供应商/引擎，用于可信度评分
	Provider string `json:"provider,omitempty"`
	// Query 本次搜索的原始问题（provenance，入库时记录来源查询）
	Query string `json:"query,omitempty"`
	// FromCache 是否来自本地记忆层
	FromCache bool `json:"from_cache,omitempty"`
	// FromLib 是否来自自建搜索库
	FromLib bool `json:"from_lib,omitempty"`
	// Confidence 记忆层给出的可信度（0-100）
	Confidence int `json:"confidence,omitempty"`
}

// Egress 出口参数（与实例 egress 一致；proxy 为空 = 直连）
type Egress struct {
	Proxy    string
	IPFamily string
	NoProxy  string
	// SourceIP 绑定本机源地址（可选）。本机有多个 IPv6 时用它给不同实例
	// 分配不同源 IP，使每个实例的匿名额度互相独立。
	SourceIP string
}

// Ctx 一次搜索的上下文：出口 + 凭证 + 超时
type Ctx struct {
	Ctx       context.Context
	Egress    Egress
	APIKey    string
	Extra     map[string]string
	TimeoutMs int
}

// SearchBase 返回搜索源的基础 URL。
// 默认用官方端点；ctx.Extra["search_base"] 可覆盖 —— 指向镜像站/自建代理/测试服务器。
// 例：{"search_base": "http://127.0.0.1:8080"} → 请求打到该地址。
func SearchBase(ctx Ctx, def string) string {
	if v := strings.TrimSpace(ctx.Extra["search_base"]); v != "" {
		return strings.TrimRight(v, "/")
	}
	return def
}

// Provider 搜索供应商契约
type Provider interface {
	ID() string
	Label() string
	NoAuth() bool
	Search(query string, maxResults int, ctx Ctx) (Outcome, error)
}
