package searxng

// Registry / applyAnnotations / parseEgress / annotate：替换 registryFetch + 临时标注文件。

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"mysearch/internal/search"
)

// resetRegistry 清全局注册表缓存（测试隔离）。
func resetRegistry(t *testing.T) {
	t.Helper()
	regMu.Lock()
	regList, regAt = nil, time.Time{}
	regMu.Unlock()
}

// withRegistryFetch 临时替换 registryFetch。
func withRegistryFetch(t *testing.T, fn func(search.Ctx) []InstanceInfo) {
	t.Helper()
	resetRegistry(t)
	old := registryFetch
	t.Cleanup(func() { registryFetch = old })
	registryFetch = fn
}

// withAnnotations 写临时标注文件并注册 SetAnnotationsFile。
func withAnnotations(t *testing.T, body string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "anno.json")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	SetAnnotationsFile(p)
	t.Cleanup(func() { SetAnnotationsFile("") })
}

func TestRegistryEmpty(t *testing.T) {
	withRegistryFetch(t, func(search.Ctx) []InstanceInfo { return nil })
	// 空注册表 → 回落默认清单（非空）
	list := Registry(search.Ctx{})
	if len(list) == 0 {
		t.Error("空注册表应回落默认清单")
	}
	// 每个都应有 mode（direct 兜底）
	for _, it := range list {
		if it.Mode == "" {
			t.Errorf("实例 %s 缺 mode", it.URL)
		}
	}
}

func TestRegistryFetched(t *testing.T) {
	withRegistryFetch(t, func(search.Ctx) []InstanceInfo {
		return []InstanceInfo{
			{URL: "https://a.com", Mode: "ech+moli", Grade: "A"},
			{URL: "https://b.com", Mode: "mihomo", Grade: "B"},
		}
	})
	list := Registry(search.Ctx{})
	if len(list) != 2 {
		t.Errorf("应 2 条, got %d", len(list))
	}
}

func TestRegistryCacheAndFallback(t *testing.T) {
	// 第一次返回空 → 负缓存（默认清单）；第二次立即返回 → 仍缓存旧值不重拉
	calls := 0
	withRegistryFetch(t, func(search.Ctx) []InstanceInfo {
		calls++
		return nil
	})
	_ = Registry(search.Ctx{})
	_ = Registry(search.Ctx{})
	if calls != 1 {
		t.Errorf("负缓存应只拉一次, calls=%d", calls)
	}
}

func TestApplyAnnotationsOverride(t *testing.T) {
	withAnnotations(t, `{"https://a.com":{"mode":"ech","note":"override"}}`)
	list := []InstanceInfo{{URL: "https://a.com", Mode: "mihomo", Note: "old"}, {URL: "https://b.com", Mode: "direct"}}
	out := applyAnnotations(list)
	if out[0].Mode != "ech" || out[0].Note != "override" {
		t.Errorf("标注未覆盖: %+v", out[0])
	}
	if out[1].Mode != "direct" {
		t.Errorf("无关实例应保留: %+v", out[1])
	}
}

func TestAnnotateKnownModes(t *testing.T) {
	// 内置 knownModes：priv.au → ech+moli
	it := annotate("https://priv.au", InstanceInfo{})
	if it.Mode != "ech+moli" {
		t.Errorf("priv.au 应 ech+moli, got %q", it.Mode)
	}
	// 未知 → direct 兜底
	it = annotate("https://unknown.example", InstanceInfo{})
	if it.Mode != "direct" {
		t.Errorf("未知应 direct, got %q", it.Mode)
	}
	// 外部标注优先
	withAnnotations(t, `{"https://priv.au":{"mode":"direct","note":"x"}}`)
	it = annotate("https://priv.au", InstanceInfo{})
	if it.Mode != "direct" {
		t.Errorf("外部标注应覆盖为 direct, got %q", it.Mode)
	}
}

func TestParseEgressMore(t *testing.T) {
	if got := parseEgress(`{"mihomo":"http://a:1","ech":"http://b:2"}`); got["mihomo"] != "http://a:1" || got["ech"] != "http://b:2" {
		t.Errorf("parseEgress 异常: %v", got)
	}
	if got := parseEgress(""); len(got) != 0 {
		t.Errorf("空应空 map: %v", got)
	}
	if got := parseEgress("not-json"); len(got) != 0 {
		t.Errorf("非法 JSON 应空 map: %v", got)
	}
}
