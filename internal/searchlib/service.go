// Package searchlib 提供自建搜索库的持久化与检索。
package searchlib

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"

	"mysearch/internal/search"
)

// ContentHash 把标题+URL+摘要做内容指纹，用于去重。
func ContentHash(title, url, snippet string) string {
	parts := []string{
		strings.TrimSpace(title),
		strings.TrimSpace(url),
		strings.TrimSpace(snippet),
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "|")))
	return hex.EncodeToString(sum[:])
}

// ImportFromSearchOutcome 把 search.Outcome 转成 Item 并准备导入。
// provider 为该条目的导入来源标记（如 "searxng-moli"、"baidu-moli" 等）。
func ImportFromSearchOutcome(outcome search.Outcome, provider string) []Item {
	items := make([]Item, 0, len(outcome.Results))
	now := NowMilli()
	// 批内去重：仅合并"完全一致"（同一 content_hash = 标题+URL+摘要全同）的条目。
	// 同一 URL 但不同摘要/不同来源/不同语言是不同的快照，各有信息，绝不合并。
	seen := map[string]struct{}{}

	for i, r := range outcome.Results {
		if r.Title == "" {
			continue
		}
		hash := ContentHash(r.Title, r.URL, r.Snippet)
		if _, dup := seen[hash]; dup {
			continue
		}
		seen[hash] = struct{}{}
		item := Item{
			ContentHash:     hash,
			Title:           r.Title,
			URL:             r.URL,
			Snippet:         r.Snippet,
			Position:        r.Position,
			MetaSourceType:  r.SourceType,
			CiteProvider:    provider,
			CiteRetrievedAt: now,
			CiteRank:        i + 1,
			CreatedAt:       now,
			UpdatedAt:       now,
		}
		if r.PublishedAt != nil {
			item.PublishedAt = strToMilli(*r.PublishedAt)
		}
		items = append(items, item)
	}
	return items
}

// LibService 搜索库服务层。
type LibService struct {
	store *Store
}

// NewService 创建服务层。
func NewService(store *Store) *LibService {
	return &LibService{store: store}
}

// Import 导入一批 Item，返回成功条数。
func (s *LibService) Import(items []Item) (int, error) {
	return s.store.BatchImport(items)
}

// ImportOutcome 把一个 search.Outcome 导入搜索库，返回成功条数。
func (s *LibService) ImportOutcome(outcome search.Outcome, provider string) (int, error) {
	items := ImportFromSearchOutcome(outcome, provider)
	return s.store.BatchImport(items)
}

// Search 检索搜索库。
func (s *LibService) Search(query string, limit int) ([]Item, error) {
	return s.store.Search(query, limit)
}

// GetByHash 按 content_hash 查找。
func (s *LibService) GetByHash(hash string) (*Item, error) {
	return s.store.GetByHash(hash)
}

// Store 底层存储，供上层（如 gateway）直接执行删除等操作。
func (s *LibService) Store() *Store {
	return s.store
}

// RecordHit 记录命中。
func (s *LibService) RecordHit(id int64) error {
	return s.store.RecordHit(id)
}

// RecordHits 批量记录命中。
func (s *LibService) RecordHits(ids []int64) error {
	return s.store.RecordHits(ids)
}

// Stats 返回总条数。
func (s *LibService) Stats() (int64, error) {
	return s.store.Stats()
}

// strToMilli 把时间字符串（RFC3339 或常见格式）尽量转成 UnixMilli，失败返回 0。
func strToMilli(s string) int64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05",
		"2006-01-02",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UnixMilli()
		}
	}
	return 0
}

// ToResult 把 Item 转成 search.Result，供 gateway 构造返回。
func (it *Item) ToResult(rank int) search.Result {
	return search.Result{
		Title:       it.Title,
		URL:         it.URL,
		DisplayURL:  search.DisplayURL(it.URL),
		Snippet:     it.Snippet,
		Position:    it.Position,
		PublishedAt: it.PublishedAtString(),
		Score:       it.Score,
		SourceType:  it.MetaSourceType,
		Engine:      it.CiteProvider,
		ContentHash: it.ContentHash,
	}
}
