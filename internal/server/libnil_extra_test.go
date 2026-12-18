package server

// handleLibIndexDict / handleLibIndexDoc 405 + nil lib 500 补测。

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"mysearch/internal/config"
)

func TestHandleLibIndexDict405(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{}}
	s := newHandlerServer(t, fs)
	w := httptest.NewRecorder()
	s.handleLibIndexDict(w, httptest.NewRequest(http.MethodPost, "/api/lib/index-dict", nil))
	if w.Code != 405 {
		t.Errorf("POST 应 405, got %d", w.Code)
	}
}

func TestHandleLibIndexDoc405(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{}}
	s := newHandlerServer(t, fs)
	w := httptest.NewRecorder()
	s.handleLibIndexDoc(w, httptest.NewRequest(http.MethodPost, "/api/lib/index-doc", nil))
	if w.Code != 405 {
		t.Errorf("POST 应 405, got %d", w.Code)
	}
}

func TestHandleLibIndexNilLib(t *testing.T) {
	g := NewGateway(&config.Config{}, nil, nil)
	s := newHandlerServer(t, &fakeLibService{})
	s.gw = g
	// IndexStats nil lib → 500
	w := httptest.NewRecorder()
	s.handleLibIndexStats(w, httptest.NewRequest(http.MethodGet, "/api/lib/index-stats", nil))
	if w.Code != 500 {
		t.Errorf("nil lib IndexStats 应 500, got %d", w.Code)
	}
	// IndexDict nil lib → 500
	w = httptest.NewRecorder()
	s.handleLibIndexDict(w, httptest.NewRequest(http.MethodGet, "/api/lib/index-dict", nil))
	if w.Code != 500 {
		t.Errorf("nil lib IndexDict 应 500, got %d", w.Code)
	}
	// Dedup nil lib → 500
	w = httptest.NewRecorder()
	s.handleLibDedup(w, httptest.NewRequest(http.MethodPost, "/api/lib/dedup", nil))
	if w.Code != 500 {
		t.Errorf("nil lib Dedup 应 500, got %d", w.Code)
	}
}
