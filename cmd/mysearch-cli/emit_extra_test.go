package main

// emit pretty 分支补测。

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestEmitPretty(t *testing.T) {
	g := &global{pretty: true}
	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	emit(g, map[string]any{"a": 1})
	w.Close()
	os.Stdout = old
	var buf bytes.Buffer
	_, _ = buf.ReadFrom(r)
	if !strings.Contains(buf.String(), "\n  ") {
		t.Errorf("pretty 应缩进换行, got %q", buf.String())
	}
}
