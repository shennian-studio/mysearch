package server

// LibSearch err 分支补测。

import (
	"errors"
	"testing"
)

func TestLibSearchErr(t *testing.T) {
	fs := &fakeLibService{searchErr: errors.New("boom")}
	g := newLibGateway(fs)
	if _, err := g.LibSearch("go", 5); err == nil {
		t.Error("Search err 应传递")
	}
}
