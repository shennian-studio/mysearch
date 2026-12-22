package searchlib

import (
	"fmt"
	"strings"
)

// FacetOpts 分布观察的参数。
type FacetOpts struct {
	// 时间范围（UnixMilli，0 = 不限）
	AfterMilli  int64 `json:"after,omitempty"`
	BeforeMilli int64 `json:"before,omitempty"`
	// 每个维度返回多少个桶（按条数降序），默认 20
	Limit int `json:"limit,omitempty"`
	// 只看某个来源导入的数据（可选）
	Provider string `json:"provider,omitempty"`
}

// Bucket 一个取值及它出现的条数。
type Bucket struct {
	Value string `json:"value"`
	Count int64  `json:"count"`
}

// Facet 一个维度上的分布。
//
// 语义说明（重要）：这里只陈述"库里有什么、各有多少"，不带任何好坏判断。
// 同一个 query 出现 148 次，可能是你想留的调研，也可能你觉得该清——
// 引擎不知道，也不猜。它只把事实摆出来，规则由你自己写。
type Facet struct {
	Dimension string   `json:"dimension"` // query / provider / source_type / day
	Buckets   []Bucket `json:"buckets"`
	// Distinct 该维度一共有多少个不同取值（不只是返回的桶）
	Distinct int64 `json:"distinct"`
	// Total 参与统计的条目总数
	Total int64 `json:"total"`
}

// Facets 返回库的基本面貌：各维度的取值分布。
//
// 这是"让数据自己说话"的入口——先看分布，再决定要不要写规则、写什么规则。
func (s *Store) Facets(o FacetOpts) ([]Facet, error) {
	if o.Limit <= 0 {
		o.Limit = 20
	}
	// 公共 WHERE：时间范围 + 可选来源
	var conds []string
	var args []any
	if o.AfterMilli != 0 {
		conds = append(conds, "created_at > ?")
		args = append(args, o.AfterMilli)
	}
	if o.BeforeMilli != 0 {
		conds = append(conds, "created_at < ?")
		args = append(args, o.BeforeMilli)
	}
	if o.Provider != "" {
		conds = append(conds, "cite_provider = ?")
		args = append(args, o.Provider)
	}
	where := ""
	if len(conds) > 0 {
		where = " WHERE " + strings.Join(conds, " AND ")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	var total int64
	if err := s.db.QueryRow("SELECT COUNT(*) FROM search_lib"+where, args...).Scan(&total); err != nil {
		return nil, fmt.Errorf("facets total: %w", err)
	}

	// 维度定义：列名 → 展示名。空值统一归到 "(空)" 便于观察，不隐藏。
	dims := []struct{ col, name string }{
		{"query", "query"},
		{"cite_provider", "provider"},
		{"meta_source_type", "source_type"},
		{"strftime('%Y-%m-%d', created_at/1000, 'unixepoch')", "day"},
	}

	out := make([]Facet, 0, len(dims))
	for _, d := range dims {
		f := Facet{Dimension: d.name, Total: total}
		// 桶：按条数降序
		q := fmt.Sprintf(
			"SELECT COALESCE(NULLIF(%s,''),'(空)') v, COUNT(*) n FROM search_lib%s GROUP BY v ORDER BY n DESC LIMIT ?",
			d.col, where)
		rows, err := s.db.Query(q, append(append([]any{}, args...), o.Limit)...)
		if err != nil {
			return nil, fmt.Errorf("facets %s: %w", d.name, err)
		}
		for rows.Next() {
			var b Bucket
			if err := rows.Scan(&b.Value, &b.Count); err != nil {
				rows.Close()
				return nil, err
			}
			f.Buckets = append(f.Buckets, b)
		}
		rows.Close()

		// 不同取值总数（不受 LIMIT 影响）
		dq := fmt.Sprintf("SELECT COUNT(DISTINCT COALESCE(NULLIF(%s,''),'(空)')) FROM search_lib%s", d.col, where)
		if err := s.db.QueryRow(dq, args...).Scan(&f.Distinct); err != nil {
			return nil, fmt.Errorf("facets %s distinct: %w", d.name, err)
		}
		out = append(out, f)
	}
	return out, nil
}

// Shape 库的整体形状：几条一眼能看出"数据大概长什么样"的客观指标。
// 依旧不含判断，只陈述事实。
type Shape struct {
	Total         int64 `json:"total"`          // 总行数
	DistinctHash  int64 `json:"distinct_hash"`  // 不同内容数
	DistinctURL   int64 `json:"distinct_url"`   // 不同 URL 数
	DistinctQuery int64 `json:"distinct_query"` // 不同查询数
	EmptySnippet  int64 `json:"empty_snippet"`  // 摘要为空的行数
	EmptyTitle    int64 `json:"empty_title"`    // 标题为空的行数
	OldestMilli   int64 `json:"oldest"`         // 最早一条的时间
	NewestMilli   int64 `json:"newest"`         // 最新一条的时间
	// DuplicateRows 存在完全相同内容的行数（同 content_hash 出现多次的合计）
	DuplicateRows int64 `json:"duplicate_rows"`
	// SharedHashGroups 有多个快照共享同一 content_hash 的组数
	SharedHashGroups int64 `json:"shared_hash_groups"`
}

// Shape 汇总库的客观形状指标。
func (s *Store) Shape() (Shape, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var sh Shape
	err := s.db.QueryRow(`SELECT
		COUNT(*),
		COUNT(DISTINCT content_hash),
		COUNT(DISTINCT url),
		COUNT(DISTINCT query),
		COALESCE(SUM(CASE WHEN snippet='' OR snippet IS NULL THEN 1 ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN title='' OR title IS NULL THEN 1 ELSE 0 END),0),
		COALESCE(MIN(created_at),0),
		COALESCE(MAX(created_at),0)
		FROM search_lib`).Scan(
		&sh.Total, &sh.DistinctHash, &sh.DistinctURL, &sh.DistinctQuery,
		&sh.EmptySnippet, &sh.EmptyTitle, &sh.OldestMilli, &sh.NewestMilli)
	if err != nil {
		return sh, fmt.Errorf("shape: %w", err)
	}
	// 重复行数 = 总行数 - 不同内容数（每条内容只算一行的话）
	if sh.Total > sh.DistinctHash {
		sh.DuplicateRows = sh.Total - sh.DistinctHash
	}
	err = s.db.QueryRow(`SELECT COUNT(*) FROM (
		SELECT content_hash FROM search_lib GROUP BY content_hash HAVING COUNT(*)>1
	)`).Scan(&sh.SharedHashGroups)
	if err != nil {
		return sh, fmt.Errorf("shape dup groups: %w", err)
	}
	return sh, nil
}
