// Command mysearch-example 生成 config.example.json（与内置默认模板同源）。
//
// 用法：
//
//	go run ./cmd/mysearch-example > config.example.json
//	make example-config
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"mysearch/internal/config"
)

func main() {
	if err := run(os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

// run 生成示例配置并写入 w（可测）。
func run(w io.Writer) error {
	cfg := config.DefaultConfig()
	// 用默认模板填充（与启动时 ensureDefaultTemplates 同一份定义）
	for _, d := range config.DefaultTemplates() {
		cfg.Templates[d.Name] = &config.Template{
			Name: d.Name, Type: d.Kind, Label: d.Label, Upstream: d.Upstream,
			NoAuth: d.NoAuth, OptionalKey: d.Optional, KeyURL: d.KeyURL, Help: d.Help,
			Kind: d.SourceKind, CooldownMs: d.CooldownMs, Fields: d.Fields, Enabled: !d.DefaultDisabled,
		}
		cfg.Instances = append(cfg.Instances, &config.Instance{
			ID: d.Name + "-1", Template: d.Name, Name: d.Label, Enabled: true,
		})
	}
	out, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal: %w", err)
	}
	fmt.Fprintln(w, string(out))
	return nil
}
