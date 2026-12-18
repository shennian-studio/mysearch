package server

// loadListeners url 非 http 分支补测。

import (
	"testing"
)

func TestLoadListenersBadURL(t *testing.T) {
	s := newHandlerServer(t, &fakeLibService{})
	_, _, err := s.loadListeners(&mihomoBody{URL: "ftp://x/config"})
	if err == nil {
		t.Error("非 http url 应报错")
	}
}
