package server

// externalTemplateError 有效模板 nil 分支补测。

import (
	"testing"
)

func TestExternalTemplateErrorOK(t *testing.T) {
	g, _ := newGateway(t)
	if err := g.externalTemplateError("bing"); err != nil {
		t.Errorf("有效模板应 nil, got %v", err)
	}
	// 有效模板 → 单模板列表
	if got := g.selectExternalTemplates("bing"); len(got) != 1 || got[0] != "bing" {
		t.Errorf("有效模板应单元素, got %v", got)
	}
}
