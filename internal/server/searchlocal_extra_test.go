package server

// searchLocal err 分支补测。

import (
	"errors"
	"testing"
)

func TestSearchLocalErr(t *testing.T) {
	fs := &fakeLibService{searchErr: errors.New("boom")}
	g := newLibGateway(fs)
	if _, err := g.searchLocal("go", 5); err == nil {
		t.Error("lib.Search err 应传递")
	}
}
