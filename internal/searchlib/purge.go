package searchlib

import (
	"fmt"
	"os"
	"strings"
)

// PurgeFilter 搜索库批量清理条件。
//
// 语义：所有已设置字段按 AND 组合；未设置（零值）字段不参与过滤。
// 全零值 = 拒绝执行，防止一个空条件把整库清空（这是本模块唯一的破坏性入口，
// 宁可报错也不做“无差别清库”这种默认）。
//
// 时间字段是 UnixMilli（与 created_at 同单位），便于前端直接传 Date.getTime()。
type PurgeFilter struct {
	Query       string `json:"query,omitempty"`       // 精确匹配 query 列（来源查询）
	Provider    string `json:"provider,omitempty"`    // 精确匹配 cite_provider（导入来源）
	SourceType  string `json:"source_type,omitempty"` // 精确匹配 meta_source_type
	URLPrefix   string `json:"url_prefix,omitempty"`  // URL 前缀匹配
	TitleLike   string `json:"title_like,omitempty"`  // 标题子串匹配
	BeforeMilli int64  `json:"before,omitempty"`      // created_at < before
	AfterMilli  int64  `json:"after,omitempty"`       // created_at > after
}

// Empty 是否没有任何条件（用于拒绝无差别清库）。
func (f PurgeFilter) Empty() bool {
	return f.Query == "" && f.Provider == "" && f.SourceType == "" &&
		f.URLPrefix == "" && f.TitleLike == "" && f.BeforeMilli == 0 && f.AfterMilli == 0
}

// String 供日志/回显：人可读地描述这次清理命中的条件。
func (f PurgeFilter) String() string {
	var parts []string
	if f.Query != "" {
		parts = append(parts, "query="+f.Query)
	}
	if f.Provider != "" {
		parts = append(parts, "provider="+f.Provider)
	}
	if f.SourceType != "" {
		parts = append(parts, "source_type="+f.SourceType)
	}
	if f.URLPrefix != "" {
		parts = append(parts, "url_prefix="+f.URLPrefix)
	}
	if f.TitleLike != "" {
		parts = append(parts, "title_like="+f.TitleLike)
	}
	if f.BeforeMilli != 0 {
		parts = append(parts, fmt.Sprintf("before=%d", f.BeforeMilli))
	}
	if f.AfterMilli != 0 {
		parts = append(parts, fmt.Sprintf("after=%d", f.AfterMilli))
	}
	if len(parts) == 0 {
		return "(empty)"
	}
	return strings.Join(parts, " ")
}

// where 生成 SQL 条件与参数。调用方须先确认 !Empty()。
func (f PurgeFilter) where() (string, []any) {
	var conds []string
	var args []any
	if f.Query != "" {
		conds = append(conds, "query = ?")
		args = append(args, f.Query)
	}
	if f.Provider != "" {
		conds = append(conds, "cite_provider = ?")
		args = append(args, f.Provider)
	}
	if f.SourceType != "" {
		conds = append(conds, "meta_source_type = ?")
		args = append(args, f.SourceType)
	}
	if f.URLPrefix != "" {
		conds = append(conds, "url LIKE ?")
		args = append(args, f.URLPrefix+"%")
	}
	if f.TitleLike != "" {
		conds = append(conds, "title LIKE ?")
		args = append(args, "%"+f.TitleLike+"%")
	}
	if f.BeforeMilli != 0 {
		conds = append(conds, "created_at < ?")
		args = append(args, f.BeforeMilli)
	}
	if f.AfterMilli != 0 {
		conds = append(conds, "created_at > ?")
		args = append(args, f.AfterMilli)
	}
	return strings.Join(conds, " AND "), args
}

// PurgeResult 批量清理结果。DryRun 为 true 时 Matched 有值、Deleted 恒为 0。
type PurgeResult struct {
	Matched int64    `json:"matched"`          // 命中行数
	Deleted int64    `json:"deleted"`          // 实际删除行数（dry-run 为 0）
	Kept    int64    `json:"kept"`             // 索引保留数：仍有其它行共享该 hash，故索引不删
	DryRun  bool     `json:"dry_run"`          // 是否仅预览
	Sample  []string `json:"sample,omitempty"` // 命中样本（title），最多 10 条
	Filter  string   `json:"filter,omitempty"` // 回显实际使用的条件
}

// sampleTitles 取命中样本标题，便于在预览里肉眼确认删的是不是垃圾数据。
func (s *Store) sampleTitles(where string, args []any, limit int) []string {
	rows, err := s.db.Query(
		"SELECT title FROM search_lib WHERE "+where+" ORDER BY created_at DESC LIMIT ?",
		append(args, limit)...)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err == nil {
			out = append(out, t)
		}
	}
	return out
}

// Purge 按条件批量清理搜索库。
//
// dryRun=true 只统计命中数并返回样本，不动任何数据；dryRun=false 才真正删除。
// 索引一致性：先记录受影响的 content_hash 集合，删完 SQL 行后逐个复核——
//   - 该 hash 在库里已无任何行 → 从 bleve 删除对应文档
//   - 该 hash 仍有行 → 索引文档保持原样（无需重建：content_hash 由标题+URL+摘要
//     共同决定，同 hash 必然同内容，bleve 里的文档依然正确）
//
// 之所以不能简单地“按 hash 删 bleve”：content_hash 在表中不唯一（同一内容的
// 多条快照共享 hash），只删部分行时索引文档必须保留。
func (s *Store) Purge(f PurgeFilter, dryRun bool) (PurgeResult, error) {
	if f.Empty() {
		return PurgeResult{}, fmt.Errorf("purge filter empty: 拒绝无条件清库，请至少指定一个条件")
	}
	where, args := f.where()
	res := PurgeResult{DryRun: dryRun, Filter: f.String()}

	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.db.QueryRow("SELECT COUNT(*) FROM search_lib WHERE "+where, args...).Scan(&res.Matched); err != nil {
		return res, fmt.Errorf("purge count: %w", err)
	}
	res.Sample = s.sampleTitles(where, args, 10)
	if dryRun || res.Matched == 0 {
		return res, nil
	}

	// 1) 记录受影响 hash（删之前查，删后查不到了）
	hashes, err := s.queryHashes("SELECT DISTINCT content_hash FROM search_lib WHERE "+where, args...)
	if err != nil {
		return res, fmt.Errorf("purge collect hashes: %w", err)
	}
	// 1.5) 词频扣减量也得在删之前统计
	delta, derr := s.tokenDelta(where, args...)

	// 2) 删除 SQLite 行
	del, err := s.db.Exec("DELETE FROM search_lib WHERE "+where, args...)
	if err != nil {
		return res, fmt.Errorf("purge delete: %w", err)
	}
	res.Deleted, _ = del.RowsAffected()

	// 3) 索引清理：仅当该 hash 在库中已无任何行时才删索引文档
	if s.index != nil {
		for _, h := range hashes {
			var exists string
			err := s.db.QueryRow(`SELECT content_hash FROM search_lib WHERE content_hash=? LIMIT 1`, h).Scan(&exists)
			if err != nil {
				if derr := s.index.Delete(h); derr != nil {
					fmt.Printf("searchlib: purge delete bleve %s failed: %v\n", shortHash(h), derr)
				}
				continue
			}
			res.Kept++
		}
	}
	if derr == nil {
		s.applyDFDelta(delta) // 增量扣减词频，不整表重算
	} else {
		s.markDFDirty() // 扣减统计失败才退回全量
	}
	return res, nil
}

// queryHashes 执行返回单列 content_hash 的查询。
func (s *Store) queryHashes(q string, args ...any) ([]string, error) {
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var h string
		if err := rows.Scan(&h); err == nil {
			out = append(out, h)
		}
	}
	return out, rows.Err()
}

// DedupPreview 预览全库精确去重会删除多少行（不删任何数据）。
func (s *Store) DedupPreview() (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var n int64
	err := s.db.QueryRow(`SELECT COUNT(*) FROM search_lib WHERE ` + dedupKeepSQL).Scan(&n)
	return n, err
}

// Vacuum 回收已删除数据占用的空间，返回操作前后的库文件字节数。
// 不改变任何内容，只压缩文件（SQLite 删行不会自动缩文件）。
func (s *Store) Vacuum() (before int64, after int64, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	before = s.fileSize()
	if _, err = s.db.Exec("VACUUM"); err != nil {
		return before, before, fmt.Errorf("vacuum: %w", err)
	}
	after = s.fileSize()
	return before, after, nil
}

// fileSize 当前库文件字节数（取不到返回 0）。
func (s *Store) fileSize() int64 {
	if s.dbPath == "" {
		return 0
	}
	fi, err := os.Stat(s.dbPath)
	if err != nil {
		return 0
	}
	return fi.Size()
}
