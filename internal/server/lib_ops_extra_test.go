package server

// 搜索库运维端点测试：purge / vacuum / resync / dedup dry-run。

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"mysearch/internal/searchlib"
)

func TestHandleLibDedupDryRun(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{dedup: 9, dedupPrev: 4}}
	s := newHandlerServer(t, fs)

	w := httptest.NewRecorder()
	s.handleLibDedup(w, httptest.NewRequest(http.MethodPost, "/api/lib/dedup?dry_run=1", nil))
	if w.Code != 200 {
		t.Fatalf("应 200, got %d", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, `"dry_run":true`) {
		t.Errorf("应标记 dry_run, got %s", body)
	}
	if !strings.Contains(body, `"matched":4`) {
		t.Errorf("应返回预览数 4, got %s", body)
	}
	if !strings.Contains(body, `"deleted":0`) {
		t.Errorf("dry-run 不应删除, got %s", body)
	}
}

func TestHandleLibDedupRealDelete(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{dedup: 9, dedupPrev: 4}}
	s := newHandlerServer(t, fs)

	w := httptest.NewRecorder()
	s.handleLibDedup(w, httptest.NewRequest(http.MethodPost, "/api/lib/dedup", nil))
	if w.Code != 200 {
		t.Fatalf("应 200, got %d", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, `"deleted":9`) {
		t.Errorf("应返回删除数 9, got %s", body)
	}
	if !strings.Contains(body, `"dry_run":false`) {
		t.Errorf("应标记非 dry_run, got %s", body)
	}
}

func TestHandleLibPurgeDryRun(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{
		purgeRes: searchlib.PurgeResult{Matched: 148, Sample: []string{"Speedtest", "Fast.com"}, Filter: "query=test"},
	}}
	s := newHandlerServer(t, fs)

	body := `{"query":"test"}`
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/lib/purge?dry_run=1", strings.NewReader(body))
	s.handleLibPurge(w, req)
	if w.Code != 200 {
		t.Fatalf("应 200, got %d: %s", w.Code, w.Body.String())
	}
	out := w.Body.String()
	if !strings.Contains(out, `"matched":148`) {
		t.Errorf("应返回命中 148, got %s", out)
	}
	if !strings.Contains(out, `"dry_run":true`) {
		t.Errorf("应标记 dry_run, got %s", out)
	}
	// 过滤器应被传到 store
	if fs.store.(*fakeLibStore).purgeFilter.Query != "test" {
		t.Error("query 条件应传给 store")
	}
	if !fs.store.(*fakeLibStore).purgeDry {
		t.Error("dry-run 标记应传给 store")
	}
}

func TestHandleLibPurgeEmptyFilterRejected(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{
		purgeErr: errors.New("purge filter empty: 拒绝无条件清库，请至少指定一个条件"),
	}}
	s := newHandlerServer(t, fs)

	w := httptest.NewRecorder()
	s.handleLibPurge(w, httptest.NewRequest(http.MethodPost, "/api/lib/purge", strings.NewReader("{}")))
	if w.Code != 400 {
		t.Errorf("空条件应 400, got %d", w.Code)
	}
}

func TestHandleLibPurgeMethodGuard(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{}}
	s := newHandlerServer(t, fs)

	w := httptest.NewRecorder()
	s.handleLibPurge(w, httptest.NewRequest(http.MethodGet, "/api/lib/purge", nil))
	if w.Code != 405 {
		t.Errorf("GET 应 405, got %d", w.Code)
	}
}

func TestHandleLibPurgeBadJSON(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{}}
	s := newHandlerServer(t, fs)

	w := httptest.NewRecorder()
	s.handleLibPurge(w, httptest.NewRequest(http.MethodPost, "/api/lib/purge", strings.NewReader("{bad")))
	if w.Code != 400 {
		t.Errorf("坏 JSON 应 400, got %d", w.Code)
	}
}

func TestHandleLibVacuum(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{vacBefore: 33374208, vacAfter: 20000000}}
	s := newHandlerServer(t, fs)

	w := httptest.NewRecorder()
	s.handleLibVacuum(w, httptest.NewRequest(http.MethodPost, "/api/lib/vacuum", nil))
	if w.Code != 200 {
		t.Fatalf("应 200, got %d", w.Code)
	}
	out := w.Body.String()
	if !strings.Contains(out, `"size_before":33374208`) {
		t.Errorf("应返回压缩前大小, got %s", out)
	}
	if !strings.Contains(out, `"freed":13374208`) {
		t.Errorf("应返回释放字节数, got %s", out)
	}
}

func TestHandleLibVacuumMethodGuard(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{}}
	s := newHandlerServer(t, fs)

	w := httptest.NewRecorder()
	s.handleLibVacuum(w, httptest.NewRequest(http.MethodGet, "/api/lib/vacuum", nil))
	if w.Code != 405 {
		t.Errorf("GET 应 405, got %d", w.Code)
	}
}

func TestHandleLibVacuumError(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{vacErr: errors.New("vacuum failed")}}
	s := newHandlerServer(t, fs)

	w := httptest.NewRecorder()
	s.handleLibVacuum(w, httptest.NewRequest(http.MethodPost, "/api/lib/vacuum", nil))
	if w.Code != 500 {
		t.Errorf("失败应 500, got %d", w.Code)
	}
}

func TestHandleLibResync(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{}}
	s := newHandlerServer(t, fs)

	w := httptest.NewRecorder()
	s.handleLibResync(w, httptest.NewRequest(http.MethodPost, "/api/lib/resync", nil))
	if w.Code != 200 {
		t.Fatalf("应 200, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), `"ok":true`) {
		t.Errorf("应返回 ok, got %s", w.Body.String())
	}
}

func TestHandleLibResyncMethodGuard(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{}}
	s := newHandlerServer(t, fs)

	w := httptest.NewRecorder()
	s.handleLibResync(w, httptest.NewRequest(http.MethodGet, "/api/lib/resync", nil))
	if w.Code != 405 {
		t.Errorf("GET 应 405, got %d", w.Code)
	}
}

func TestHandleLibResyncError(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{resyncErr: errors.New("boom")}}
	s := newHandlerServer(t, fs)

	w := httptest.NewRecorder()
	s.handleLibResync(w, httptest.NewRequest(http.MethodPost, "/api/lib/resync", nil))
	if w.Code != 500 {
		t.Errorf("失败应 500, got %d", w.Code)
	}
}
