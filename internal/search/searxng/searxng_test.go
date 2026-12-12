package searxng

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mysearch/internal/search"
)

func TestAnnotateKnownModes(t *testing.T) {
	cases := map[string]string{
		"https://priv.au":              "ech+moli",
		"https://searx.tiekoetter.com": "mihomo",
		"https://unknown.example":      "direct",
	}
	for u, want := range cases {
		got := annotate(u, InstanceInfo{URL: u}).Mode
		if got != want {
			t.Errorf("annotate(%s) mode = %q, want %q", u, got, want)
		}
	}
}

func TestAnnotateTrimsSlash(t *testing.T) {
	got := annotate("https://priv.au/", InstanceInfo{URL: "https://priv.au/"})
	if got.URL != "https://priv.au" {
		t.Errorf("url should be trimmed: %q", got.URL)
	}
}

func TestParseEgress(t *testing.T) {
	m := parseEgress(`{"mihomo":"http://192.168.31.213:10020","ech":"http://127.0.0.1:10090"}`)
	if m["mihomo"] != "http://192.168.31.213:10020" {
		t.Errorf("mihomo egress: %q", m["mihomo"])
	}
	if len(parseEgress("")) != 0 {
		t.Error("empty egress should yield empty map")
	}
	if len(parseEgress("not-json")) != 0 {
		t.Error("invalid egress should yield empty map")
	}
}

func TestApplyMode(t *testing.T) {
	p := NewWithEgress("", "", `{"mihomo":"http://m:1","ech":"http://e:2"}`)
	base := search.Ctx{Egress: search.Egress{Proxy: "http://orig:9"}}

	if got := p.applyMode("direct", base).Egress.Proxy; got != "" {
		t.Errorf("direct should clear proxy, got %q", got)
	}
	if got := p.applyMode("mihomo", base).Egress.Proxy; got != "http://m:1" {
		t.Errorf("mihomo proxy: %q", got)
	}
	if got := p.applyMode("ech", base).Egress.Proxy; got != "http://e:2" {
		t.Errorf("ech proxy: %q", got)
	}
	if got := p.applyMode("unknown", base).Egress.Proxy; got != "http://orig:9" {
		t.Errorf("unknown mode should keep original, got %q", got)
	}
}

func TestPoolManualOverride(t *testing.T) {
	p := NewWithEgress("", "https://a.example, https://b.example", "")
	infos := p.Pool(search.Ctx{})
	if len(infos) != 2 {
		t.Fatalf("manual override should win, got %d", len(infos))
	}
	if infos[0].URL != "https://a.example" {
		t.Errorf("first url: %q", infos[0].URL)
	}
}

func TestParseHTMLResults(t *testing.T) {
	html := `<article class="result"><h3><a href="https://go.dev/">Go 官网</a></h3><p>摘要</p></article>
<article class="result"><h3><a href="/search?q=x">站内</a></h3></article>`
	out := parseHTMLResults(html, 10)
	if len(out.Results) != 1 {
		t.Fatalf("want 1 result (站内链接过滤), got %d", len(out.Results))
	}
	if !strings.Contains(out.Results[0].URL, "go.dev") {
		t.Errorf("url: %q", out.Results[0].URL)
	}
}

func TestRegistryNegativeCacheShortTTL(t *testing.T) {
	// 注册表不可达时应回落内置清单，且只缓存短 TTL（负缓存），避免每次请求白等超时
	infos := Registry(search.Ctx{})
	if len(infos) == 0 {
		t.Fatal("registry should fall back to built-in list")
	}
	// 回落清单不应带 grade（标识为负缓存状态）
	for _, in := range infos {
		if in.Grade != "" {
			t.Fatalf("fallback list should have no grade, got %q", in.Grade)
			break
		}
	}
}

func TestExternalAnnotationsOverride(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "anno.json")
	body := `{"https://priv.au":{"mode":"mihomo","note":"外部标注优先"},"https://x.example":{"mode":"ech+moli","note":"n"}}`
	if err := os.WriteFile(path, []byte(body), 0644); err != nil {
		t.Fatalf("write: %v", err)
	}
	SetAnnotationsFile(path)
	t.Cleanup(func() { SetAnnotationsFile("") })

	// 内置 knownModes 里 priv.au 是 ech+moli，外部标注应覆盖它
	got := annotate("https://priv.au", InstanceInfo{URL: "https://priv.au"})
	if got.Mode != "mihomo" {
		t.Errorf("external annotation should win, got mode=%q", got.Mode)
	}
	if got.Note != "外部标注优先" {
		t.Errorf("note = %q", got.Note)
	}
	// 未在外部标注里的站仍走内置表
	got2 := annotate("https://searx.tiekoetter.com", InstanceInfo{URL: "https://searx.tiekoetter.com"})
	if got2.Mode != "mihomo" {
		t.Errorf("builtin mode should apply, got %q", got2.Mode)
	}
}

func TestExternalAnnotationsMissingFileIgnored(t *testing.T) {
	SetAnnotationsFile(filepath.Join(t.TempDir(), "nope.json"))
	t.Cleanup(func() { SetAnnotationsFile("") })
	got := annotate("https://priv.au", InstanceInfo{URL: "https://priv.au"})
	if got.Mode != "ech+moli" {
		t.Errorf("missing annotations file should fall back to builtin, got %q", got.Mode)
	}
}

func TestApplyAnnotationsOnCachedList(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "anno.json")
	body := `{"https://priv.au":{"mode":"mihomo","note":"外部"}}`
	os.WriteFile(path, []byte(body), 0644)
	SetAnnotationsFile(path)
	t.Cleanup(func() { SetAnnotationsFile("") })

	// 模拟已缓存的列表（Grade 非空，走 6h 缓存分支）
	list := []InstanceInfo{{URL: "https://priv.au", Grade: "A+", Mode: "ech+moli", Note: "内置"}}
	got := applyAnnotations(list)
	if got[0].Mode != "mihomo" || got[0].Note != "外部" {
		t.Errorf("cached list should be re-annotated, got %+v", got[0])
	}
}

func TestIsBlocked(t *testing.T) {
	if !(InstanceInfo{Mode: "blocked"}).IsBlocked() {
		t.Error("mode=blocked should be blocked")
	}
	if (InstanceInfo{Mode: "direct"}).IsBlocked() {
		t.Error("direct should not be blocked")
	}
	if (InstanceInfo{Mode: ""}).IsBlocked() {
		t.Error("empty mode should not be blocked")
	}
}
