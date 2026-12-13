// Package searchlib 提供自建搜索库的持久化与检索。
package searchlib

import (
	"database/sql"
	"fmt"
	"os"
	"strings"
	"sync"

	_ "modernc.org/sqlite"
)

// Store 搜索库存储（单连接 + mutex 串行，与 memory.Store 模式一致）。
type Store struct {
	db      *sql.DB
	mu      sync.Mutex
	hasFTS5 bool
}

// New 打开/创建搜索库数据库。
func New(path string) (*Store, error) {
	if dir := pathDir(path); dir != "" {
		_ = os.MkdirAll(dir, 0o755)
	}
	db, err := sql.Open("sqlite", path+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: db}
	if err := s.init(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func pathDir(p string) string {
	i := strings.LastIndex(p, "/")
	if i < 0 {
		return ""
	}
	return p[:i+1]
}

func (s *Store) init() error {
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS search_lib (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		content_hash TEXT NOT NULL UNIQUE,
		title TEXT NOT NULL,
		url TEXT,
		display_url TEXT,
		snippet TEXT NOT NULL,
		position INTEGER DEFAULT 0,
		score REAL DEFAULT 0,
		published_at INTEGER,
		favicon_url TEXT,
		meta_author TEXT,
		meta_language TEXT,
		meta_source_type TEXT,
		meta_image_url TEXT,
		cite_provider TEXT NOT NULL,
		cite_retrieved_at INTEGER,
		cite_rank INTEGER,
		provider_raw TEXT,
		hit_count INTEGER DEFAULT 0,
		last_hit_at INTEGER,
		created_at INTEGER NOT NULL,
		updated_at INTEGER
	)`)
	if err != nil {
		return err
	}
	_, ferr := s.db.Exec(`CREATE VIRTUAL TABLE IF NOT EXISTS search_lib_fts
		USING fts5(title, snippet, content='search_lib', content_rowid='id')`)
	s.hasFTS5 = ferr == nil
	return nil
}

// Close 关闭数据库。
func (s *Store) Close() error { return s.db.Close() }

// importItem 内部导入：不加锁，由调用方负责锁。
func (s *Store) importItem(it Item) error {
	now := NowMilli()
	if it.CreatedAt == 0 {
		it.CreatedAt = now
	}
	it.UpdatedAt = now

	// 先尝试插入，若 content_hash 已存在则走更新路径
	_, err := s.db.Exec(`INSERT INTO search_lib
		(content_hash, title, url, display_url, snippet, position, score,
		 published_at, favicon_url, meta_author, meta_language, meta_source_type,
		 meta_image_url, cite_provider, cite_retrieved_at, cite_rank,
		 provider_raw, hit_count, last_hit_at, created_at, updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,0,0,?,?)`,
		it.ContentHash, it.Title, it.URL, it.DisplayURL, it.Snippet, it.Position,
		it.Score, it.PublishedAt, it.FaviconURL, it.MetaAuthor, it.MetaLanguage,
		it.MetaSourceType, it.MetaImageURL, it.CiteProvider, it.CiteRetrievedAt,
		it.CiteRank, it.ProviderRaw, it.CreatedAt, it.UpdatedAt)
	if err != nil {
		// content_hash 冲突，走更新路径
		_, err = s.db.Exec(`UPDATE search_lib SET
			title=?, url=?, display_url=?, snippet=?, position=?, score=?,
			published_at=?, favicon_url=?, meta_author=?, meta_language=?,
			meta_source_type=?, meta_image_url=?, cite_provider=?,
			cite_retrieved_at=?, cite_rank=?, provider_raw=?, updated_at=?
			WHERE content_hash=?`,
			it.Title, it.URL, it.DisplayURL, it.Snippet, it.Position, it.Score,
			it.PublishedAt, it.FaviconURL, it.MetaAuthor, it.MetaLanguage,
			it.MetaSourceType, it.MetaImageURL, it.CiteProvider,
			it.CiteRetrievedAt, it.CiteRank, it.ProviderRaw, it.UpdatedAt,
			it.ContentHash)
		if err != nil {
			return fmt.Errorf("update search_lib: %w", err)
		}
	}

	// FTS5 同步：删除旧记录后重新插入
	if s.hasFTS5 {
		var id int64
		_ = s.db.QueryRow(`SELECT id FROM search_lib WHERE content_hash=?`, it.ContentHash).Scan(&id)
		if id > 0 {
			_, _ = s.db.Exec(`DELETE FROM search_lib_fts WHERE rowid=?`, id)
			_, _ = s.db.Exec(`INSERT INTO search_lib_fts(rowid, title, snippet) VALUES(?,?,?)`,
				id, it.Title, it.Snippet)
		}
	}
	return nil
}

// Import 导入或更新一条条目。按 content_hash 去重，已存在则更新字段。
func (s *Store) Import(it Item) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.importItem(it)
}

// BatchImport 批量导入，返回成功导入条数。
func (s *Store) BatchImport(items []Item) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	n := 0
	for _, it := range items {
		if err := s.importItem(it); err != nil {
			continue
		}
		n++
	}
	return n, nil
}

// Search 检索搜索库，按 score DESC, hit_count DESC 排序。
func (s *Store) Search(query string, limit int) ([]Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if limit <= 0 {
		limit = 10
	}

	var rows *sql.Rows
	var err error

	tokens := normalizeQuery(query)
	if len(tokens) == 0 {
		// 空查询，返回最近导入的
		rows, err = s.db.Query(`SELECT id, content_hash, title, url, display_url, snippet,
			position, score, published_at, favicon_url, meta_author, meta_language,
			meta_source_type, meta_image_url, cite_provider, cite_retrieved_at,
			cite_rank, provider_raw, hit_count, last_hit_at, created_at, updated_at
			FROM search_lib ORDER BY created_at DESC LIMIT ?`, limit)
	} else {
		// LIKE 查询，对中文单字更友好，避免 FTS5 分词复杂性
		like := "%" + strings.Join(tokens, "%") + "%"
		rows, err = s.db.Query(`SELECT id, content_hash, title, url, display_url, snippet,
			position, score, published_at, favicon_url, meta_author, meta_language,
			meta_source_type, meta_image_url, cite_provider, cite_retrieved_at,
			cite_rank, provider_raw, hit_count, last_hit_at, created_at, updated_at
			FROM search_lib WHERE title LIKE ? OR snippet LIKE ?
			ORDER BY score DESC, hit_count DESC LIMIT ?`, like, like, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Item{}
	for rows.Next() {
		var it Item
		if err := rows.Scan(&it.ID, &it.ContentHash, &it.Title, &it.URL, &it.DisplayURL,
			&it.Snippet, &it.Position, &it.Score, &it.PublishedAt, &it.FaviconURL,
			&it.MetaAuthor, &it.MetaLanguage, &it.MetaSourceType, &it.MetaImageURL,
			&it.CiteProvider, &it.CiteRetrievedAt, &it.CiteRank, &it.ProviderRaw,
			&it.HitCount, &it.LastHitAt, &it.CreatedAt, &it.UpdatedAt); err != nil {
			continue
		}
		out = append(out, it)
	}
	return out, nil
}

// GetByHash 按 content_hash 精确查找。
func (s *Store) GetByHash(hash string) (*Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var it Item
	err := s.db.QueryRow(`SELECT id, content_hash, title, url, display_url, snippet,
		position, score, published_at, favicon_url, meta_author, meta_language,
		meta_source_type, meta_image_url, cite_provider, cite_retrieved_at,
		cite_rank, provider_raw, hit_count, last_hit_at, created_at, updated_at
		FROM search_lib WHERE content_hash=?`, hash).Scan(
		&it.ID, &it.ContentHash, &it.Title, &it.URL, &it.DisplayURL, &it.Snippet,
		&it.Position, &it.Score, &it.PublishedAt, &it.FaviconURL,
		&it.MetaAuthor, &it.MetaLanguage, &it.MetaSourceType, &it.MetaImageURL,
		&it.CiteProvider, &it.CiteRetrievedAt, &it.CiteRank, &it.ProviderRaw,
		&it.HitCount, &it.LastHitAt, &it.CreatedAt, &it.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &it, nil
}

// RecordHit 记录一次命中，hit_count++，last_hit_at=now。
func (s *Store) RecordHit(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`UPDATE search_lib SET hit_count=hit_count+1, last_hit_at=? WHERE id=?`,
		NowMilli(), id)
	return err
}

// Stats 返回总条数。
func (s *Store) Stats() (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var n int64
	err := s.db.QueryRow(`SELECT COUNT(*) FROM search_lib`).Scan(&n)
	return n, err
}

// normalizeQuery 把查询拆成小写 token，去除标点。
func normalizeQuery(s string) []string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimRight(s, "。！？!?,.，,;；:：")
	fields := strings.Fields(s)
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		if f != "" {
			out = append(out, f)
		}
	}
	return out
}
