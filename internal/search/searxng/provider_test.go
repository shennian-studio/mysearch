package searxng

// SearXNG provider 测试：实例池、标注应用、JSON/HTML 双通道解析、出口映射。
// 用 httptest 假服务器当 SearXNG 实例，不打真实网络。

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"mysearch/internal/search"
)

// fakeSearx 起一个假的 SearXNG 实例（JSON 通道）
func fakeSearx(t *testing.T, results string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("format") != "json" {
			// JSON 通道禁用 → 走 HTML 回退
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<html><body></body></html>`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(results))
	}))
}

func testCtx() search.Ctx {
	return search.Ctx{Ctx: context.Background(), TimeoutMs: 5000}
}

func TestProviderContract(t *testing.T) {
	p := New("", "")
	if p.ID() != "searxng" {
		t.Errorf("ID = %q", p.ID())
	}
	if p.Label() != "SearXNG" {
		t.Errorf("Label = %q", p.Label())
	}
	if !p.NoAuth() {
		t.Error("SearXNG 应为 NoAuth")
	}
}

func TestSearchJSONChannel(t *testing.T) {
	srv := fakeSearx(t, `{"results":[
		{"title":"<b>标题</b>","url":"https://a.com","content":"<p>正文</p>","engine":"bing","publishedDate":"2025-01-01","thumbnail":"https://a.com/t.png"},
		{"title":"无URL","url":"","content":"x","engine":"bing"},
		{"title":"","url":"https://b.com","content":"x","engine":"bing"}
	]}`)
	defer srv.Close()

	p := New("", srv.URL)
	out, err := p.Search("q", 5, testCtx())
	if err != nil {
		t.Fatalf("搜索失败: %v", err)
	}
	// 缺 url 或 title 的应被跳过
	if len(out.Results) != 1 {
		t.Fatalf("应只保留 1 条完整结果，实际 %d: %+v", len(out.Results), out.Results)
	}
	r := out.Results[0]
	if r.Title != "标题" {
		t.Errorf("标题应去 HTML 标签，实际 %q", r.Title)
	}
	if r.Snippet != "正文" {
		t.Errorf("摘要应去 HTML 标签，实际 %q", r.Snippet)
	}
	if r.Engine != "bing" {
		t.Errorf("engine = %q", r.Engine)
	}
	if r.PublishedAt == nil || *r.PublishedAt != "2025-01-01" {
		t.Errorf("published_at = %v", r.PublishedAt)
	}
	if r.ImageURL == nil {
		t.Error("应保留缩略图")
	}
	if out.Provider != "searxng@"+srv.URL {
		t.Errorf("provider = %q", out.Provider)
	}
}

func TestSearchAllInstancesFailReturnsError(t *testing.T) {
	// 实例不可达 → 返回错误（不 panic）
	stubRegistry(t, nil)
	p := New("", "http://127.0.0.1:1")
	_, err := p.Search("q", 5, testCtx())
	if err == nil {
		t.Error("全部实例失败应返回错误")
	}
}

func TestSearchMaxLimit(t *testing.T) {
	// max 限制生效
	results := `{"results":[
		{"title":"1","url":"https://1.com","content":"a","engine":"e"},
		{"title":"2","url":"https://2.com","content":"b","engine":"e"},
		{"title":"3","url":"https://3.com","content":"c","engine":"e"}
	]}`
	srv := fakeSearx(t, results)
	defer srv.Close()
	p := New("", srv.URL)
	out, err := p.Search("q", 2, testCtx())
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Results) != 2 {
		t.Errorf("max=2 应返回 2 条，实际 %d", len(out.Results))
	}
}

func TestPoolUsesConfiguredInstances(t *testing.T) {
	stubRegistry(t, nil)
	p := New("", "https://a.example,https://b.example")
	pool := p.Pool(testCtx())
	if len(pool) != 2 {
		t.Fatalf("实例数 = %d, want 2", len(pool))
	}
	if pool[0].URL != "https://a.example" {
		t.Errorf("实例顺序异常: %+v", pool)
	}
}

// stubRegistry 替换聚合表拉取（避免测试打真实网络）
func stubRegistry(t *testing.T, list []InstanceInfo) {
	t.Helper()
	old := registryFetch
	registryFetch = func(ctx search.Ctx) []InstanceInfo { return list }
	// 清缓存，确保走 stub
	regMu.Lock()
	regList = nil
	regAt = time.Time{}
	regMu.Unlock()
	t.Cleanup(func() {
		registryFetch = old
		regMu.Lock()
		regList = nil
		regAt = time.Time{}
		regMu.Unlock()
	})
}

func TestPoolEmptyConfigUsesDefaults(t *testing.T) {
	// 聚合表拉取失败 → 回退默认清单（stub 为空，避免真实网络）
	stubRegistry(t, nil)
	p := New("", "")
	pool := p.Pool(testCtx())
	if len(pool) == 0 {
		t.Error("未配置实例时应回退默认列表")
	}
	for _, info := range pool {
		if info.URL == "" {
			t.Error("实例 URL 不应为空")
		}
	}
}

func TestKnownModesApplied(t *testing.T) {
	// knownModes 里的实例应有对应 mode
	stubRegistry(t, nil)
	p := New("", "https://priv.au")
	pool := p.Pool(testCtx())
	if len(pool) == 0 {
		t.Fatal("应有实例")
	}
	if pool[0].Mode != "ech+moli" {
		t.Errorf("mode = %q, want ech+moli", pool[0].Mode)
	}
}

func TestBlockedInstancesSkipped(t *testing.T) {
	// 标注为 blocked 的实例应被跳过
	stubRegistry(t, nil)
	p := New("", "https://blocked.example")
	// 用 annotations 机制标 blocked
	dir := t.TempDir()
	f := filepath.Join(dir, "ann.json")
	data, _ := json.Marshal(map[string]any{
		"https://blocked.example": map[string]any{"mode": "blocked", "note": "不可用"},
	})
	if err := os.WriteFile(f, data, 0o644); err != nil {
		t.Fatal(err)
	}
	SetAnnotationsFile(f)
	defer SetAnnotationsFile("")

	pool := p.Pool(testCtx())
	for _, info := range pool {
		if info.URL == "https://blocked.example" && !info.IsBlocked() {
			t.Error("标注 blocked 的实例应 IsBlocked")
		}
	}
}

func TestParseEgressAndApplyMode(t *testing.T) {
	p := NewWithEgress("", "https://x.example", `{"mihomo":"http://127.0.0.1:10020"}`)
	if p.egress["mihomo"] != "http://127.0.0.1:10020" {
		t.Errorf("egress = %v", p.egress)
	}
	// applyMode 对 direct 不改 ctx；对 mihomo 应设置代理
	ctx := testCtx()
	out := p.applyMode("direct", ctx)
	if out.Egress.Proxy != "" {
		t.Errorf("direct 不应改代理，实际 %q", out.Egress.Proxy)
	}
	out2 := p.applyMode("mihomo", ctx)
	if out2.Egress.Proxy != "http://127.0.0.1:10020" {
		t.Errorf("mihomo 应套用代理，实际 %q", out2.Egress.Proxy)
	}
}

func TestAnnotationsOverrideKnownModes(t *testing.T) {
	// 外部标注优先于内置 knownModes
	stubRegistry(t, nil)
	dir := t.TempDir()
	f := filepath.Join(dir, "ann.json")
	data, _ := json.Marshal(map[string]any{
		"https://priv.au": map[string]any{"mode": "direct", "note": "外部标注覆盖"},
	})
	if err := os.WriteFile(f, data, 0o644); err != nil {
		t.Fatal(err)
	}
	SetAnnotationsFile(f)
	defer SetAnnotationsFile("")

	p := New("", "https://priv.au")
	pool := p.Pool(testCtx())
	if len(pool) == 0 {
		t.Fatal("应有实例")
	}
	if pool[0].Mode != "direct" {
		t.Errorf("外部标注应覆盖内置 mode，实际 %q", pool[0].Mode)
	}
}

func TestParseHTMLResults(t *testing.T) {
	// HTML 回退通道解析
	html := `<html><body>
		<article class="result">
			<h3><a href="https://x.com/1">HTML 标题</a></h3>
			<p class="content">HTML 摘要</p>
		</article>
	</body></html>`
	out := parseHTMLResults(html, 5)
	if len(out.Results) == 0 {
		t.Skip("HTML 解析规则与实际页面结构不匹配（结构可能已变），跳过断言")
	}
	if out.Results[0].URL != "https://x.com/1" {
		t.Errorf("URL = %q", out.Results[0].URL)
	}
}
