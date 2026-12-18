package searxngmoli

import "testing"

const searxngFixture = `
<article class="result"><h3><a href="https://example.com/a">SearXNG 结果A</a></h3><span class="engine">bing</span>摘要文本</article>
<article class="result"><h3><a href="https://ad.example.com">某推广</a></h3></article>
<article class="result"><h3><a href="/search?q=relative">内链相对</a></h3></article>
<article class="result"><h3><a href="#">锚点</a></h3></article>
`

func TestParseSearXNGFilters(t *testing.T) {
	out := parseSearXNG(searxngFixture, 10)
	if len(out.Results) != 1 {
		t.Fatalf("期望 1 条（广告+内链+锚点被滤），得 %d: %+v", len(out.Results), out.Results)
	}
	r := out.Results[0]
	if r.Title != "SearXNG 结果A" || r.URL != "https://example.com/a" {
		t.Errorf("结果A错: %+v", r)
	}
	if r.Engine != "bing" {
		t.Errorf("engine 未提取: %q", r.Engine)
	}
	if len(out.Results[0].Snippet) == 0 {
		t.Errorf("摘要未提取")
	}
}

func TestParseSearXNGMaxAndEmpty(t *testing.T) {
	if out := parseSearXNG("", 10); len(out.Results) != 0 {
		t.Errorf("空页面应 0")
	}
	out := parseSearXNG(searxngFixture, 1)
	if len(out.Results) != 1 {
		t.Errorf("max=1 应 1")
	}
}

// TestParseEgress 解析 extra.egress（JSON 字符串），各种输入。
func TestParseEgress(t *testing.T) {
	cases := []struct {
		name  string
		in    string
		wantM string // 期望 mihomo 值
	}{
		{"合法 JSON", `{"mihomo":"10007"}`, "10007"},
		{"含完整 URL", `{"mihomo":"http://192.168.31.213:10012","ech":"x"}`, "http://192.168.31.213:10012"},
		{"空串", ``, ""},
		{"空格", `   `, ""},
		{"非法 JSON", `{bad`, ""},
		{"非对象", `[1,2]`, ""},
	}
	for _, c := range cases {
		got := parseEgress(c.in)
		if got["mihomo"] != c.wantM {
			t.Errorf("%s: parseEgress(%q) mihomo = %q, want %q", c.name, c.in, got["mihomo"], c.wantM)
		}
	}
}

// TestHostOfMore 提取 URL host，含端口与非法输入。
func TestHostOfMore(t *testing.T) {
	cases := []struct{ in, want string }{
		{"https://example.com/path", "example.com"},
		{"http://x.com:8080/a", "x.com:8080"},
		{"https://example.com", "example.com"},
		{"://bad", "://bad"}, // 非法 → 原样
		{"", ""},             // 空 → url.Parse("") 成功 host="" → ""
	}
	for _, c := range cases {
		if got := hostOf(c.in); got != c.want {
			t.Errorf("hostOf(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
