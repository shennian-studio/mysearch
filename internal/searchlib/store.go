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

// Store 搜索库存储：SQLite 存元数据 + LIKE 倒排检索。
type Store struct {
	db   *sql.DB
	mu   sync.Mutex
}

// New 打开/创建搜索库数据库。
func New(dbPath string) (*Store, error) {
	if dir := pathDir(dbPath); dir != "" {
		_ = os.MkdirAll(dir, 0o755)
	}
	db, err := sql.Open("sqlite", dbPath+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: db}
	if err := s.initSQLite(); err != nil {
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

func (s *Store) initSQLite() error {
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
	_, err = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_search_lib_hash ON search_lib(content_hash)`)
	return err
}

// Close 关闭数据库。
func (s *Store) Close() error {
	return s.db.Close()
}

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

	tokens := normalizeQuery(query)
	var rows *sql.Rows
	var err error

	if len(tokens) == 0 {
		// 空查询，返回最近导入的
		rows, err = s.db.Query(`SELECT id, content_hash, title, url, display_url, snippet,
			position, score, published_at, favicon_url, meta_author, meta_language,
			meta_source_type, meta_image_url, cite_provider, cite_retrieved_at,
			cite_rank, provider_raw, hit_count, last_hit_at, created_at, updated_at
			FROM search_lib ORDER BY created_at DESC LIMIT ?`, limit)
	} else {
		// LIKE 查询：对每个 token 分别构建条件，用 OR 连接，提升中文命中率
		titleConds := make([]string, 0, len(tokens))
		snipConds := make([]string, 0, len(tokens))
		args := make([]interface{}, 0, len(tokens)*2)
		for _, t := range tokens {
			like := "%" + t + "%"
			titleConds = append(titleConds, "title LIKE ?")
			snipConds = append(snipConds, "snippet LIKE ?")
			args = append(args, like, like)
		}
		titleWhere := strings.Join(titleConds, " OR ")
		snipWhere := strings.Join(snipConds, " OR ")
		query := `SELECT id, content_hash, title, url, display_url, snippet,
			position, score, published_at, favicon_url, meta_author, meta_language,
			meta_source_type, meta_image_url, cite_provider, cite_retrieved_at,
			cite_rank, provider_raw, hit_count, last_hit_at, created_at, updated_at
			FROM search_lib WHERE (` + titleWhere + `) OR (` + snipWhere + `)
			ORDER BY score DESC, hit_count DESC LIMIT ?`
		args = append(args, limit)
		rows, err = s.db.Query(query, args...)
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
