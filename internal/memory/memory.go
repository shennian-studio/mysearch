// Package memory 实现"先查缓存 + 只积累不消亡"的搜索记忆层。
// 用 SQLite FTS5 纯倒排索引（零依赖、零向量），中文按单字切分解决分词问题。
package memory

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"mysearch/internal/search"

	_ "modernc.org/sqlite"
)

// FTSHit 倒排检索候选
type FTSHit struct {
	ID        int64 `json:"id"`
	Confidence int  `json:"confidence"`
	LastHitAt int64 `json:"last_hit_at"`
	HitCount  int   `json:"hit_count"`
}

// Store 记忆层存储（单连接 + mutex 串行）
type Store struct {
	db      *sql.DB
	mu      sync.Mutex
	hasFTS5 bool
}

// Open 打开/创建记忆库
func Open(path string) (*Store, error) {
	if dir := path[:strings.LastIndex(path, "/")+1]; dir != "" {
		// 由调用方保证目录存在；这里仅尝试创建
		_ = ensureDir(dir)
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

func ensureDir(dir string) error {
	if dir == "" || dir == "." {
		return nil
	}
	return mkdirAll(dir)
}

func (s *Store) init() error {
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS memory(
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		semantic_key TEXT NOT NULL UNIQUE,
		query TEXT NOT NULL,
		query_cjk TEXT NOT NULL,
		provider TEXT NOT NULL,
		understanding TEXT NOT NULL,
		raw_payload TEXT NOT NULL,
		confidence INTEGER NOT NULL DEFAULT 0,
		created_at INTEGER NOT NULL,
		last_hit_at INTEGER NOT NULL,
		hit_count INTEGER NOT NULL DEFAULT 0
	)`)
	if err != nil {
		return err
	}
	_, ferr := s.db.Exec(`CREATE VIRTUAL TABLE IF NOT EXISTS memory_fts
		USING fts5(query_cjk, understanding, content='memory', content_rowid='id')`)
	s.hasFTS5 = ferr == nil
	return nil
}

func (s *Store) Close() error { return s.db.Close() }

// SemanticKey 语义指纹：规范化 query + 稳定拼接 extra → sha256。
func SemanticKey(query string, extra map[string]string) string {
	q := normalize(query)
	parts := []string{q}
	if len(extra) > 0 {
		keys := make([]string, 0, len(extra))
		for k := range extra {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			v := extra[k]
			if v != "" {
				parts = append(parts, k+"="+normalize(v))
			}
		}
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "|")))
	return hex.EncodeToString(sum[:])
}

func normalize(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.Join(strings.Fields(s), " ")
	return strings.TrimRight(s, "。！？!?,.，,;；:：")
}

// tokenizeCJK CJK 按单字切分，ASCII 词保持整体并小写。
func tokenizeCJK(s string) string {
	var out []string
	var buf []rune
	flush := func() {
		if len(buf) > 0 {
			out = append(out, strings.ToLower(string(buf)))
			buf = buf[:0]
		}
	}
	for _, r := range s {
		if isCJK(r) {
			flush()
			out = append(out, string(r))
		} else if unicode.IsSpace(r) || unicode.IsPunct(r) {
			flush()
		} else {
			buf = append(buf, r)
		}
	}
	flush()
	return strings.Join(out, " ")
}

func isCJK(r rune) bool {
	return unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) ||
		unicode.Is(unicode.Katakana, r) || unicode.Is(unicode.Hangul, r)
}

// Lookup 精确命中：返回缓存 Outcome 并更新统计。
func (s *Store) Lookup(key string) (*search.Outcome, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var understanding string
	var confidence int
	err := s.db.QueryRow(`SELECT understanding, confidence FROM memory WHERE semantic_key=?`, key).
		Scan(&understanding, &confidence)
	if err != nil {
		return nil, false
	}
	_, _ = s.db.Exec(`UPDATE memory SET hit_count=hit_count+1, last_hit_at=? WHERE semantic_key=?`, now(), key)
	var out search.Outcome
	if err := json.Unmarshal([]byte(understanding), &out); err != nil {
		return nil, false
	}
	out.FromCache = true
	out.Confidence = confidence
	return &out, true
}

// Save 写入/替换记忆并同步 FTS。
func (s *Store) Save(key, query, provider, understanding, rawPayload string, confidence int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var oldID int64
	_ = tx.QueryRow(`SELECT id FROM memory WHERE semantic_key=?`, key).Scan(&oldID)
	if oldID > 0 && s.hasFTS5 {
		_, _ = tx.Exec(`DELETE FROM memory_fts WHERE rowid=?`, oldID)
	}
	ts := now()
	res, err := tx.Exec(`INSERT INTO memory
		(semantic_key, query, query_cjk, provider, understanding, raw_payload, confidence, created_at, last_hit_at, hit_count)
		VALUES(?,?,?,?,?,?,?,?,?,0)
		ON CONFLICT(semantic_key) DO UPDATE SET
		query=excluded.query, query_cjk=excluded.query_cjk, provider=excluded.provider,
		understanding=excluded.understanding, raw_payload=excluded.raw_payload,
		confidence=excluded.confidence, last_hit_at=excluded.last_hit_at`,
		key, query, tokenizeCJK(query), provider, understanding, rawPayload, confidence, ts, ts)
	if err != nil {
		return err
	}
	id, _ := res.LastInsertId()
	if s.hasFTS5 {
		if _, err := tx.Exec(`INSERT INTO memory_fts(rowid, query_cjk, understanding) VALUES(?,?,?)`,
			id, tokenizeCJK(query), understanding); err != nil {
			s.hasFTS5 = false // 降级：FTS 出错不阻断保存
		}
	}
	return tx.Commit()
}

// SearchFTS 倒排检索：按可信度与命中次数排序的候选。
func (s *Store) SearchFTS(query string, limit int) []FTSHit {
	if limit <= 0 {
		limit = 10
	}
	tokens := strings.Fields(tokenizeCJK(query))
	if len(tokens) == 0 {
		return nil
	}
	var rows *sql.Rows
	var err error
	if s.hasFTS5 {
		// 双引号包裹每个 token，用 AND 连接，避免 FTS 语法错误
		qparts := make([]string, 0, len(tokens))
		for _, t := range tokens {
			qparts = append(qparts, `"`+strings.ReplaceAll(t, `"`, `""`)+`"`)
		}
		match := strings.Join(qparts, " AND ")
		rows, err = s.db.Query(`SELECT m.id, m.confidence, m.last_hit_at, m.hit_count
			FROM memory_fts f JOIN memory m ON m.id=f.rowid
			WHERE memory_fts MATCH ? ORDER BY m.confidence DESC, m.hit_count DESC LIMIT ?`, match, limit)
	}
	if !s.hasFTS5 || err != nil {
		// 降级：LIKE 模糊匹配
		like := "%" + strings.Join(tokens, "%") + "%"
		rows, err = s.db.Query(`SELECT id, confidence, last_hit_at, hit_count FROM memory
			WHERE query_cjk LIKE ? ORDER BY confidence DESC, hit_count DESC LIMIT ?`, like, limit)
	}
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []FTSHit
	for rows.Next() {
		var h FTSHit
		if rows.Scan(&h.ID, &h.Confidence, &h.LastHitAt, &h.HitCount) == nil {
			out = append(out, h)
		}
	}
	return out
}

// ByID 读取一条记忆（FTS 命中后取回完整结果）
func (s *Store) ByID(id int64) (*search.Outcome, string, int) {
	var understanding string
	var confidence int
	err := s.db.QueryRow(`SELECT understanding, confidence FROM memory WHERE id=?`, id).
		Scan(&understanding, &confidence)
	if err != nil {
		return nil, "", 0
	}
	var out search.Outcome
	if json.Unmarshal([]byte(understanding), &out) != nil {
		return nil, "", 0
	}
	out.FromCache = true
	out.Confidence = confidence
	return &out, understanding, confidence
}

// Stats 记忆条数
func (s *Store) Stats() (int64, error) {
	var n int64
	err := s.db.QueryRow(`SELECT COUNT(*) FROM memory`).Scan(&n)
	return n, err
}

// Recent 最近 N 条（面板用）
func (s *Store) Recent(limit int) ([]map[string]any, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.db.Query(`SELECT id, query, provider, confidence, created_at, last_hit_at, hit_count
		FROM memory ORDER BY last_hit_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, created, last, hits int64
		var q, p string
		var conf int
		if rows.Scan(&id, &q, &p, &conf, &created, &last, &hits) == nil {
			out = append(out, map[string]any{
				"id": id, "query": q, "provider": p, "confidence": conf,
				"created_at": created, "last_hit_at": last, "hit_count": hits,
			})
		}
	}
	return out, nil
}

func now() int64 { return time.Now().UnixMilli() }

func mkdirAll(dir string) error {
	return os.MkdirAll(dir, 0o755)
}
