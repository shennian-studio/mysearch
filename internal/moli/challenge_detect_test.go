package moli

// 挑战页检测与 URL 工具测试（纯逻辑，无需浏览器）。

import "testing"

func TestDetectChallengeMetaRefresh(t *testing.T) {
	html := `<html><head><meta http-equiv="refresh" content="3; url=/pass-challenge?x=1"></head><body></body></html>`
	ci := DetectChallenge(html, "https://example.com/protected")
	if ci.Kind != "metarefresh" {
		t.Errorf("Kind = %q, want metarefresh", ci.Kind)
	}
	if ci.WaitSec != 3 {
		t.Errorf("WaitSec = %d, want 3", ci.WaitSec)
	}
	if ci.Refresh != "https://example.com/pass-challenge?x=1" {
		t.Errorf("Refresh = %q（应为绝对化后的 URL）", ci.Refresh)
	}
}

func TestDetectChallengeMetaRefreshNoSeconds(t *testing.T) {
	html := `<meta http-equiv="refresh" content="url=/next">`
	ci := DetectChallenge(html, "https://example.com/")
	if ci.Kind != "metarefresh" {
		t.Errorf("Kind = %q", ci.Kind)
	}
	if ci.WaitSec != 1 {
		t.Errorf("无秒数时应默认 1，实际 %d", ci.WaitSec)
	}
}

func TestDetectChallengePoW(t *testing.T) {
	html := `<html><body>Working on the proof of work... hashes checked: 12</body></html>`
	ci := DetectChallenge(html, "https://example.com/")
	if ci.Kind != "pow" {
		t.Errorf("Kind = %q, want pow", ci.Kind)
	}
}

func TestDetectChallengeCaptcha(t *testing.T) {
	for _, html := range []string{
		`<html>please complete the captcha</html>`,
		`<html>Just a moment...</html>`,
	} {
		ci := DetectChallenge(html, "https://example.com/")
		if ci.Kind != "captcha" {
			t.Errorf("Kind = %q, want captcha（html=%q）", ci.Kind, html)
		}
	}
}

func TestDetectChallengeNone(t *testing.T) {
	ci := DetectChallenge(`<html><body>正常页面内容</body></html>`, "https://example.com/")
	if ci.Kind != "none" {
		t.Errorf("Kind = %q, want none", ci.Kind)
	}
}

func TestDetectChallengeMetaRefreshTakesPrecedence(t *testing.T) {
	// 同时有 metarefresh 与 captcha 文案 → metarefresh 优先（纯 HTTP 可解）
	html := `<meta http-equiv="refresh" content="1; url=/x"><body>captcha please</body>`
	ci := DetectChallenge(html, "https://example.com/")
	if ci.Kind != "metarefresh" {
		t.Errorf("Kind = %q, want metarefresh", ci.Kind)
	}
}

func TestHostOf(t *testing.T) {
	if got := HostOf("https://example.com/path?x=1"); got != "example.com" {
		t.Errorf("HostOf = %q", got)
	}
	if got := HostOf("https://example.com:8443/x"); got != "example.com:8443" {
		t.Errorf("HostOf（含端口）= %q", got)
	}
	// 非法 URL → 原样返回
	if got := HostOf("://bad"); got != "://bad" {
		t.Errorf("非法 URL 应原样返回，实际 %q", got)
	}
}

func TestResolveURL(t *testing.T) {
	cases := []struct{ base, ref, want string }{
		{"https://example.com/a/b", "/c", "https://example.com/c"},
		{"https://example.com/a/b", "c", "https://example.com/a/c"},
		{"https://example.com/a/b", "https://other.com/x", "https://other.com/x"},
		{"https://example.com/a/b", "", ""}, // 空引用返回空
	}
	for _, c := range cases {
		if got := ResolveURL(c.base, c.ref); got != c.want {
			t.Errorf("ResolveURL(%q,%q) = %q, want %q", c.base, c.ref, got, c.want)
		}
	}
}

func TestDetectChallengeEmptyHTML(t *testing.T) {
	ci := DetectChallenge("", "https://example.com/")
	if ci.Kind != "none" {
		t.Errorf("空 HTML 应为 none，实际 %q", ci.Kind)
	}
}
