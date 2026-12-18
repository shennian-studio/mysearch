package moli

// 纯逻辑函数补测：evalString / buildArgsJSON / DetectChallenge 边缘 / OriginOf /
// ResolveURL 更多 case。全部无网络、无 CDP、无实战路径。

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestEvalString(t *testing.T) {
	// evalString 读两层结构 res.result.value（CDP 客户端已解包一层）。
	cases := []struct {
		name string
		res  string
		want string
	}{
		{"正常字符串值", `{"result":{"value":"hello","type":"string"}}`, "hello"},
		{"数值转字符串", `{"result":{"value":42,"type":"number"}}`, "42"},
		{"布尔转字符串", `{"result":{"value":true,"type":"boolean"}}`, "true"},
		{"空值", `{"result":{"value":null}}`, ""}, // null → 空串（json.Unmarshal 成功且 s=""）
		{"嵌套对象非字符串", `{"result":{"value":{"a":1}}}`, `{"a":1}`},
		{"结果为空", `{"result":{}}`, ""},
		{"非法 JSON", `not-json`, ""},
		{"value 缺失", `{}`, ""},
	}
	for _, c := range cases {
		if got := evalString(json.RawMessage(c.res)); got != c.want {
			t.Errorf("%s: evalString(%q) = %q, want %q", c.name, c.res, got, c.want)
		}
	}
}

func TestBuildArgsJSON(t *testing.T) {
	// 与 buildArgs 同构：--dump json + 公共参数 + URL 收尾
	args := buildArgsJSON("https://example.com/", Opts{})
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "--dump json") {
		t.Errorf("缺少 --dump json: %v", args)
	}
	if !strings.Contains(joined, "--wait domcontentloaded") {
		t.Errorf("默认 wait 缺失: %v", args)
	}
	if args[len(args)-1] != "https://example.com/" {
		t.Errorf("URL 必须是最后一个参数: %v", args)
	}

	// 带代理与 header
	args = buildArgsJSON("https://x/", Opts{Proxy: "http://127.0.0.1:10090", Header: []string{"Cookie: a=b"}})
	joined = strings.Join(args, " ")
	if !strings.Contains(joined, "--http-proxy http://127.0.0.1:10090") {
		t.Errorf("代理缺失: %v", args)
	}
	if !strings.Contains(joined, "--header Cookie: a=b") {
		t.Errorf("header 缺失: %v", args)
	}
}

func TestDetectChallengeEdgeCases(t *testing.T) {
	// 大写字母也应识别（先转小写）
	ci := DetectChallenge(`<HTML><BODY>CAPTCHA PLEASE</BODY></HTML>`, "https://x/")
	if ci.Kind != "captcha" {
		t.Errorf("大写 captcha 应识别, got %q", ci.Kind)
	}
	// meta refresh 的 URL 无空格（正则不支持 `url= /a b` 带空格）
	ci = DetectChallenge(`<meta http-equiv="refresh" content="5; url=/a%20b">`, "https://x/y")
	if ci.Kind != "metarefresh" {
		t.Errorf("应识别 metarefresh, got %q", ci.Kind)
	}
	if ci.WaitSec != 5 {
		t.Errorf("WaitSec = %d, want 5", ci.WaitSec)
	}
	// 秒数为 0 → 默认 1
	ci = DetectChallenge(`<meta http-equiv="refresh" content="0; url=/z">`, "https://x/")
	if ci.WaitSec != 1 {
		t.Errorf("秒数 0 应默认 1, got %d", ci.WaitSec)
	}
	// baseURL 空：相对引用保持相对
	ci = DetectChallenge(`<meta http-equiv="refresh" content="2; url=/next">`, "")
	if ci.Refresh != "/next" {
		t.Errorf("baseURL 空时 Refresh = %q, want /next", ci.Refresh)
	}
}

func TestOriginOfMore(t *testing.T) {
	cases := []struct {
		raw  string
		want string
	}{
		{"https://example.com/path", "https://example.com"},
		{"http://example.com:8080/x", "http://example.com:8080"},
		{"https://example.com", "https://example.com"},
		{"://bad", ""},               // 非法
		{"https://", ""},             // 无 host
		{"", ""},                     // 空
		{"ftp://example.com/a", ""},  // 无 host？ftp 有 host → scheme://host
	}
	// 注：ftp 分支在实现里 u.Host 非空，会返回 ftp://example.com；这里按实现期望
	cases[len(cases)-1].want = "ftp://example.com"
	for _, c := range cases {
		if got := OriginOf(c.raw); got != c.want {
			t.Errorf("OriginOf(%q) = %q, want %q", c.raw, got, c.want)
		}
	}
}

func TestResolveURLExtra(t *testing.T) {
	cases := []struct{ base, ref, want string }{
		{"https://example.com/a/b", "../c", "https://example.com/c"},
		{"https://example.com/a/b", "./c", "https://example.com/a/c"},
		{"https://example.com/a/b", "//cdn.com/x", "https://cdn.com/x"},
		{"https://example.com/a/b", "?q=1", "https://example.com/a/b?q=1"},
		{"https://example.com/a/b", "#frag", "https://example.com/a/b#frag"},
		{"https://example.com/a/b", "https://x/y", "https://x/y"},
	}
	for _, c := range cases {
		if got := ResolveURL(c.base, c.ref); got != c.want {
			t.Errorf("ResolveURL(%q,%q) = %q, want %q", c.base, c.ref, got, c.want)
		}
	}
}
