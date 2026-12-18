package server

// selectExternalTemplates 补测。

import (
	"testing"

	"mysearch/internal/config"
)

func TestSelectExternalTemplates(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Templates = map[string]*config.Template{
		"bing":  {Enabled: true, Type: "external"},
		"local": {Enabled: true, Type: "local"},
		"off":   {Enabled: false, Type: "external"},
		"baidu": {Enabled: true, Type: "external"},
		"so360": {Enabled: false, Type: "external"},
	}
	g := NewGateway(cfg, nil, nil)

	// 无 tmpl → 全部 enabled 非 local，排序
	all := g.selectExternalTemplates("")
	if len(all) != 2 || all[0] != "baidu" || all[1] != "bing" {
		t.Errorf("期望 [baidu bing], got %v", all)
	}
	// 指定存在且 enabled 外部 → 单元素
	if got := g.selectExternalTemplates("baidu"); len(got) != 1 || got[0] != "baidu" {
		t.Errorf("期望 [baidu], got %v", got)
	}
	// 指定不存在 → nil
	if got := g.selectExternalTemplates("nope"); got != nil {
		t.Errorf("不存在应 nil, got %v", got)
	}
	// 指定 disabled → nil
	if got := g.selectExternalTemplates("off"); got != nil {
		t.Errorf("disabled 应 nil, got %v", got)
	}
	// 指定 local → nil
	if got := g.selectExternalTemplates("local"); got != nil {
		t.Errorf("local 应 nil, got %v", got)
	}
}
