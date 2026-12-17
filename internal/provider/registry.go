// Package provider 实现搜索供应商注册表（按 myrelay provider 设计）。
package provider

import (
	"fmt"
	"sort"
	"sync"

	"mysearch/internal/config"
	"mysearch/internal/search"
	bdf "mysearch/internal/search/baidu"
	bf "mysearch/internal/search/bing"
	bfm "mysearch/internal/search/bingmoli"
	df "mysearch/internal/search/duckduckgo"
	dfm "mysearch/internal/search/duckduckgomoli"
	mg "mysearch/internal/search/marginalia"
	qk "mysearch/internal/search/quark"
	sf "mysearch/internal/search/searxng"
	sfm "mysearch/internal/search/searxngmoli"
	sm "mysearch/internal/search/shenma"
	so360 "mysearch/internal/search/so360"
	sg "mysearch/internal/search/sogou"
	tt "mysearch/internal/search/toutiao"
)

// Factory 由实例配置构造 provider
type Factory func(inst *config.Instance, upstream string) search.Provider

var (
	mu        sync.RWMutex
	factories = map[string]Factory{}
)

// Register 注册供应商类型
func Register(kind string, f Factory) {
	mu.Lock()
	defer mu.Unlock()
	factories[kind] = f
}

func init() {
	Register("duckduckgo", func(i *config.Instance, _ string) search.Provider { return df.New() })
	Register("duckduckgo-moli", func(i *config.Instance, _ string) search.Provider { return dfm.New() })
	Register("bing", func(i *config.Instance, _ string) search.Provider { return bf.New() })
	Register("bing-moli", func(i *config.Instance, _ string) search.Provider { return bfm.New() })
	Register("baidu-moli", func(i *config.Instance, _ string) search.Provider { return bdf.New() })
	Register("searxng", func(i *config.Instance, upstream string) search.Provider {
		return sf.NewWithEgress(upstream, i.Extra["instances"], i.Extra["egress"])
	})
	Register("searxng-moli", func(i *config.Instance, _ string) search.Provider {
		return sfm.NewWithEgress(i.Extra["egress"])
	})
	Register("so360-moli", func(i *config.Instance, _ string) search.Provider { return so360.New() })
	Register("sogou-moli", func(i *config.Instance, _ string) search.Provider { return sg.New() })
	Register("toutiao-moli", func(i *config.Instance, _ string) search.Provider { return tt.New() })
	Register("shenma-moli", func(i *config.Instance, _ string) search.Provider { return sm.New() })
	Register("quark-moli", func(i *config.Instance, _ string) search.Provider { return qk.New() })
	Register("marginalia-moli", func(i *config.Instance, _ string) search.Provider { return mg.New() })
	// API 型 provider（照搬 myrelay 全部搜索能力）
	Register("brave", func(_ *config.Instance, _ string) search.Provider { return &braveProvider{} })
	Register("serper", func(_ *config.Instance, _ string) search.Provider { return &serperProvider{} })
	Register("firecrawl", func(_ *config.Instance, _ string) search.Provider { return &firecrawlProvider{} })
	Register("diffbot", func(_ *config.Instance, _ string) search.Provider { return &diffbotProvider{} })
	Register("google-pse", func(_ *config.Instance, _ string) search.Provider { return &pseProvider{} })
	Register("tavily", func(_ *config.Instance, _ string) search.Provider { return &tavilyProvider{} })
	Register("exa", func(_ *config.Instance, _ string) search.Provider { return &exaProvider{} })
	Register("parallel", func(_ *config.Instance, _ string) search.Provider { return &parallelProvider{} })
}

// Build 按模板构造 provider
func Build(tpl *config.Template, inst *config.Instance) (search.Provider, error) {
	mu.RLock()
	f, ok := factories[tpl.Type]
	mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("unknown provider type: %s", tpl.Type)
	}
	return f(inst, tpl.Upstream), nil
}

// KnownTypes 已注册的类型
func KnownTypes() []string {
	mu.RLock()
	defer mu.RUnlock()
	out := make([]string, 0, len(factories))
	for k := range factories {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
