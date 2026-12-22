package searchlib

import (
	"encoding/json"
	"fmt"
)

// Rule 一条使用者自定义的维护规则。
//
// 设计原则（重要）：引擎不内置任何"什么算该清理"的判断。
// 同一份数据，有人想清、有人想留，都对——引擎只负责
//  1. 把规则原样存下来（名字 + 过滤条件 + 备注）
//  2. 执行前告诉你会命中多少条、长什么样
//  3. 你点了确认才动手
//
// 没有任何一条规则是预置的。规则全部由使用者自己写。
type Rule struct {
	ID        int64       `json:"id"`
	Name      string      `json:"name"`
	Filter    PurgeFilter `json:"filter"`
	Enabled   bool        `json:"enabled"`
	Note      string      `json:"note"`
	CreatedAt int64       `json:"created_at"`
	UpdatedAt int64       `json:"updated_at"`
}

// RulePreview 一条规则的预演结果：会命中多少、长什么样。
// 注意它永远不删除，只是"如果执行会怎样"。
type RulePreview struct {
	Rule
	Matched int64    `json:"matched"`
	Sample  []string `json:"sample,omitempty"`
	Error   string   `json:"error,omitempty"`
}

// ListRules 列出全部规则（按创建时间倒序，最近写的在前）。
func (s *Store) ListRules() ([]Rule, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`SELECT id,name,filter_json,enabled,note,created_at,updated_at FROM lib_rule ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Rule{}
	for rows.Next() {
		var r Rule
		var fj string
		var en int
		if err := rows.Scan(&r.ID, &r.Name, &fj, &en, &r.Note, &r.CreatedAt, &r.UpdatedAt); err != nil {
			return nil, err
		}
		r.Enabled = en != 0
		if err := json.Unmarshal([]byte(fj), &r.Filter); err != nil {
			// 存进去的 JSON 读不回来 = 规则内容已损坏；跳过而不是炸整个列表
			continue
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// SaveRule 新建或按名字覆盖一条规则。
//
// 为什么按名字覆盖而不是只让新建：人写规则会反复调（比如把 title_like 改宽改窄），
// 同名覆盖比"删了再建"顺手，也保留了"这条规则我改过几轮"的语义（updated_at）。
func (s *Store) SaveRule(r Rule) (Rule, error) {
	if r.Name == "" {
		return r, fmt.Errorf("rule name required")
	}
	if r.Filter.Empty() {
		return r, fmt.Errorf("rule filter empty: 规则必须带至少一个过滤条件（引擎不做无差别清理）")
	}
	b, err := json.Marshal(r.Filter)
	if err != nil {
		return r, fmt.Errorf("encode filter: %w", err)
	}
	now := NowMilli()
	en := 0
	if r.Enabled {
		en = 1
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	// 同名则更新，否则插入。用 ON CONFLICT 而不是先查再写，避免两次 IO 之间被插队。
	_, err = s.db.Exec(`INSERT INTO lib_rule(name,filter_json,enabled,note,created_at,updated_at)
		VALUES(?,?,?,?,?,?)
		ON CONFLICT(name) DO UPDATE SET
			filter_json=excluded.filter_json,
			enabled=excluded.enabled,
			note=excluded.note,
			updated_at=excluded.updated_at`,
		r.Name, string(b), en, r.Note, now, now)
	if err != nil {
		return r, fmt.Errorf("save rule: %w", err)
	}
	// 回读拿真实 id 与时间戳（created_at 对已存在的规则不变）
	var out Rule
	var fj string
	var enOut int
	err = s.db.QueryRow(`SELECT id,name,filter_json,enabled,note,created_at,updated_at FROM lib_rule WHERE name=?`, r.Name).
		Scan(&out.ID, &out.Name, &fj, &enOut, &out.Note, &out.CreatedAt, &out.UpdatedAt)
	if err != nil {
		return r, fmt.Errorf("read back rule: %w", err)
	}
	out.Enabled = enOut != 0
	_ = json.Unmarshal([]byte(fj), &out.Filter)
	return out, nil
}

// DeleteRule 按名字删除一条规则。只删规则，不动任何数据。
func (s *Store) DeleteRule(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	res, err := s.db.Exec(`DELETE FROM lib_rule WHERE name=?`, name)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("rule not found: %s", name)
	}
	return nil
}

// SetRuleEnabled 开关一条规则。停用的规则不参与批量预演。
func (s *Store) SetRuleEnabled(name string, enabled bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	en := 0
	if enabled {
		en = 1
	}
	res, err := s.db.Exec(`UPDATE lib_rule SET enabled=?, updated_at=? WHERE name=?`, en, NowMilli(), name)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("rule not found: %s", name)
	}
	return nil
}

// PreviewRules 预演全部规则：每条会命中多少、样本长什么样。绝不删除。
//
// onlyEnabled=true 时只预演启用中的规则（日常巡检用）；
// false 则把停用的也预演出来（调规则时看效果用）。
func (s *Store) PreviewRules(onlyEnabled bool) ([]RulePreview, error) {
	rules, err := s.ListRules()
	if err != nil {
		return nil, err
	}
	out := make([]RulePreview, 0, len(rules))
	for _, r := range rules {
		if onlyEnabled && !r.Enabled {
			continue
		}
		p := RulePreview{Rule: r}
		if r.Filter.Empty() {
			p.Error = "filter empty"
			out = append(out, p)
			continue
		}
		where, args := r.Filter.where()
		s.mu.Lock()
		err := s.db.QueryRow("SELECT COUNT(*) FROM search_lib WHERE "+where, args...).Scan(&p.Matched)
		if err != nil {
			s.mu.Unlock()
			p.Error = err.Error()
			out = append(out, p)
			continue
		}
		p.Sample = s.sampleTitles(where, args, 5)
		s.mu.Unlock()
		out = append(out, p)
	}
	return out, nil
}

// ApplyRule 执行一条规则：真正按它的过滤条件删除。
//
// 这是唯一会把规则变成删除动作的入口，且必须由人显式调用（HTTP/CLI），
// 没有任何自动触发路径。dryRun 走的是同一个 Purge，只是不落删除。
func (s *Store) ApplyRule(name string, dryRun bool) (PurgeResult, error) {
	s.mu.Lock()
	var fj string
	err := s.db.QueryRow(`SELECT filter_json FROM lib_rule WHERE name=?`, name).Scan(&fj)
	s.mu.Unlock()
	if err != nil {
		return PurgeResult{}, fmt.Errorf("rule not found: %s", name)
	}
	var f PurgeFilter
	if err := json.Unmarshal([]byte(fj), &f); err != nil {
		return PurgeResult{}, fmt.Errorf("rule %s 的条件已损坏: %w", name, err)
	}
	return s.Purge(f, dryRun)
}
