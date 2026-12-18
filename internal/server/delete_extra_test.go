package server

// DeleteLibItem/DedupLib/LibImport nil lib 与空参数补测。

import (
	"testing"

	"mysearch/internal/config"
)

func TestDeleteLibItemNilLib(t *testing.T) {
	g := NewGateway(&config.Config{}, nil, nil)
	if err := g.DeleteLibItem("h"); err == nil {
		t.Error("nil lib 应报错")
	}
}

func TestDeleteLibItemEmptyHash(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{}}
	g := newLibGateway(fs)
	if err := g.DeleteLibItem(""); err == nil {
		t.Error("空 hash 应报错")
	}
	// 正常删除
	if err := g.DeleteLibItem("h1"); err != nil {
		t.Errorf("删除应成功: %v", err)
	}
}

func TestDedupLibNilLib(t *testing.T) {
	g := NewGateway(&config.Config{}, nil, nil)
	if _, err := g.DedupLib(); err == nil {
		t.Error("nil lib 应报错")
	}
}

func TestLibImportNilLib(t *testing.T) {
	g := NewGateway(&config.Config{}, nil, nil)
	if _, err := g.LibImport("go", "duckduckgo", nil, nil, 0); err == nil {
		t.Error("nil lib 应报错")
	}
}
