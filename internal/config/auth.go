package config

import (
	"crypto/subtle"
	"os"
	"strings"
)

// TokenEnv 环境变量名：逗号分隔的多个有效令牌，优先于配置文件（避免明文落盘）。
const TokenEnv = "MYSEARCH_TOKEN"

// AuthTokens 返回当前生效的全部有效令牌（已去重、去空白）。
// 优先级：环境变量 MYSEARCH_TOKEN > 配置 token + tokens。
func (c *Config) AuthTokens() []string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.authTokensLocked()
}

func (c *Config) authTokensLocked() []string {
	var out []string
	seen := map[string]bool{}
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			return
		}
		seen[s] = true
		out = append(out, s)
	}
	// 环境变量优先
	for _, t := range strings.Split(os.Getenv(TokenEnv), ",") {
		add(t)
	}
	if len(out) == 0 {
		add(c.Token)
		for _, t := range c.Tokens {
			add(t)
		}
	}
	return out
}

// AuthEnabled 是否有令牌校验（无令牌 = 不校验）。
func (c *Config) AuthEnabled() bool {
	return len(c.AuthTokens()) > 0
}

// TokenValid 校验请求携带的令牌是否有效（常量时间比较，防时序侧信道）。
func (c *Config) TokenValid(candidate string) bool {
	candidate = strings.TrimSpace(candidate)
	if candidate == "" {
		return false
	}
	tokens := c.AuthTokens()
	if len(tokens) == 0 {
		return false
	}
	ok := false
	for _, t := range tokens {
		// 全量比较所有 token，避免"早退"泄露哪个 token 匹配/长度不同
		if subtle.ConstantTimeCompare([]byte(candidate), []byte(t)) == 1 {
			ok = true
		}
	}
	return ok
}

// EffectiveBind 返回实际监听地址：配置了令牌时，无论配置写什么都只听回环地址，
// 除非显式设置 allowUnauthenticated（表示前置代理已负责认证）。
// 目的：token 存在却把服务挂到 0.0.0.0 = 认证形同虚设（局域网任意主机可打）。
func (c *Config) EffectiveBind() (bind string, downgraded bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	bind = c.Bind
	if bind == "" {
		bind = "127.0.0.1"
	}
	if c.AllowUnauthenticated {
		return bind, false
	}
	if len(c.authTokensLocked()) > 0 && isWildcardBind(bind) {
		return "127.0.0.1", true
	}
	return bind, false
}

// isWildcardBind 判断是否监听所有网卡。
func isWildcardBind(bind string) bool {
	switch strings.TrimSpace(bind) {
	case "", "0.0.0.0", "::", "[::]", "*":
		return true
	}
	return false
}
