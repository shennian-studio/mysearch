package config

import "encoding/json"

// 配置反序列化的缺省规范（单一入口，避免各字段散落着 if=="" 判断）：
//
//	布尔字段在配置里缺失 → 采用该字段的合理默认（多为 true = "配了就是要用"）
//	布尔字段显式写了 false → 尊重用户意图（主动禁用）
//
// 为什么需要：Go 的 bool 零值是 false，JSON 里缺键与显式 false 反序列化后无法区分。
// 老配置/手写配置常常漏写 enabled —— 结果模板被静默禁用，
// 用户以为配好了源，实际一直没生效（"国外源好像没做"的真身）。
//
// 覆盖：Template.Enabled（默认 true）、Instance.Enabled（默认 true）、
// ProxyPool.IsActive（默认 true）、Template.NoAuth/OptionalKey（默认 false）。

// templateWire 模板的 JSON 形态（alias 避免递归调用 UnmarshalJSON）
type templateWire struct {
	*templateAlias
	Enabled *bool `json:"enabled"`
}

type templateAlias Template

// UnmarshalJSON 模板反序列化：enabled 缺失 → true。
func (t *Template) UnmarshalJSON(b []byte) error {
	w := templateWire{templateAlias: (*templateAlias)(t)}
	if err := json.Unmarshal(b, &w); err != nil {
		return err
	}
	if w.Enabled != nil {
		t.Enabled = *w.Enabled
	} else {
		t.Enabled = true
	}
	return nil
}

// instanceWire 实例的 JSON 形态
type instanceWire struct {
	*instanceAlias
	Enabled *bool `json:"enabled"`
}

type instanceAlias Instance

// UnmarshalJSON 实例反序列化：enabled 缺失 → true。
func (i *Instance) UnmarshalJSON(b []byte) error {
	w := instanceWire{instanceAlias: (*instanceAlias)(i)}
	if err := json.Unmarshal(b, &w); err != nil {
		return err
	}
	if w.Enabled != nil {
		i.Enabled = *w.Enabled
	} else {
		i.Enabled = true
	}
	return nil
}

// proxyPoolWire 代理池的 JSON 形态
type proxyPoolWire struct {
	*proxyPoolAlias
	IsActive *bool `json:"isActive"`
}

type proxyPoolAlias ProxyPool

// UnmarshalJSON 代理池反序列化：isActive 缺失 → true（池默认启用）。
func (p *ProxyPool) UnmarshalJSON(b []byte) error {
	w := proxyPoolWire{proxyPoolAlias: (*proxyPoolAlias)(p)}
	if err := json.Unmarshal(b, &w); err != nil {
		return err
	}
	if w.IsActive != nil {
		p.IsActive = *w.IsActive
	} else {
		p.IsActive = true
	}
	return nil
}
