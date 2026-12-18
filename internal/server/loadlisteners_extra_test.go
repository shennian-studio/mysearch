package server

// loadListeners url 成功 + path 成功补测。

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadListenersURLSuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(listenerYAML))
	}))
	defer srv.Close()
	s := newHandlerServer(t, &fakeLibService{})
	ls, source, err := s.loadListeners(&mihomoBody{URL: srv.URL + "/config"})
	if err != nil || source != srv.URL+"/config" || len(ls) != 2 {
		t.Errorf("url 模式应 2 listeners: n=%d src=%q err=%v", len(ls), source, err)
	}
}

func TestLoadListenersPathSuccess(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(p, []byte(listenerYAML), 0o600); err != nil {
		t.Fatal(err)
	}
	s := newHandlerServer(t, &fakeLibService{})
	ls, source, err := s.loadListeners(&mihomoBody{Path: p})
	if err != nil || source != p || len(ls) != 2 {
		t.Errorf("path 模式应 2 listeners: n=%d src=%q err=%v", len(ls), source, err)
	}
}
