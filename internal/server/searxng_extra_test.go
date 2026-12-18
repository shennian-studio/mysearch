package server

// searxng.go 纯逻辑补测：echExit/mihomoExit/initAnnotations/searxngCtx。

import (
	"os"
	"testing"

	"mysearch/internal/config"
)

func TestEchExit(t *testing.T) {
	s := newHandlerServer(t, &fakeLibService{})
	s.cfg.Instances = []*config.Instance{
		{ID: "sx-1", Template: "searxng-moli", Enabled: true, Extra: map[string]string{"ech_proxy": "http://127.0.0.1:10091", "ech_ca": "/tmp/ca.pem"}},
	}
	proxy, ca := s.echExit()
	if proxy != "http://127.0.0.1:10091" || ca != "/tmp/ca.pem" {
		t.Errorf("echExit: %q %q", proxy, ca)
	}
	// 无实例 → 默认 127.0.0.1:10090
	s.cfg.Instances = nil
	proxy, _ = s.echExit()
	if proxy != "http://127.0.0.1:10090" {
		t.Errorf("默认 ech: %q", proxy)
	}
}

func TestMihomoExit(t *testing.T) {
	s := newHandlerServer(t, &fakeLibService{})
	s.cfg.Instances = []*config.Instance{
		{ID: "sx-1", Template: "searxng", Enabled: true, Extra: map[string]string{"egress": `{"mihomo":"http://192.168.31.213:10020"}`}},
	}
	got := s.mihomoExit()
	if got != "http://192.168.31.213:10020" {
		t.Errorf("mihomoExit: %q", got)
	}
	// egress 非法 JSON → 走 EgressOf
	s.cfg.Instances = []*config.Instance{
		{ID: "sx-2", Template: "searxng", Enabled: true, Extra: map[string]string{"egress": `{bad`}},
	}
	got = s.mihomoExit()
	_ = got // 不断言具体值（EgressOf 可能空）
	// 无实例 → ""
	s.cfg.Instances = nil
	if got := s.mihomoExit(); got != "" {
		t.Errorf("无实例应空: %q", got)
	}
}

func TestInitAnnotations(t *testing.T) {
	// 环境变量优先
	t.Setenv("MYSEARCH_ANNOTATIONS", "/tmp/env-annot.json")
	initAnnotations(nil)
	// 实例 extra 兜底
	os.Unsetenv("MYSEARCH_ANNOTATIONS")
	inst := &config.Instance{Extra: map[string]string{"annotations_file": "/tmp/inst-annot.json"}}
	initAnnotations(inst)
	// 都空 → 无操作（不 panic）
	initAnnotations(nil)
}

func TestSearxngCtx(t *testing.T) {
	s := newHandlerServer(t, &fakeLibService{})
	s.cfg.Instances = []*config.Instance{
		{ID: "sx-1", Template: "searxng", Enabled: true, Extra: map[string]string{"egress": `{"mihomo":"http://192.168.31.213:10020"}`}},
	}
	ctx := s.searxngCtx()
	if ctx.TimeoutMs != 10000 {
		t.Errorf("TimeoutMs: %d", ctx.TimeoutMs)
	}
	if ctx.Extra["egress_mihomo"] != "http://192.168.31.213:10020" {
		t.Errorf("egress_mihomo 应注入: %+v", ctx.Extra)
	}
	// 无实例 → 空 extra，不 panic
	s.cfg.Instances = nil
	ctx2 := s.searxngCtx()
	if ctx2.Extra == nil {
		t.Error("Extra 应非 nil")
	}
}
