package config

// 鉴权配置层测试：令牌解析、环境变量优先级、轮换多令牌、fail-safe 绑定。

import "testing"

func TestAuthTokensFromTokenField(t *testing.T) {
	c := &Config{Token: " single "}
	got := c.AuthTokens()
	if len(got) != 1 || got[0] != "single" {
		t.Errorf("AuthTokens = %v, want [single]", got)
	}
	if !c.AuthEnabled() {
		t.Error("AuthEnabled 应为 true")
	}
}

func TestAuthTokensFromList(t *testing.T) {
	c := &Config{Tokens: []string{"a", "b", "a", "  ", "c"}}
	got := c.AuthTokens()
	if len(got) != 3 {
		t.Errorf("AuthTokens = %v, want 3 个（去重去空白）", got)
	}
}

func TestAuthTokensEnvOverridesFile(t *testing.T) {
	t.Setenv(TokenEnv, "env1,env2")
	c := &Config{Token: "file-token", Tokens: []string{"file2"}}
	got := c.AuthTokens()
	if len(got) != 2 || got[0] != "env1" || got[1] != "env2" {
		t.Errorf("AuthTokens = %v, want [env1 env2]（环境变量优先）", got)
	}
}

func TestAuthTokensEmpty(t *testing.T) {
	c := &Config{}
	if len(c.AuthTokens()) != 0 {
		t.Errorf("AuthTokens = %v, want 空", c.AuthTokens())
	}
	if c.AuthEnabled() {
		t.Error("无令牌时 AuthEnabled 应为 false")
	}
}

func TestTokenValid(t *testing.T) {
	c := &Config{Tokens: []string{"alpha", "beta"}}
	if !c.TokenValid("alpha") || !c.TokenValid("beta") {
		t.Error("有效令牌应通过")
	}
	if c.TokenValid("gamma") || c.TokenValid("") {
		t.Error("无效令牌应拒绝")
	}
	// 前后空白容忍（复制粘贴常见）
	if !c.TokenValid(" alpha ") {
		t.Error("前后空白应被容忍")
	}
	// 无令牌配置时一律无效（此时中间件根本不校验）
	c2 := &Config{}
	if c2.TokenValid("anything") {
		t.Error("未配置令牌时 TokenValid 应为 false")
	}
}

func TestEffectiveBindVariants(t *testing.T) {
	cases := []struct {
		name     string
		cfg      Config
		wantBind string
		wantDown bool
	}{
		{"无token保持绑定", Config{Bind: "0.0.0.0"}, "0.0.0.0", false},
		{"有token收回回环", Config{Bind: "0.0.0.0", Token: "x"}, "127.0.0.1", true},
		{"有token且已是回环", Config{Bind: "127.0.0.1", Token: "x"}, "127.0.0.1", false},
		{"有token显式允许", Config{Bind: "0.0.0.0", Token: "x", AllowUnauthenticated: true}, "0.0.0.0", false},
		{"空绑定按默认处理", Config{Bind: "", Token: "x"}, "127.0.0.1", false},
		{"IPv6通配", Config{Bind: "::", Token: "x"}, "127.0.0.1", true},
	}
	for _, c := range cases {
		cfg := c.cfg
		bind, down := cfg.EffectiveBind()
		if bind != c.wantBind || down != c.wantDown {
			t.Errorf("%s: EffectiveBind = (%s,%v), want (%s,%v)", c.name, bind, down, c.wantBind, c.wantDown)
		}
	}
}
