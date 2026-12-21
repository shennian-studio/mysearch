package config

// 配置校验：把"配置写错"变成明确的错误提示，而不是运行期静默失效。
//
// 校验分两级：
//   Error —— 必然出问题（端口非法、实例指向不存在的模板、代理池缺失…），启动/保存即拒绝
//   Warn  —— 可能有问题（模板被禁用但默认指向它、moli 源没配 moli_bin…），只提示不阻断

import (
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"sort"
	"strings"
)

// ValidationResult 校验结果
type ValidationResult struct {
	Errors []string `json:"errors"`
	Warns  []string `json:"warns"`
}

// OK 无错误时为 true
func (v ValidationResult) OK() bool { return len(v.Errors) == 0 }

// Summary 汇总成一行（用于日志）
func (v ValidationResult) Summary() string {
	if v.OK() && len(v.Warns) == 0 {
		return "配置校验通过"
	}
	parts := []string{}
	if !v.OK() {
		parts = append(parts, fmt.Sprintf("%d 个错误", len(v.Errors)))
	}
	if len(v.Warns) > 0 {
		parts = append(parts, fmt.Sprintf("%d 个警告", len(v.Warns)))
	}
	return strings.Join(parts, "，")
}

// Validate 校验配置（不修改配置）
func (c *Config) Validate() ValidationResult {
	var res ValidationResult
	addErr := func(format string, a ...any) {
		res.Errors = append(res.Errors, fmt.Sprintf(format, a...))
	}
	addWarn := func(format string, a ...any) {
		res.Warns = append(res.Warns, fmt.Sprintf(format, a...))
	}

	// —— 基础字段 ——
	if c.Port < 0 || c.Port > 65535 {
		addErr("port 非法: %d（应为 1-65535）", c.Port)
	}
	switch c.Strategy {
	case "sticky", "round-robin", "aggregate", "":
	default:
		addErr("strategy 非法: %q（应为 sticky / round-robin / aggregate）", c.Strategy)
	}
	if c.AggregateTimeoutMs < 0 {
		addErr("aggregateTimeoutMs 非法: %d（应为 >=0，0=默认 8000）", c.AggregateTimeoutMs)
	}
	if c.Search.DecayTauDays < 0 {
		addErr("search.decayTauDays 非法: %g（应为 >=0，0=不做时间衰减）", c.Search.DecayTauDays)
	}
	if c.Search.DecayWeight < 0 {
		addErr("search.decayWeight 非法: %g（应为 >=0）", c.Search.DecayWeight)
	}
	// 够数阈值 vs 源数上限：按"生效值"判断（0 表示默认 1），
	// 否则 minResults=5 配默认 maxProviders=1 这种不可能组合会漏过。
	if c.Search.MinResults < 0 || c.Search.MaxProviders < 0 {
		addErr("search.minResults/maxProviders 非法: 均应为 >=0（0=默认 1）")
	} else if effMin(c.Search.MinResults) > effMax(c.Search.MaxProviders) {
		addErr("search.minResults(%d) 不能大于 search.maxProviders(%d)：每次查询问不满源数就够不了数",
			effMin(c.Search.MinResults), effMax(c.Search.MaxProviders))
	}
	cf := c.Search.Confidence
	if cf.Base < 0 || cf.Step8 < 0 || cf.Step4 < 0 || cf.Step2 < 0 || cf.Step1 < 0 ||
		cf.Engine3 < 0 || cf.Engine2 < 0 || cf.Answer < 0 {
		addErr("search.confidence 阈值非法: 全部应为 >=0")
	}
	if cf.Max < 0 || cf.Max > 100 {
		addErr("search.confidence.max 非法: %d（应为 0-100）", cf.Max)
	}
	// —— webfetch 域名代理 ——
	switch c.WebFetch.DefaultMode {
	case "proxy", "direct", "":
	default:
		addErr("webFetch.defaultMode 非法: %q（应为 proxy / direct）", c.WebFetch.DefaultMode)
	}
	if c.WebFetch.Proxy != "" && !strings.HasPrefix(c.WebFetch.Proxy, "http") && !strings.HasPrefix(c.WebFetch.Proxy, "socks5") {
		addWarn("webFetch.proxy 不是标准代理 URL: %q", c.WebFetch.Proxy)
	}
	if c.Bind == "" {
		addWarn("bind 为空，将监听所有网卡")
	}

	// —— 模板 ——
	for name, tpl := range c.Templates {
		if tpl == nil {
			addErr("模板 %q 为空", name)
			continue
		}
		if tpl.Type == "" {
			addErr("模板 %q 缺少 type", name)
		}
		switch tpl.Kind {
		case "scrape", "api", "moli", "":
		default:
			addErr("模板 %q 的 kind 非法: %q（应为 scrape / api / moli）", name, tpl.Kind)
		}
		if tpl.Kind == "moli" && !tpl.NoAuth {
			addWarn("模板 %q 是 moli 源但标记为需要 key（通常不需要）", name)
		}
		if tpl.KeyURL != "" && !strings.HasPrefix(tpl.KeyURL, "http") {
			addWarn("模板 %q 的 keyUrl 不是 URL: %q", name, tpl.KeyURL)
		}
	}

	// —— 实例 ——
	instIDs := map[string]bool{}
	for _, inst := range c.Instances {
		if inst == nil {
			addErr("存在空实例")
			continue
		}
		if inst.ID == "" {
			addErr("实例缺少 id")
			continue
		}
		if instIDs[inst.ID] {
			addErr("实例 id 重复: %q", inst.ID)
		}
		instIDs[inst.ID] = true

		if inst.Template == "" {
			addErr("实例 %q 缺少 template", inst.ID)
		} else if tpl, ok := c.Templates[inst.Template]; !ok {
			addErr("实例 %q 指向不存在的模板 %q", inst.ID, inst.Template)
		} else if tpl != nil && !tpl.Enabled {
			addWarn("实例 %q 的模板 %q 已禁用", inst.ID, inst.Template)
		}

		// 出口
		if inst.ProxyPool != "" {
			pool, ok := c.ProxyPools[inst.ProxyPool]
			if !ok {
				addErr("实例 %q 引用不存在的代理池 %q", inst.ID, inst.ProxyPool)
			} else if pool != nil {
				if pool.ProxyURL == "" {
					addErr("代理池 %q 的 proxyUrl 为空", inst.ProxyPool)
				} else if !strings.HasPrefix(pool.ProxyURL, "http") && !strings.HasPrefix(pool.ProxyURL, "socks5") && !strings.HasPrefix(pool.ProxyURL, "local:") {
					addWarn("代理池 %q 的 proxyUrl 协议异常: %q（应 http/socks5/local:）", inst.ProxyPool, pool.ProxyURL)
				} else if strings.HasPrefix(pool.ProxyURL, "http") {
					if _, err := url.Parse(pool.ProxyURL); err != nil {
						addErr("代理池 %q 的 proxyUrl 不是合法 URL: %v", inst.ProxyPool, err)
					}
				}
			}
		}
		if inst.Proxy != "" && !strings.HasPrefix(inst.Proxy, "http") && !strings.HasPrefix(inst.Proxy, "socks5") {
			addWarn("实例 %q 的 proxy 协议异常: %q", inst.ID, inst.Proxy)
		}

		// IP 协议族：只认 ipv4 / ipv6 / any / 空（空=默认 ipv4）
		fam := strings.ToLower(strings.TrimSpace(inst.IPFamily))
		switch fam {
		case "", "ipv4", "ipv6", "any":
		default:
			addErr("实例 %q 的 ipFamily 非法: %q（应为 ipv4 / ipv6 / any，留空=ipv4）", inst.ID, inst.IPFamily)
		}

		// sourceIP：必须是本机可绑定的合法地址，且与 ipFamily 不矛盾
		if src := strings.TrimSpace(inst.SourceIP); src != "" {
			ip := net.ParseIP(src)
			if ip == nil {
				addErr("实例 %q 的 sourceIP 不是合法 IP: %q", inst.ID, src)
			} else {
				is6 := ip.To4() == nil
				switch fam {
				case "ipv4":
					if is6 {
						addErr("实例 %q 的 ipFamily=ipv4 但 sourceIP 是 IPv6: %q", inst.ID, src)
					}
				case "ipv6":
					if !is6 {
						addErr("实例 %q 的 ipFamily=ipv6 但 sourceIP 是 IPv4: %q", inst.ID, src)
					}
				}
				if ip.IsLoopback() {
					addWarn("实例 %q 的 sourceIP 是回环地址: %q", inst.ID, src)
				}
			}
		}

		// extra 里的出口映射应为 JSON
		if raw, ok := inst.Extra["egress"]; ok && strings.TrimSpace(raw) != "" {
			var m map[string]string
			if err := json.Unmarshal([]byte(raw), &m); err != nil {
				addErr("实例 %q 的 extra.egress 不是合法 JSON: %v", inst.ID, err)
			}
		}
	}

	// —— 默认供应商 ——
	if c.Default != "" {
		if tpl, ok := c.Templates[c.Default]; !ok {
			addErr("default 指向不存在的模板 %q", c.Default)
		} else if tpl != nil && !tpl.Enabled {
			addWarn("default 模板 %q 已禁用", c.Default)
		}
	}

	// —— 代理池 ——
	for name, pool := range c.ProxyPools {
		if pool == nil {
			addErr("代理池 %q 为空", name)
			continue
		}
		if pool.IsActive && pool.ProxyURL == "" {
			addErr("代理池 %q 已启用但 proxyUrl 为空", name)
		}
	}
	// 没有任何启用实例
	enabled := 0
	for _, inst := range c.Instances {
		if inst != nil && inst.Enabled {
			enabled++
		}
	}
	if enabled == 0 {
		addWarn("没有任何启用的实例，搜索会返回 no enabled provider")
	}

	sort.Strings(res.Errors)
	sort.Strings(res.Warns)
	return res
}

// ValidateOrError 校验并在有错误时返回 error（用于启动与保存配置）
func (c *Config) ValidateOrError() error {
	v := c.Validate()
	if v.OK() {
		return nil
	}
	return fmt.Errorf("配置校验失败:\n  - %s", strings.Join(v.Errors, "\n  - "))
}

// Validate 校验检索算法配置块（设置页 POST 路径用，只查 search 块）。
func (s *SearchConfig) Validate() error {
	if s.DecayTauDays < 0 {
		return fmt.Errorf("search.decayTauDays 非法: %g（应为 >=0，0=不做时间衰减）", s.DecayTauDays)
	}
	if s.DecayWeight < 0 {
		return fmt.Errorf("search.decayWeight 非法: %g（应为 >=0）", s.DecayWeight)
	}
	if s.Algorithm == "lua" && strings.TrimSpace(s.AlgorithmScript) == "" {
		return fmt.Errorf("search.algorithm=lua 时须提供 search.algorithmScript（Lua 脚本路径）")
	}
	if s.ProviderTimeoutMs < 0 {
		return fmt.Errorf("search.providerTimeoutMs 非法: %d（应为 >=0，0=默认 20000）", s.ProviderTimeoutMs)
	}
	if s.MaxResults < 0 {
		return fmt.Errorf("search.maxResults 非法: %d（应为 >=1，0=默认 5）", s.MaxResults)
	}
	if s.MaxResultsCap < 0 {
		return fmt.Errorf("search.maxResultsCap 非法: %d（应为 >=1，0=默认 50）", s.MaxResultsCap)
	}
	if s.MaxResults > 0 && s.MaxResultsCap > 0 && s.MaxResults > s.MaxResultsCap {
		return fmt.Errorf("search.maxResults(%d) 不能大于 search.maxResultsCap(%d)", s.MaxResults, s.MaxResultsCap)
	}
	if s.RetryCount < 0 {
		return fmt.Errorf("search.retryCount 非法: %d（应为 >=0，0=默认 1）", s.RetryCount)
	}
	if s.RetrySleepMs < 0 {
		return fmt.Errorf("search.retrySleepMs 非法: %d（应为 >=0，0=默认 500）", s.RetrySleepMs)
	}
	if s.MinResults < 0 {
		return fmt.Errorf("search.minResults 非法: %d（应为 >=0，0=默认 1）", s.MinResults)
	}
	if s.MaxProviders < 0 {
		return fmt.Errorf("search.maxProviders 非法: %d（应为 >=0，0=默认 1）", s.MaxProviders)
	}
	if effMin(s.MinResults) > effMax(s.MaxProviders) {
		return fmt.Errorf("search.minResults(%d) 不能大于 search.maxProviders(%d)：每次查询问不满源数就够不了数", effMin(s.MinResults), effMax(s.MaxProviders))
	}
	cf := s.Confidence
	if cf.Base < 0 || cf.Step8 < 0 || cf.Step4 < 0 || cf.Step2 < 0 || cf.Step1 < 0 ||
		cf.Engine3 < 0 || cf.Engine2 < 0 || cf.Answer < 0 {
		return fmt.Errorf("search.confidence 阈值非法: 全部应为 >=0")
	}
	if cf.Max < 0 || cf.Max > 100 {
		return fmt.Errorf("search.confidence.max 非法: %d（应为 0-100）", cf.Max)
	}
	switch s.CooldownStrategy {
	case "", strategyFixed, strategyLinear, strategyExponential:
	default:
		return fmt.Errorf("search.cooldownStrategy 非法: %q（应为 fixed|linear|exponential 或空=linear）", s.CooldownStrategy)
	}
	if s.CooldownMaxMs < 0 {
		return fmt.Errorf("search.cooldownMaxMs 非法: %d（应为 >=0，0=默认 1800000）", s.CooldownMaxMs)
	}
	if s.CaptchaCooldownMs < 0 {
		return fmt.Errorf("search.captchaCooldownMs 非法: %d（应为 >=0，0=默认 3600000）", s.CaptchaCooldownMs)
	}
	return nil
}

// 冷却退避策略常量（与 gateway 保持一致，供校验/默认值复用）。
const (
	strategyFixed       = "fixed"
	strategyLinear      = "linear"
	strategyExponential = "exponential"
)

// effMin 够数阈值的生效值：<=0 视作默认 1（至少拿到 1 条才算搜到）。
func effMin(v int) int {
	if v <= 0 {
		return 1
	}
	return v
}

// effMax 单次查询源数上限的生效值：<=0 视作默认 1（只问一个源，最省额度）。
func effMax(v int) int {
	if v <= 0 {
		return 1
	}
	return v
}
