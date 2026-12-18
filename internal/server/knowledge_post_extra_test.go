package server

// handleKnowledge POST query 补测。

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandleKnowledgePostQuery(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{}}
	g := newLibGateway(fs)
	s := &Server{gw: g}
	body, _ := json.Marshal(map[string]string{"query": "go"})
	w := httptest.NewRecorder()
	s.handleKnowledge(w, httptest.NewRequest(http.MethodPost, "/api/knowledge", strings.NewReader(string(body))))
	if w.Code != 200 {
		t.Fatalf("POST knowledge 应 200, got %d", w.Code)
	}
}
