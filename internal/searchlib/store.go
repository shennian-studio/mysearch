// Package searchlib 提供自建搜索库的持久化与检索。
package searchlib

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/blevesearch/bleve/v2"
	_ "github.com/blevesearch/bleve/v2/analysis/lang/cjk"
	_ "modernc.org/sqlite"
)

// Store 搜索库存储：SQLite 存元数据 + bleve（cjk 分词器）做中文全文检索。
// bleve 不可用时自动退回 SQLite LIKE。
type Store struct {
	db        *sql.DB
	index     bleve.Index
	mu        sync.Mutex
	ranker    Ranker // 打分排序算法（解耦，可注入/替换）
	indexPath string // bleve 倒排目录，用于统计磁盘占用
	dbPath    string // SQLite 库文件路径，用于统计文件大小（Vacuum 前后对比）

	// 词频统计（供排序插件判断稀有词）：词 → 文档频率，惰性构建。
	// 全库分词是重活（8k 行 / 32MB 文本约 2.7s，arm64 手机约 17s），
	// 所以建好的表落盘缓存，重启后签名对得上就直接加载，不再重算。
	dfMu     sync.Mutex
	df       map[string]int
	dfDirty  bool // 内容变更后标记失效，下次查询重建
	dfFailed bool // 重建失败，本次进程内不再重试（防每次查询都扫全库）

	// 词频表落盘路径（<db>.df.json）；空表示不落盘（如纯内存测试库）。
	dfCachePath string

	// 关闭幂等：defer Close() 与显式 Close() 并存时只真正关一次。
	closeOnce sync.Once
	closeErr  error
}

// New 打开/创建搜索库数据库。
func New(dbPath string) (*Store, error) {
	if dir := pathDir(dbPath); dir != "" {
		_ = os.MkdirAll(dir, 0o755)
	}
	db, err := sql.Open("sqlite", dbPath+"?_pragma=journal_mode(DELETE)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: db, ranker: LookupRanker("", DefaultRankParams()), dbPath: dbPath}
	if err := s.initSQLite(); err != nil {
		db.Close()
		return nil, err
	}
	s.dfCachePath = dbPath + ".df.json"
	// 词频表是重活（全库分词，手机约 17s），签名对得上就直接加载磁盘缓存。
	// 加载失败不影响使用：留空则首次查询时重建。
	_ = s.loadDFCache()
	s.indexPath = dbPath + ".bleve"
	if err := s.initBleve(s.indexPath); err != nil {
		// bleve 初始化失败不阻断：退回 SQLite LIKE 检索
		fmt.Printf("searchlib: bleve init failed, fallback to LIKE: %v\n", err)
	}
	// 启动只做增量对账：清理 bleve 残留，**不补建缺失文档**。
	// 补建等于重建（实测 8363 行约 265 秒），必须由使用者显式确认后触发。
	s.startupReconcile()
	return s, nil
}

// SetRanker 注入打分排序算法（解耦：配置选算法名 + 公开参数，不碰检索代码）。
func (s *Store) SetRanker(r Ranker) {
	if r != nil {
		// 插件需要分词/词频才能判断相关性 → 自动注入宿主能力
		if cb, ok := r.(CapabilityBinder); ok {
			cb.BindCapabilities(s.DF, s.Tokens)
		}
		s.ranker = r
	}
}

// JournalMode 查询当前 SQLite journal 模式（wal|delete|memory|off）。
func (s *Store) JournalMode() string {
	var mode string
	_ = s.db.QueryRow("PRAGMA journal_mode").Scan(&mode)
	return mode
}

// SetJournalMode 切换 SQLite journal 模式（wal|delete|memory|off）。
// 切换 WAL->DELETE 会自动 checkpoint 并清理 WAL 文件。
func (s *Store) SetJournalMode(mode string) (string, error) {
	var current string
	err := s.db.QueryRow("PRAGMA journal_mode=" + mode).Scan(&current)
	if err != nil {
		return "", err
	}
	return current, nil
}

func (s *Store) initBleve(indexPath string) error {
	mapping := bleve.NewIndexMapping()
	docMapping := bleve.NewDocumentStaticMapping()

	titleMapping := bleve.NewTextFieldMapping()
	titleMapping.Analyzer = "cjk" // 中文/中日韩统一 CJK 分词器
	titleMapping.Store = false    // 不需要从 bleve 直接返回原文，通过 content_hash 到 SQLite 取完整记录
	docMapping.AddFieldMappingsAt("title", titleMapping)

	snippetMapping := bleve.NewTextFieldMapping()
	snippetMapping.Analyzer = "cjk"
	snippetMapping.Store = false
	docMapping.AddFieldMappingsAt("snippet", snippetMapping)

	queryMapping := bleve.NewTextFieldMapping()
	queryMapping.Analyzer = "cjk"
	queryMapping.Store = false
	docMapping.AddFieldMappingsAt("query", queryMapping)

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
		snippet TEXT NOT NULL,
		position INTEGER DEFAULT 0,
		meta_source_type TEXT,
		query TEXT,
		cite_provider TEXT NOT NULL,
		cite_retrieved_at INTEGER,
		cite_rank INTEGER,
		created_at INTEGER NOT NULL
	)`)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_search_lib_hash ON search_lib(content_hash)`)
	if err != nil {
		return err
	}
	// 迁移：老库补 query 列（provenance，来源查询）。列已存在则忽略。
	_, err = s.db.Exec(`ALTER TABLE search_lib ADD COLUMN query TEXT`)
	if err != nil && !strings.Contains(err.Error(), "duplicate column") {
		return fmt.Errorf("migrate search_lib.query: %w", err)
	}
	// 用户自定义维护规则。引擎不内置任何"什么算该清理"的判断：
	// 每条规则都是使用者自己写下的一条过滤条件，命名、开关、备注都由人决定。
	_, err = s.db.Exec(`CREATE TABLE IF NOT EXISTS lib_rule (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL UNIQUE,
		filter_json TEXT NOT NULL,
		enabled INTEGER NOT NULL DEFAULT 1,
		note TEXT,
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL
	)`)
	if err != nil {
		return fmt.Errorf("create lib_rule: %w", err)
	}
	return nil
}

// Close 关闭数据库和 bleve 索引。可重复调用（幂等）：
// defer Close() 与显式 Close() 并存时不应 panic。
func (s *Store) Close() error {
	s.closeOnce.Do(func() {
		if s.index != nil {
			_ = s.index.Close()
			s.index = nil
		}
		s.closeErr = s.db.Close()
	})
	return s.closeErr
}

// importItem 内部导入：不加锁，由调用方负责锁。
// 纯插入，不做全库去重：热路径上不能跨批/跨来源合并（同 URL 不同来源是各自的有效记录）。
// 批内去重由 ImportFromSearchOutcome 负责；全库去重是后台 Dedup 的活。
func (s *Store) importItem(it Item) error {
	now := NowMilli()
	if it.CreatedAt == 0 {
		it.CreatedAt = now
	}

	_, err := s.db.Exec(`INSERT INTO search_lib
		(content_hash, title, url, snippet, position,
		 meta_source_type, query, cite_provider, cite_retrieved_at,
		 cite_rank, created_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?)`,
		it.ContentHash, it.Title, it.URL, it.Snippet, it.Position,
		it.MetaSourceType, it.Query, it.CiteProvider,
		it.CiteRetrievedAt, it.CiteRank, it.CreatedAt)
	if err != nil {
		return fmt.Errorf("insert search_lib: %w", err)
	}
	// 同步到 bleve 倒排索引（title/snippet，cjk 分词）；失败不阻断导入
	if s.index != nil {
		if ierr := s.index.Index(it.ContentHash, map[string]interface{}{
			"title":   it.Title,
			"snippet": it.Snippet,
		}); ierr != nil {
			fmt.Printf("searchlib: bleve index %s failed: %v\n", shortHash(it.ContentHash), ierr)
		}
	}
	// 增量维护词频统计（供排序插件判断稀有词）
	s.addDF(it.Title, it.Snippet)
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

// Search 检索搜索库，按“本次查询实时相关度 + 命中衰减”排序。
// 优先用 bleve（cjk 分词器，中文友好）；bleve 不可用或查询失败时退回 SQLite LIKE。
func (s *Store) Search(query string, limit int) ([]Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if limit <= 0 {
		limit = 10
	}

	// 1) bleve 检索（中文分词 + 前缀匹配）
	// 前缀匹配对字母+数字混合词（如 Qwen4）和原始查询词前缀检索特别有用
	if s.index != nil {
		// 全词匹配
		titleMatch := bleve.NewMatchQuery(query)
		titleMatch.SetField("title")
		snippetMatch := bleve.NewMatchQuery(query)
		snippetMatch.SetField("snippet")
		queryMatch := bleve.NewMatchQuery(query)
		queryMatch.SetField("query")

		// 前缀匹配（Qwen -> Qwen4/Qwen3.8，Qwen4 开源 -> Qwen4 开源 小模型...）
		titlePrefix := bleve.NewPrefixQuery(query)
		titlePrefix.SetField("title")
		snippetPrefix := bleve.NewPrefixQuery(query)
		snippetPrefix.SetField("snippet")
		queryPrefix := bleve.NewPrefixQuery(query)
		queryPrefix.SetField("query")

		boolQuery := bleve.NewDisjunctionQuery(
			titleMatch, snippetMatch, queryMatch,
			titlePrefix, snippetPrefix, queryPrefix,
		)
		req := bleve.NewSearchRequestOptions(boolQuery, limit, 0, false)
		res, err := s.index.Search(req)
		if err == nil && res != nil && len(res.Hits) > 0 {
			ids := make([]string, 0, len(res.Hits))
			match := make(map[string]float64, len(res.Hits))
			for _, h := range res.Hits {
				ids = append(ids, h.ID)
				match[h.ID] = h.Score
			}
			items, err := s.fetchByHashes(ids, limit)
			if err != nil {
				return nil, err
			}
			for i := range items {
				items[i].Score = match[items[i].ContentHash]
			}
			return s.rank(query, items), nil
		}
	}

	// 2) 回退：SQLite LIKE
	items, err := s.searchLike(query, limit)
	if err != nil {
		return nil, err
	}
	return s.rank(query, items), nil
}

// rank 调用当前排序算法。实现了 QueryRanker 的算法能看到查询词并过滤结果
// （允许返回更少的条目），否则退回 Rank（只排序，条数不变）。
func (s *Store) rank(query string, items []Item) []Item {
	if qr, ok := s.ranker.(QueryRanker); ok {
		return qr.RankQuery(query, items, NowMilli())
	}
	return s.ranker.Rank(items, NowMilli())
}

// fetchByHashes 按 content_hash 列表取回完整记录，保持 bleve 命中顺序。
func (s *Store) fetchByHashes(hashes []string, limit int) ([]Item, error) {
	if len(hashes) > limit {
		hashes = hashes[:limit]
	}
	out := make([]Item, 0, len(hashes))
	for _, h := range hashes {
		var it Item
		err := s.db.QueryRow(`SELECT id, content_hash, title, url, snippet,
			position, meta_source_type, query, cite_provider,
			cite_retrieved_at, cite_rank, created_at
			FROM search_lib WHERE content_hash=?`, h).Scan(
			&it.ID, &it.ContentHash, &it.Title, &it.URL, &it.Snippet,
			&it.Position, &it.MetaSourceType, &it.Query,
			&it.CiteProvider, &it.CiteRetrievedAt, &it.CiteRank,
			&it.CreatedAt)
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
		rows, err = s.db.Query(`SELECT id, content_hash, title, url, snippet,
			position, meta_source_type, query, cite_provider,
			cite_retrieved_at, cite_rank, created_at
			FROM search_lib ORDER BY created_at DESC LIMIT ?`, limit)
	} else {
		conds := make([]string, 0, len(tokens)*2)
		args := make([]interface{}, 0, len(tokens)*2)
		for _, t := range tokens {
			like := "%" + t + "%"
			conds = append(conds, "title LIKE ?", "snippet LIKE ?")
			args = append(args, like, like)
		}
		query := `SELECT id, content_hash, title, url, snippet,
			position, meta_source_type, query, cite_provider,
			cite_retrieved_at, cite_rank, created_at
			FROM search_lib WHERE ` + strings.Join(conds, " OR ") + `
			ORDER BY created_at DESC LIMIT ?`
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
		if err := rows.Scan(&it.ID, &it.ContentHash, &it.Title, &it.URL, &it.Snippet,
			&it.Position, &it.MetaSourceType, &it.Query,
			&it.CiteProvider, &it.CiteRetrievedAt, &it.CiteRank,
			&it.CreatedAt); err != nil {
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
	err := s.db.QueryRow(`SELECT id, content_hash, title, url, snippet,
		position, meta_source_type, cite_provider,
		cite_retrieved_at, cite_rank, created_at
		FROM search_lib WHERE content_hash=?`, hash).Scan(
		&it.ID, &it.ContentHash, &it.Title, &it.URL, &it.Snippet,
		&it.Position, &it.MetaSourceType,
		&it.CiteProvider, &it.CiteRetrievedAt, &it.CiteRank,
		&it.CreatedAt)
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
	err := s.db.QueryRow(`SELECT id, content_hash, title, url, snippet,
		position, meta_source_type, cite_provider,
		cite_retrieved_at, cite_rank, created_at
		FROM search_lib WHERE id=?`, id).Scan(
		&it.ID, &it.ContentHash, &it.Title, &it.URL, &it.Snippet,
		&it.Position, &it.MetaSourceType,
		&it.CiteProvider, &it.CiteRetrievedAt, &it.CiteRank,
		&it.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &it, nil
}

// DeleteByHash 按 content_hash 删除 SQLite 行，并同步删除 bleve 索引文档。
func (s *Store) DeleteByHash(contentHash string) error {
	if strings.TrimSpace(contentHash) == "" {
		return fmt.Errorf("content_hash empty")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	// 先算词频扣减量（行删了就统计不到），再删行
	delta, derr := s.tokenDelta("content_hash = ?", contentHash)
	_, err := s.db.Exec(`DELETE FROM search_lib WHERE content_hash = ?`, contentHash)
	if err != nil {
		return err
	}
	if s.index != nil {
		if ierr := s.index.Delete(contentHash); ierr != nil {
			fmt.Printf("searchlib: delete bleve %s failed: %v\n", shortHash(contentHash), ierr)
		}
	}
	if derr == nil {
		s.applyDFDelta(delta) // 增量扣减词频，不整表重算
	} else {
		s.markDFDirty() // 扣减统计失败才退回全量
	}
	return nil
}

// Dedup 按 content_hash 去重：同一 content_hash 保留 id 最小（最早）的一条，删除其余重复行。
// 返回删除的行数。不自动调用，仅供后台管理手动触发。
// Dedup 后台/手动全库去重：仅合并完全一致（同 content_hash = 标题+URL+摘要全同）的行。
// 同一 URL 但不同摘要/不同来源/不同语言是不同的快照，各有信息，不合并。
// 这是后台任务，不在导入热路径上。
const dedupKeepSQL = `id NOT IN (
	SELECT MIN(id) FROM search_lib GROUP BY content_hash
)`

func (s *Store) Dedup() (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	// 先查出要删除的 content_hash，以便同步清理 bleve 索引
	rows, err := s.db.Query(`SELECT content_hash FROM search_lib WHERE ` + dedupKeepSQL)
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
	// 先算词频扣减量（要删的行删掉就统计不到了）
	delta, derr := s.tokenDelta(dedupKeepSQL)
	// 从 SQLite 删除重复行（先删行，再判断索引该不该动）
	res, err := s.db.Exec(`DELETE FROM search_lib WHERE ` + dedupKeepSQL)
	if err != nil {
		return 0, err
	}
	// 索引增量删除：**仅当该 hash 在库中已无任何行时**才删索引文档。
	// 去重是"同 hash 多行保留一行"，保留下来的那行仍用同一 hash 作为文档 ID，
	// 无脑删索引会让幸存的那条搜不到（曾经的 bug）。这与 purge 的处理一致。
	if s.index != nil {
		for _, h := range dupHashes {
			var exists string
			if qerr := s.db.QueryRow(`SELECT content_hash FROM search_lib WHERE content_hash=? LIMIT 1`, h).Scan(&exists); qerr == nil {
				continue // 还有行用这个 hash，索引文档必须留着
			}
			if derr := s.index.Delete(h); derr != nil {
				fmt.Printf("searchlib: dedup delete bleve %s failed: %v\n", shortHash(h), derr)
			}
		}
	}
	if derr == nil {
		s.applyDFDelta(delta) // 增量扣减词频，不整表重算
	} else {
		s.markDFDirty() // 扣减统计失败才退回全量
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

// ResyncResult 对账结果：删掉多少残留、补建多少文档。
type ResyncResult struct {
	Removed int `json:"removed"` // bleve 有但 SQLite 已无，已从倒排删除
	Added   int `json:"added"`   // SQLite 有但 bleve 无，已补建；>0 说明这次是重建
}

// libDoc 重建索引时需要的三个字段。
type libDoc struct{ id, title, snippet string }

// Resync 对账 bleve 倒排与 SQLite 元数据，会**补齐缺失文档（= 重建）**。
// 重建是分钟级操作（实测 8363 行约 265 秒），只能由使用者显式触发：
// CLI `lib resync` 或 POST /api/lib/resync。启动流程**不再**调用它。
func (s *Store) Resync() (ResyncResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out ResyncResult
	if s.index == nil {
		return out, fmt.Errorf("倒排索引不可用（bleve 未初始化），无法对账")
	}
	bleveIDs, err := s.bleveIDsLocked()
	if err != nil {
		return out, err
	}
	sqliteIDs, allDocs, err := s.sqliteIDsLocked()
	if err != nil {
		return out, err
	}
	// 1) bleve 有但 SQLite 无的，从 bleve 删除
	for id := range bleveIDs {
		if _, ok := sqliteIDs[id]; ok {
			continue
		}
		if derr := s.index.Delete(id); derr != nil {
			fmt.Printf("searchlib: resync delete bleve %s failed: %v\n", shortHash(id), derr)
		} else {
			out.Removed++
		}
	}
	// 2) SQLite 有但 bleve 无的，分批补进倒排（这一步就是重建）
	var pending []libDoc
	for _, d := range allDocs {
		if _, ok := bleveIDs[d.id]; !ok {
			pending = append(pending, d)
		}
	}
	for i := 0; i < len(pending); i += resyncBatchSize {
		end := i + resyncBatchSize
		if end > len(pending) {
			end = len(pending)
		}
		batch := s.index.NewBatch()
		for _, d := range pending[i:end] {
			if err := batch.Index(d.id, map[string]interface{}{
				"title":   d.title,
				"snippet": d.snippet,
			}); err != nil {
				fmt.Printf("searchlib: resync queue %s failed: %v\n", shortHash(d.id), err)
			}
		}
		if err := s.index.Batch(batch); err != nil {
			fmt.Printf("searchlib: resync batch %d-%d failed: %v\n", i, end, err)
		} else {
			out.Added += end - i
		}
	}
	return out, nil
}

// startupReconcile 启动时只做**增量**清理：删掉 bleve 里 SQLite 已无的残留文档。
// 绝不补齐缺失文档——补齐就是重建，实测 8363 行要 265 秒，必须由使用者确认后显式触发。
// 索引缺文档时宁可让本地检索结果变少并打日志，也不在无人确认的情况下跑几分钟。
func (s *Store) startupReconcile() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.index == nil {
		return
	}
	bleveIDs, err := s.bleveIDsLocked()
	if err != nil {
		fmt.Printf("searchlib: startup reconcile skipped: %v\n", err)
		return
	}
	sqliteIDs, _, err := s.sqliteIDsLocked()
	if err != nil {
		fmt.Printf("searchlib: startup reconcile skipped: %v\n", err)
		return
	}
	removed := 0
	for id := range bleveIDs {
		if _, ok := sqliteIDs[id]; ok {
			continue
		}
		if derr := s.index.Delete(id); derr == nil {
			removed++
		}
	}
	if removed > 0 {
		fmt.Printf("searchlib: 启动对账清理残留 %d 条\n", removed)
	}
	// 只报不补：缺多少条、要不要重建，交给使用者决定。
	if missing := len(sqliteIDs) - (len(bleveIDs) - removed); missing > 0 {
		fmt.Printf("searchlib: 索引缺 %d 条，启动不自动重建。需要时显式执行: mysearch-cli lib resync\n", missing)
	}
}

// bleveIDsLocked 取倒排里的全部文档 ID（= content_hash）。调用方须持锁。
func (s *Store) bleveIDsLocked() (map[string]struct{}, error) {
	q := bleve.NewMatchAllQuery()
	req := bleve.NewSearchRequestOptions(q, 100000, 0, false)
	res, err := s.index.Search(req)
	if err != nil {
		return nil, fmt.Errorf("bleve matchall: %w", err)
	}
	out := make(map[string]struct{}, len(res.Hits))
	for _, h := range res.Hits {
		out[h.ID] = struct{}{}
	}
	return out, nil
}

// sqliteIDsLocked 一次性读出 SQLite 全部 (hash, title, snippet)。
// 逐行回查 SQLite 是 N 次查询，同样拖慢重建。调用方须持锁。
func (s *Store) sqliteIDsLocked() (map[string]struct{}, []libDoc, error) {
	rows, err := s.db.Query(`SELECT content_hash, COALESCE(title,''), COALESCE(snippet,'') FROM search_lib`)
	if err != nil {
		return nil, nil, fmt.Errorf("sqlite list: %w", err)
	}
	defer rows.Close()
	ids := map[string]struct{}{}
	var docs []libDoc
	for rows.Next() {
		var d libDoc
		if err := rows.Scan(&d.id, &d.title, &d.snippet); err != nil {
			continue
		}
		ids[d.id] = struct{}{}
		docs = append(docs, d)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("sqlite list: %w", err)
	}
	return ids, docs, nil
}

// resyncBatchSize 对账补索引时每批提交条数。太小提交次数多，太大内存占用高。
const resyncBatchSize = 500

// shortHash 截断 hash 到 8 字符（空或短则原样，避免切片越界）。
func shortHash(h string) string {
	if len(h) > 8 {
		return h[:8]
	}
	return h
}

// normalizeQuery 把查询拆成小写 token，去除标点。
func normalizeQuery(s string) []string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimRight(s, "。！？!?.，;；:：")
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
func (s *Store) IndexStats() (uint64, []string, int64, error) {
	if s.index == nil {
		return 0, nil, 0, fmt.Errorf("bleve index not enabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	docCount, err := s.index.DocCount()
	if err != nil {
		return 0, nil, 0, err
	}
	fields, err := s.index.Fields()
	if err != nil {
		return 0, nil, 0, err
	}
	diskBytes, _ := dirSize(s.indexPath)
	return docCount, fields, diskBytes, nil
}

// dirSize 递归统计目录占用字节数（路径不存在返回 0）。
func dirSize(path string) (int64, error) {
	var total int64
	err := filepath.WalkDir(path, func(p string, d os.DirEntry, err error) error {
		if err != nil || d == nil || d.IsDir() {
			return nil
		}
		if fi, err := d.Info(); err == nil {
			total += fi.Size()
		}
		return nil
	})
	return total, err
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
