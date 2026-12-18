package server

// LibImport 空 query/results 分支补测。

import (
	"testing"

	"mysearch/internal/search"
)

func TestLibImportEmpty(t *testing.T) {
	fs := &fakeLibService{}
	g := newLibGateway(fs)
	// 空 query
	if n, err := g.LibImport("  ", "ddg", []search.Result{{Title: "a"}}, nil, 0); err != nil || n != 0 {
		t.Errorf("空 query 应 0/nil, got %d/%v", n, err)
	}
	// 空 results
	if n, err := g.LibImport("go", "ddg", nil, nil, 0); err != nil || n != 0 {
		t.Errorf("空 results 应 0/nil, got %d/%v", n, err)
	}
}
