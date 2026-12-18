package config

// SearchConfig.Validate 各非法分支补测。

import (
	"strings"
	"testing"
)

func TestSearchValidateAllBranches(t *testing.T) {
	cases := []struct {
		name string
		mut  func(*SearchConfig)
		want string // 期望错误子串
	}{
		{"decayTau 负", func(s *SearchConfig) { s.DecayTauDays = -1 }, "decayTauDays"},
		{"decayWeight 负", func(s *SearchConfig) { s.DecayWeight = -1 }, "decayWeight"},
		{"lua 无脚本", func(s *SearchConfig) { s.Algorithm = "lua"; s.AlgorithmScript = "" }, "algorithmScript"},
		{"timeout 负", func(s *SearchConfig) { s.ProviderTimeoutMs = -1 }, "providerTimeoutMs"},
		{"maxResults 负", func(s *SearchConfig) { s.MaxResults = -1 }, "maxResults"},
		{"maxCap 负", func(s *SearchConfig) { s.MaxResultsCap = -1 }, "maxResultsCap"},
		{"max>cap", func(s *SearchConfig) { s.MaxResults = 10; s.MaxResultsCap = 5 }, "不能大于"},
		{"retryCount 负", func(s *SearchConfig) { s.RetryCount = -1 }, "retryCount"},
		{"retrySleep 负", func(s *SearchConfig) { s.RetrySleepMs = -1 }, "retrySleepMs"},
		{"confidence 负", func(s *SearchConfig) { s.Confidence.Base = -1 }, "confidence"},
		{"confidence max 大", func(s *SearchConfig) { s.Confidence.Max = 101 }, "confidence.max"},
		{"cooldown 非法策略", func(s *SearchConfig) { s.CooldownStrategy = "bogus" }, "cooldownStrategy"},
		{"cooldownMax 负", func(s *SearchConfig) { s.CooldownMaxMs = -1 }, "cooldownMaxMs"},
		{"captcha 负", func(s *SearchConfig) { s.CaptchaCooldownMs = -1 }, "captchaCooldownMs"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := DefaultConfig().Search
			c.mut(&s)
			err := s.Validate()
			if err == nil {
				t.Fatalf("期望报错（%s），实际 nil", c.want)
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("错误 %q 应含 %q", err.Error(), c.want)
			}
		})
	}
	// 合法默认 → nil
	if err := DefaultConfig().Search.Validate(); err != nil {
		t.Errorf("默认应合法: %v", err)
	}
}
