package server

// handleLibJournalMode 405/非法 body/nil lib 补测。

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"mysearch/internal/config"
)

func TestHandleLibJournalModeMore(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{journal: "wal", setJm: "delete"}}
	s := newHandlerServer(t, fs)
	// PUT → 405
	w := httptest.NewRecorder()
	s.handleLibJournalMode(w, httptest.NewRequest(http.MethodPut, "/api/lib/journal-mode", nil))
	if w.Code != 405 {
		t.Errorf("PUT 应 405, got %d", w.Code)
	}
	// POST 非法 body → 400
	w = httptest.NewRecorder()
	s.handleLibJournalMode(w, httptest.NewRequest(http.MethodPost, "/api/lib/journal-mode", bytes.NewBufferString(`bad`)))
	if w.Code != 400 {
		t.Errorf("非法 body 应 400, got %d", w.Code)
	}
}

func TestHandleLibJournalModeNilLib(t *testing.T) {
	g := NewGateway(&config.Config{}, nil, nil)
	s := newHandlerServer(t, &fakeLibService{})
	s.gw = g
	w := httptest.NewRecorder()
	s.handleLibJournalMode(w, httptest.NewRequest(http.MethodGet, "/api/lib/journal-mode", nil))
	if w.Code != 500 {
		t.Errorf("nil lib 应 500, got %d", w.Code)
	}
}

func TestHandleLibImportNilLib(t *testing.T) {
	g := NewGateway(&config.Config{}, nil, nil)
	s := newHandlerServer(t, &fakeLibService{})
	s.gw = g
	w := httptest.NewRecorder()
	s.handleLibImport(w, httptest.NewRequest(http.MethodPost, "/api/lib/import", bytes.NewBufferString(`{"query":"go"}`)))
	if w.Code != 500 {
		t.Errorf("nil lib 应 500, got %d", w.Code)
	}
}
