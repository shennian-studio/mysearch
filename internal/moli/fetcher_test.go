package moli

import "testing"

// TestShouldUseCDP 验证 CDP/CLI 通道选择（纯配置驱动，无自动判断）。
func TestShouldUseCDP(t *testing.T) {
	cases := []struct {
		name       string
		globalMode string
		mode       string // Opts.Mode（实例级 extra.moli_mode 覆盖，""=跟全局）
		wantCDP    bool
	}{
		{"全局cdp+不覆盖→CDP", "cdp", "", true},
		{"全局cdp+实例cli→CLI(代理源显式配)", "cdp", "cli", false},
		{"全局cdp+实例cdp→CDP", "cdp", "cdp", true},
		{"全局cli+不覆盖→CLI", "cli", "", false},
		{"全局cli+实例cdp→CDP", "cli", "cdp", true},
		{"全局空+不覆盖→CLI", "", "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := shouldUseCDP(c.globalMode, c.mode)
			if got != c.wantCDP {
				t.Errorf("shouldUseCDP(%q,%q) = %v, want %v", c.globalMode, c.mode, got, c.wantCDP)
			}
		})
	}
}

// TestModeFromExtra 验证实例级 moli_mode 读取（细颗粒度按实例配）。
func TestModeFromExtra(t *testing.T) {
	cases := []struct {
		name  string
		extra map[string]string
		want  string
	}{
		{"空extra→跟全局", nil, ""},
		{"cli→cli", map[string]string{"moli_mode": "cli"}, "cli"},
		{"cdp→cdp", map[string]string{"moli_mode": "cdp"}, "cdp"},
		{"带空格→规范化", map[string]string{"moli_mode": " cli "}, "cli"},
		{"非法→跟全局", map[string]string{"moli_mode": "auto"}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := ModeFromExtra(c.extra); got != c.want {
				t.Errorf("ModeFromExtra(%v) = %q, want %q", c.extra, got, c.want)
			}
		})
	}
}
