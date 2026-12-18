package server

// handleMemoryImport nil lib 500 补测。

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"mysearch/internal/config"
)

func TestHandleMemoryImportNilLib(t *testing.T) {
	g := NewGateway(&config.Config{}, nil, nil)
	s := newHandlerServer(t, &fakeLibService{})
	s.gw = g
	w := httptest.NewRecorder()
	s.handleMemoryImport(w, httptest.NewRequest(http.MethodPost, "/api/lib/import-items",
		bytes.NewBufferString(`{"items":[]}`)))
	if w.Code != 500 {
		t.Errorf("nil lib 应 500, got %d", w.Code)
	}
}
