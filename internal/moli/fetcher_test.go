package moli

import "testing"

// TestShouldUseCDP 验证 CDP/CLI 分流（"走国内直连 / 走代理"分实例）。
func TestShouldUseCDP(t *testing.T) {
	cases := []struct {
		name       string
		globalMode string
		mode       string // Opts.Mode 强制覆盖（""=不覆盖）
		proxy      string // Opts.Proxy（非空=走代理）
		wantUseCDP bool
	}{
		{"cdp全局+直连→CDP", "cdp", "", "", true},
		{"cdp全局+代理→CLI(关键:分实例)", "cdp", "", "http://192.168.31.213:10007", false},
		{"cli全局→CLI", "cli", "", "", false},
		{"cli全局+代理→CLI", "cli", "", "http://127.0.0.1:10090", false},
		{"mode=cdp强制→CDP", "cli", "cdp", "", true},
		{"mode=cli强制→CLI", "cdp", "cli", "", false},
		{"mode=cli强制+代理→CLI", "cdp", "cli", "http://x", false},
		{"空全局+直连→CLI", "", "", "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := shouldUseCDP(c.globalMode, c.mode, c.proxy)
			if got != c.wantUseCDP {
				t.Errorf("shouldUseCDP(%q,%q,%q) = %v, want %v", c.globalMode, c.mode, c.proxy, got, c.wantUseCDP)
			}
		})
	}
}
