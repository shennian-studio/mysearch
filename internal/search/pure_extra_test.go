package search

// 公共包纯函数补测：junk 过滤 / make 工具 / fetch client。

import (
	"context"
	"encoding/base64"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestIsAdBlock(t *testing.T) {
	if !IsAdBlock(`<div class="ad_wrapper">sponsor</div>`) {
		t.Error("ad_wrapper 应命中")
	}
	if !IsAdBlock(`<div data-isad="1">x</div>`) {
		t.Error("data-isad 应命中")
	}
	if !IsAdBlock(`推广`) {
		t.Error("推广 应命中")
	}
	if IsAdBlock(`<div class="content">正常结果</div>`) {
		t.Error("正常内容不应命中")
	}
}

func TestIsDictionaryPageMore(t *testing.T) {
	if !IsDictionaryPage("hello 是什么意思", "") {
		t.Error("标题含'什么意思'应命中")
	}
	if !IsDictionaryPage("", "https://dict.youdao.com/result") {
		t.Error("youdao 域名应命中")
	}
	if IsDictionaryPage("golang 入门教程", "https://example.com") {
		t.Error("正常标题不应命中")
	}
}

func TestIsTechDoc(t *testing.T) {
	if !IsTechDoc("https://golang.org/pkg/", "Package fmt", "") {
		t.Error("golang.org 应命中")
	}
	if !IsTechDoc("https://example.com/a", "Go 内存模型 happens-before 详解", "") {
		t.Error("技术关键词应命中")
	}
	if IsTechDoc("https://example.com/a", "旅游攻略", "") {
		t.Error("非技术不应命中")
	}
}

func TestIsSpam(t *testing.T) {
	if !IsSpam("日入过万 躺赚", "") {
		t.Error("躺赚 应命中")
	}
	if !IsSpam("", "兼职点赞关注") {
		t.Error("snippet 兼职 应命中")
	}
	if IsSpam("golang 教程", "学习 Go") {
		t.Error("正常不应命中")
	}
}

func TestFilterTechDoc(t *testing.T) {
	in := []Result{
		{Title: "go 内存模型", Snippet: "技术"},
		{Title: "网赚 副业", Snippet: "日入百万"},
		{Title: "正常结果", Snippet: "普通"},
	}
	out := FilterTechDoc(in)
	if len(out) != 2 {
		t.Errorf("应 2 条, got %d", len(out))
	}
	// 空切片不 panic
	if got := FilterTechDoc(nil); got != nil {
		t.Error("nil 输入应返回 nil")
	}
}

func TestIsBlockedDomainMore(t *testing.T) {
	blocked := []string{"spam.com", "ads.net"}
	if !IsBlockedDomain("https://spam.com/a", blocked) {
		t.Error("精确 host 应命中")
	}
	if !IsBlockedDomain("https://sub.spam.com/a", blocked) {
		t.Error("子域应命中")
	}
	if IsBlockedDomain("https://good.com/a", blocked) {
		t.Error("非块名单不应命中")
	}
	if IsBlockedDomain("", blocked) {
		t.Error("空 URL 不应命中")
	}
	if IsBlockedDomain("https://spam.com/a", nil) {
		t.Error("空块名单不应命中")
	}
	if IsBlockedDomain("not-a-url", blocked) {
		t.Error("非法 URL 不应命中")
	}
}

func TestBase64Decode(t *testing.T) {
	b, err := Base64Decode(base64.StdEncoding.EncodeToString([]byte("hello")))
	if err != nil || string(b) != "hello" {
		t.Errorf("解码异常: %v %q", err, b)
	}
	if _, err := Base64Decode("!!!"); err == nil {
		t.Error("非法 base64 应报错")
	}
}

func TestStripTagsMore(t *testing.T) {
	if got := StripTags(`<b>hello</b>  <i>world</i>`); got != "hello world" {
		t.Errorf("StripTags = %q", got)
	}
	if got := StripTags("&amp;&lt;x&gt;"); got != "&<x>" {
		t.Errorf("实体解码 = %q", got)
	}
}

func TestDisplayURLMore(t *testing.T) {
	cases := []struct{ in, want string }{
		{"https://www.example.com/a?q=1", "example.com/a"},
		{"http://sub.example.com", "sub.example.com"},
		{"", ""},
		{"https://example.com/a#frag", "example.com/a"},
	}
	for _, c := range cases {
		if got := DisplayURL(c.in); got != c.want {
			t.Errorf("DisplayURL(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestMakeResultMore(t *testing.T) {
	r := MakeResult("  Title  ", "https://example.com/a", "  Snippet  ", "ddg", 0)
	if r.Title != "Title" || r.Snippet != "Snippet" || r.Position != 1 || r.Engine != "ddg" {
		t.Errorf("MakeResult 异常: %+v", r)
	}
}

func TestUnwrapGoogleURLMore(t *testing.T) {
	u := "https://www.google.com/url?q=https%3A%2F%2Fexample.com%2Fa"
	if got := UnwrapGoogleURL(u); got != "https://example.com/a" {
		t.Errorf("UnwrapGoogleURL = %q", got)
	}
	if got := UnwrapGoogleURL("https://example.com/direct"); got != "https://example.com/direct" {
		t.Errorf("非 google 应原样: %q", got)
	}
	if got := UnwrapGoogleURL(""); got != "" {
		t.Errorf("空应原样: %q", got)
	}
}

func TestDeduplicateMore(t *testing.T) {
	in := []Result{
		{Title: "A", URL: "https://a.com"},
		{Title: "B", URL: "https://a.com"}, // 重复 URL
		{Title: "C", URL: "https://c.com"},
	}
	out := Deduplicate(in)
	if len(out) != 2 {
		t.Errorf("应 2 条, got %d", len(out))
	}
	if out[0].Position != 1 || out[1].Position != 2 {
		t.Errorf("Position 应重排: %+v", out)
	}
}

func TestNewPlainHTTPClientMore(t *testing.T) {
	hc, err := NewPlainHTTPClient(Ctx{TimeoutMs: 5000, Ctx: context.Background()})
	if err != nil || hc == nil {
		t.Fatalf("直连 client 失败: %v", err)
	}
	if hc.Timeout != 5*time.Second {
		t.Errorf("Timeout = %v", hc.Timeout)
	}
	// 代理：合法代理 → 成功；非法代理 → 报错
	hc2, err := NewPlainHTTPClient(Ctx{Egress: Egress{Proxy: "http://127.0.0.1:8080"}, TimeoutMs: 5000, Ctx: context.Background()})
	if err != nil || hc2 == nil {
		t.Errorf("合法代理失败: %v", err)
	}
	if _, err := NewPlainHTTPClient(Ctx{Egress: Egress{Proxy: "://bad"}, TimeoutMs: 5000, Ctx: context.Background()}); err == nil {
		t.Error("非法代理应报错")
	}
}

func TestFetchHTMLBadURL(t *testing.T) {
	// 非法 URL → 错误，不真发网络（Ctx 必须带 background，否则 nil Context 报错）
	if _, err := FetchHTML(nil, Ctx{Ctx: context.Background()}, "://bad", ""); err == nil {
		t.Error("非法 URL 应报错")
	}
}

func TestSearchBaseOverride(t *testing.T) {
	ctx := Ctx{Extra: map[string]string{"search_base": "https://example.com"}}
	base := SearchBase(ctx, "https://default.com")
	if base != "https://example.com" {
		t.Errorf("SearchBase 覆盖 = %q", base)
	}
	ctx2 := Ctx{}
	if base := SearchBase(ctx2, "https://default.com"); base != "https://default.com" {
		t.Errorf("SearchBase 默认 = %q", base)
	}
}

func TestStripAndDisplayHelpers(t *testing.T) {
	// 补充 DisplayURL 去 www 边界
	if strings.Contains(DisplayURL("https://www.google.com/x"), "www") {
		t.Error("www 应被去除")
	}
	// url.Parse 正常
	if u, err := url.Parse("https://a.com/b"); err != nil || u.Host != "a.com" {
		t.Errorf("url.Parse 异常: %v", err)
	}
}
