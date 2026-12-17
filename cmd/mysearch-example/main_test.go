package main

// mysearch-example 入口层测试：生成的配置必须是合法 JSON 且与内置默认模板同源。

import (
	"bytes"
	"encoding/json"
	"testing"

	"mysearch/internal/config"
)

func TestRunGeneratesValidConfig(t *testing.T) {
	var buf bytes.Buffer
	if err := run(&buf); err != nil {
		t.Fatalf("生成失败: %v", err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(buf.Bytes(), &cfg); err != nil {
		t.Fatalf("输出不是合法 JSON: %v\n%s", err, buf.String())
	}
	for _, key := range []string{"bind", "port", "default", "templates", "instances"} {
		if _, ok := cfg[key]; !ok {
			t.Errorf("生成的配置缺少 %q", key)
		}
	}
}

func TestRunTemplatesMatchDefaults(t *testing.T) {
	var buf bytes.Buffer
	if err := run(&buf); err != nil {
		t.Fatal(err)
	}
	var cfg config.Config
	if err := json.Unmarshal(buf.Bytes(), &cfg); err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	// 每个默认模板都应出现，且有对应实例
	defaults := config.DefaultTemplates()
	if len(defaults) == 0 {
		t.Fatal("DefaultTemplates 不应为空")
	}
	for _, d := range defaults {
		if _, ok := cfg.Templates[d.Name]; !ok {
			t.Errorf("生成的配置缺少模板 %q", d.Name)
		}
		found := false
		for _, inst := range cfg.Instances {
			if inst.Template == d.Name {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("模板 %q 没有对应实例", d.Name)
		}
	}
}

func TestRunIsDeterministic(t *testing.T) {
	var a, b bytes.Buffer
	if err := run(&a); err != nil {
		t.Fatal(err)
	}
	if err := run(&b); err != nil {
		t.Fatal(err)
	}
	if a.String() != b.String() {
		t.Error("两次生成应完全一致（可复现）")
	}
}
