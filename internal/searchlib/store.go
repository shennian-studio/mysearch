// Package searchlib 提供自建搜索库的持久化与检索。
package searchlib

import (
	"database/sql"
	"fmt"
	"math"
	"os"
	"sort"
	"strings"
	"sync"

	"github.com/blevesearch/bleve/v2"
	_ "github.com/blevesearch/bleve/v2/analysis/lang/cjk"
	_ "modernc.org/sqlite"
)

// Store 搜索库存储：SQLite 存元数据 + bleve（cjk 分词器）做中文全文检索。
// bleve 不可用时自动退回 SQLite LIKE。
type Store struct {
	db    *sql.DB
	index bleve.Index
	mu    sync.Mutex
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
	if err := s.initBleve(dbPath + ".bleve"); err != nil {
		// bleve 初始化失败不阻断：退回 SQLite LIKE 检索
		fmt.Printf("searchlib: bleve init failed, fallback to LIKE: %v\n", err)
	}
	// 启动时对账 bleve 与 SQLite：删除 bleve 中的残留 doc，补回未索引的条目
	if err := s.Resync(); err != nil {
		fmt.Printf("searchlib: resync failed: %v\n", err)
	}
	return s, nil
}

func (s *Store) initBleve(indexPath string) error {
	mapping := bleve.NewIndexMapping()
	docMapping := bleve.NewDocumentStaticMapping()

	titleMapping := bleve.NewTextFieldMapping()
	titleMapping.Analyzer = "cjk" // 中文/中日韩统一 CJK 分词器
	titleMapping.Store = true
	docMapping.AddFieldMappingsAt("title", titleMapping)

	snippetMapping := bleve.NewTextFieldMapping()
	snippetMapping.Analyzer = "cjk"
	snippetMapping.Store = true
	docMapping.AddFieldMappingsAt("snippet", snippetMapping)

	mapping.AddDocumentMapping("search_lib", docMapping)

	index, err := bleve.New(indexPath, mapping)
	if err != nil {
		// 索引已存在则直接打开
		index, err = bleve.Open(indexPath)
		if err != nil {
			return fmt.Errorf("open bleve index: %w", err)
		}
	}
	s.index = index
	return nil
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
		content_hash TEXT NOT NULL,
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

// Close 关闭数据库和 bleve 索引。
func (s *Store) Close() error {
	if s.index != nil {
		_ = s.index.Close()
	}
	return s.db.Close()
}

// importItem 内部导入：不加锁，由调用方负责锁。
// 纯插入，不做去重；同一内容可多次入库，后续若需去重可由后台任务单独处理。
func (s *Store) importItem(it Item) error {
	now := NowMilli()
	if it.CreatedAt == 0 {
		it.CreatedAt = now
	}
	it.UpdatedAt = now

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
		return fmt.Errorf("insert search_lib: %w", err)
	}
	// 同步到 bleve 倒排索引（title/snippet，cjk 分词）；失败不阻断导入
	if s.index != nil {
		if ierr := s.index.Index(it.ContentHash, map[string]interface{}{
			"title":   it.Title,
			"snippet": it.Snippet,
			"url":     it.URL,
		}); ierr != nil {
			fmt.Printf("searchlib: bleve index %s failed: %v\n", it.ContentHash[:8], ierr)
		}
	}
	return nil
}

// Import 导入一批条目，纯插入不去重，返回成功导入条数。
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
// 优先用 bleve（cjk 分词器，中文友好）；bleve 不可用或查询失败时退回 SQLite LIKE。
func (s *Store) Search(query string, limit int) ([]Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if limit <= 0 {
		limit = 10
	}

	// 1) bleve 检索（中文分词）
	if s.index != nil {
		bleveQuery := bleve.NewMatchQuery(query)
		bleveQuery.SetField("title")
		snippetQuery := bleve.NewMatchQuery(query)
		snippetQuery.SetField("snippet")
		boolQuery := bleve.NewDisjunctionQuery(bleveQuery, snippetQuery)
		req := bleve.NewSearchRequestOptions(boolQuery, limit, 0, false)
		res, err := s.index.Search(req)
		if err == nil && res != nil && len(res.Hits) > 0 {
			ids := make([]string, 0, len(res.Hits))
			for _, h := range res.Hits {
				ids = append(ids, h.ID)
			}
			items, err := s.fetchByHashes(ids, limit)
			if err != nil {
				return nil, err
			}
			return rankItems(items), nil
		}
	}

	// 2) 回退：SQLite LIKE
	items, err := s.searchLike(query, limit)
	if err != nil {
		return nil, err
	}
	return rankItems(items), nil
}

// rankItems 按“基础相关性分 + 时间衰减后的命中权重”降序排列。
// hit_count 越高、最近越被命中，分越高；30 天未命中则衰减至 ~37%。
// 避免旧条目的高 hit_count 长期压过新鲜条目。
func rankItems(items []Item) []Item {
	now := NowMilli()
	const tauDays = 30.0
	sort.Slice(items, func(i, j int) bool {
		si := items[i].Score + decayScore(items[i], now, tauDays)
		sj := items[j].Score + decayScore(items[j], now, tauDays)
		if si != sj {
			return si > sj
		}
		return items[i].LastHitAt > items[j].LastHitAt
	})
	return items
}

// decayScore 返回基于 hit_count 与距上次命中时间的衰减分。
func decayScore(it Item, now int64, tauDays float64) float64 {
	if it.LastHitAt <= 0 {
		return 0
	}
	days := float64(now-it.LastHitAt) / (24.0 * 3600.0 * 1000.0)
	if days < 0 {
		days = 0
	}
	return math.Exp(-days/tauDays) * float64(it.HitCount) * 0.1
}

// fetchByHashes 按 content_hash 列表取回完整记录，保持 bleve 命中顺序。
func (s *Store) fetchByHashes(hashes []string, limit int) ([]Item, error) {
	if len(hashes) > limit {
		hashes = hashes[:limit]
	}
	out := make([]Item, 0, len(hashes))
	for _, h := range hashes {
		var it Item
		err := s.db.QueryRow(`SELECT id, content_hash, title, url, display_url, snippet,
			position, score, published_at, favicon_url, meta_author, meta_language,
			meta_source_type, meta_image_url, cite_provider, cite_retrieved_at,
			cite_rank, provider_raw, hit_count, last_hit_at, created_at, updated_at
			FROM search_lib WHERE content_hash=?`, h).Scan(
			&it.ID, &it.ContentHash, &it.Title, &it.URL, &it.DisplayURL, &it.Snippet,
			&it.Position, &it.Score, &it.PublishedAt, &it.FaviconURL,
			&it.MetaAuthor, &it.MetaLanguage, &it.MetaSourceType, &it.MetaImageURL,
			&it.CiteProvider, &it.CiteRetrievedAt, &it.CiteRank, &it.ProviderRaw,
			&it.HitCount, &it.LastHitAt, &it.CreatedAt, &it.UpdatedAt)
		if err == nil {
			out = append(out, it)
		}
	}
	return out, nil
}

// searchLike 回退路径：LIKE 查询（中文按 token 拆分 OR 匹配）。
func (s *Store) searchLike(query string, limit int) ([]Item, error) {
	tokens := normalizeQuery(query)
	var rows *sql.Rows
	var err error

	if len(tokens) == 0 {
		rows, err = s.db.Query(`SELECT id, content_hash, title, url, display_url, snippet,
			position, score, published_at, favicon_url, meta_author, meta_language,
			meta_source_type, meta_image_url, cite_provider, cite_retrieved_at,
			cite_rank, provider_raw, hit_count, last_hit_at, created_at, updated_at
			FROM search_lib ORDER BY created_at DESC LIMIT ?`, limit)
	} else {
		conds := make([]string, 0, len(tokens)*2)
		args := make([]interface{}, 0, len(tokens)*2)
		for _, t := range tokens {
			like := "%" + t + "%"
			conds = append(conds, "title LIKE ?", "snippet LIKE ?")
			args = append(args, like, like)
		}
		query := `SELECT id, content_hash, title, url, display_url, snippet,
			position, score, published_at, favicon_url, meta_author, meta_language,
			meta_source_type, meta_image_url, cite_provider, cite_retrieved_at,
			cite_rank, provider_raw, hit_count, last_hit_at, created_at, updated_at
			FROM search_lib WHERE ` + strings.Join(conds, " OR ") + `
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

// GetByID 按 ID 查询单条。
func (s *Store) GetByID(id int64) (*Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var it Item
	err := s.db.QueryRow(`SELECT id, content_hash, title, url, display_url, snippet,
		position, score, published_at, favicon_url, meta_author, meta_language,
		meta_source_type, meta_image_url, cite_provider, cite_retrieved_at,
		cite_rank, provider_raw, hit_count, last_hit_at, created_at, updated_at
		FROM search_lib WHERE id=?`, id).Scan(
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
	return s.RecordHits([]int64{id})
}

// RecordHits 批量记录命中：一次 SQL 更新多个 id 的 hit_count/last_hit_at。
func (s *Store) RecordHits(ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	placeholders := make([]string, 0, len(ids))
	args := make([]interface{}, 0, len(ids)+1)
	args = append(args, NowMilli())
	for _, id := range ids {
		placeholders = append(placeholders, "?")
		args = append(args, id)
	}
	_, err := s.db.Exec(`UPDATE search_lib SET hit_count=hit_count+1, last_hit_at=? WHERE id IN (`+strings.Join(placeholders, ",")+`)`, args...)
	return err
}

// DeleteByHash 按 content_hash 删除 SQLite 行，并同步删除 bleve 索引文档。
func (s *Store) DeleteByHash(contentHash string) error {
	if strings.TrimSpace(contentHash) == "" {
		return fmt.Errorf("content_hash empty")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`DELETE FROM search_lib WHERE content_hash = ?`, contentHash)
	if err != nil {
		return err
	}
	if s.index != nil {
		if derr := s.index.Delete(contentHash); derr != nil {
			fmt.Printf("searchlib: delete bleve %s failed: %v\n", contentHash[:8], derr)
		}
	}
	return nil
}

// Dedup 按 content_hash 去重：同一 content_hash 保留 id 最小（最早）的一条，删除其余重复行。
// 返回删除的行数。不自动调用，仅供后台管理手动触发。
func (s *Store) Dedup() (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	// 先查出要删除的 content_hash，以便同步清理 bleve 索引
	rows, err := s.db.Query(`SELECT content_hash FROM search_lib WHERE id NOT IN (
		SELECT MIN(id) FROM search_lib GROUP BY content_hash
	)`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var dupHashes []string
	for rows.Next() {
		var h string
		if err := rows.Scan(&h); err == nil {
			dupHashes = append(dupHashes, h)
		}
	}
	// 从 bleve 删除重复文档
	if s.index != nil {
		for _, h := range dupHashes {
			if derr := s.index.Delete(h); derr != nil {
				fmt.Printf("searchlib: dedup delete bleve %s failed: %v\n", h[:8], derr)
			}
		}
	}
	// 从 SQLite 删除重复行
	res, err := s.db.Exec(`DELETE FROM search_lib WHERE id NOT IN (
		SELECT MIN(id) FROM search_lib GROUP BY content_hash
	)`)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// Stats 返回总条数。
func (s *Store) Stats() (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var n int64
	err := s.db.QueryRow(`SELECT COUNT(*) FROM search_lib`).Scan(&n)
	return n, err
}

// Resync 把 bleve 倒排与 SQLite 元数据对账，防止“搜到但查无此行”或“该有的搜不到”：
//  1. bleve 中有但 SQLite 中无的 doc，从 bleve 删除（残留清理）
//  2. SQLite 中有但 bleve 中无的 doc，重新入 bleve（补齐索引）
//
// 调用时必须已持有 s.mu（New() 启动阶段或外层已锁）。
func (s *Store) Resync() error {
	if s.index == nil {
		return nil
	}
	// 1) 收集 bleve 的全部 doc ID（= content_hash）
	q := bleve.NewMatchAllQuery()
	req := bleve.NewSearchRequestOptions(q, 100000, 0, false)
	res, err := s.index.Search(req)
	if err != nil {
		return fmt.Errorf("bleve matchall: %w", err)
	}
	bleveIDs := map[string]struct{}{}
	for _, h := range res.Hits {
		bleveIDs[h.ID] = struct{}{}
	}
	// 2) bleve 有但 SQLite 无的，从 bleve 删除
	for id := range bleveIDs {
		var exists string
		if err := s.db.QueryRow(`SELECT content_hash FROM search_lib WHERE content_hash=?`, id).Scan(&exists); err != nil {
			if derr := s.index.Delete(id); derr != nil {
				fmt.Printf("searchlib: resync delete bleve %s failed: %v\n", id[:8], derr)
			}
		}
	}
	// 3) SQLite 有但 bleve 无的，取完整记录重新索引
	rows, err := s.db.Query(`SELECT content_hash FROM search_lib`)
	if err != nil {
		return fmt.Errorf("sqlite list: %w", err)
	}
	defer rows.Close()
	var sqliteHashes []string
	for rows.Next() {
		var h string
		if err := rows.Scan(&h); err == nil {
			sqliteHashes = append(sqliteHashes, h)
		}
	}
	for _, h := range sqliteHashes {
		if _, ok := bleveIDs[h]; ok {
			continue
		}
		items, err := s.fetchByHashes([]string{h}, 1)
		if err != nil || len(items) == 0 {
			continue
		}
		it := items[0]
		if ierr := s.index.Index(it.ContentHash, map[string]interface{}{
			"title":   it.Title,
			"snippet": it.Snippet,
			"url":     it.URL,
		}); ierr != nil {
			fmt.Printf("searchlib: resync reindex %s failed: %v\n", h[:8], ierr)
		}
	}
	return nil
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

// IndexStats 返回 bleve 倒排索引统计，用于后台管理。
func (s *Store) IndexStats() (uint64, []string, error) {
	if s.index == nil {
		return 0, nil, fmt.Errorf("bleve index not enabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	docCount, err := s.index.DocCount()
	if err != nil {
		return 0, nil, err
	}
	fields, err := s.index.Fields()
	if err != nil {
		return 0, nil, err
	}
	return docCount, fields, nil
}

// IndexDict 返回指定字段的分词词典（term 列表）。
func (s *Store) IndexDict(field string) ([]string, error) {
	if s.index == nil {
		return nil, fmt.Errorf("bleve index not enabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	fd, err := s.index.FieldDict(field)
	if err != nil {
		return nil, err
	}
	defer fd.Close()
	var terms []string
	for {
		tf, err := fd.Next()
		if err != nil || tf == nil {
			break
		}
		terms = append(terms, tf.Term)
	}
	return terms, nil
}

// IndexDoc 返回指定 ID 的文档在 bleve 里的字段内容。
func (s *Store) IndexDoc(id string) (map[string]interface{}, error) {
	if s.index == nil {
		return nil, fmt.Errorf("bleve index not enabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	doc, err := s.index.Document(id)
	if err != nil {
		return nil, err
	}
	if doc == nil {
		return map[string]interface{}{}, nil
	}
	return map[string]interface{}{
		"id": doc.ID,
	}, nil
}

// RebuildIndex 全量重建 bleve 倒排索引：先清空 bleve 所有文档，再从 SQLite 重新索引。
func (s *Store) RebuildIndex() error {
	if s.index == nil {
		return fmt.Errorf("bleve index not enabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	// 1) 取出 bleve 中全部 doc ID，逐个删除
	q := bleve.NewMatchAllQuery()
	req := bleve.NewSearchRequestOptions(q, 100000, 0, false)
	res, err := s.index.Search(req)
	if err != nil {
		return err
	}
	for _, h := range res.Hits {
		if derr := s.index.Delete(h.ID); derr != nil {
			fmt.Printf("searchlib: rebuild delete %s failed: %v\n", h.ID[:8], derr)
		}
	}
	// 2) 从 SQLite 重新索引所有条目
	rows, err := s.db.Query(`SELECT content_hash FROM search_lib`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var hashes []string
	for rows.Next() {
		var h string
		if err := rows.Scan(&h); err == nil {
			hashes = append(hashes, h)
		}
	}
	for _, h := range hashes {
		items, err := s.fetchByHashes([]string{h}, 1)
		if err != nil || len(items) == 0 {
			continue
		}
		it := items[0]
		if ierr := s.index.Index(it.ContentHash, map[string]interface{}{
			"title":   it.Title,
			"snippet": it.Snippet,
			"url":     it.URL,
		}); ierr != nil {
			fmt.Printf("searchlib: rebuild index %s failed: %v\n", h[:8], ierr)
		}
	}
	return nil
}
