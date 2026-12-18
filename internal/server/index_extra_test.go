package server

// Gateway 索引/日志模式 nil lib 与正常路径补测。

import (
	"testing"

	"mysearch/internal/config"
)

func TestIndexMethodsNilLib(t *testing.T) {
	g := NewGateway(&config.Config{}, nil, nil)
	if _, _, _, err := g.IndexStats(); err == nil {
		t.Error("IndexStats nil lib 应报错")
	}
	if _, err := g.IndexDict("title"); err == nil {
		t.Error("IndexDict nil lib 应报错")
	}
	if _, err := g.IndexDoc("id"); err == nil {
		t.Error("IndexDoc nil lib 应报错")
	}
	if _, err := g.LibJournalMode(); err == nil {
		t.Error("LibJournalMode nil lib 应报错")
	}
	if _, err := g.SetLibJournalMode("wal"); err == nil {
		t.Error("SetLibJournalMode nil lib 应报错")
	}
}

func TestIndexMethodsNormal(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{}}
	g := newLibGateway(fs)
	if _, _, _, err := g.IndexStats(); err != nil {
		t.Errorf("IndexStats 应成功: %v", err)
	}
	if _, err := g.IndexDict("title"); err != nil {
		t.Errorf("IndexDict 应成功: %v", err)
	}
	if _, err := g.IndexDoc("id"); err != nil {
		t.Errorf("IndexDoc 应成功: %v", err)
	}
	if _, err := g.LibJournalMode(); err != nil {
		t.Errorf("LibJournalMode 应成功: %v", err)
	}
	if _, err := g.SetLibJournalMode("wal"); err != nil {
		t.Errorf("SetLibJournalMode 应成功: %v", err)
	}
}
