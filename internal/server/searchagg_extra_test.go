package server

// searchAggregate 无启用 provider 分支补测。

import (
	"testing"

	"mysearch/internal/config"
)

func TestSearchAggregateNoProvider(t *testing.T) {
	cfg := &config.Config{
		Templates: map[string]*config.Template{
			"t1": {Name: "t1", Type: "duckduckgo", Label: "t1", Enabled: false, Kind: "scrape"},
		},
		Instances: []*config.Instance{
			{ID: "t1-1", Template: "t1", Name: "t1-1", Enabled: true},
		},
	}
	g := NewGateway(cfg, nil, nil)
	if _, err := g.searchAggregate("go", "", 5); err == nil {
		t.Error("无启用 provider 应报错")
	}
}
