package server

// 规则引擎与数据观察端点测试。
//
// 重点守两件事：
//   1. 规则内容能原样往返（引擎不改写、不预置）
//   2. 预演端点绝不删数据

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"mysearch/internal/searchlib"
)

func TestLibRulesList(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{rules: []searchlib.Rule{
		{ID: 1, Name: "r1", Filter: searchlib.PurgeFilter{Query: "test"}, Enabled: true},
	}}}
	s := newHandlerServer(t, fs)

	w := httptest.NewRecorder()
	s.handleLibRules(w, httptest.NewRequest(http.MethodGet, "/api/lib/rules", nil))
	if w.Code != 200 {
		t.Fatalf("应 200, got %d", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, `"r1"`) || !strings.Contains(body, `"count":1`) {
		t.Errorf("应返回规则列表, got %s", body)
	}
}

func TestLibRulesEmptyList(t *testing.T) {
	// 全新库：一条规则都没有。引擎不预置任何规则，这是预期状态。
	fs := &fakeLibService{store: &fakeLibStore{rules: nil}}
	s := newHandlerServer(t, fs)

	w := httptest.NewRecorder()
	s.handleLibRules(w, httptest.NewRequest(http.MethodGet, "/api/lib/rules", nil))
	if w.Code != 200 {
		t.Fatalf("应 200, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), `"count":0`) {
		t.Errorf("空库应返回 0 条, got %s", w.Body.String())
	}
}

func TestLibRulesSave(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{}}
	s := newHandlerServer(t, fs)

	body := `{"name":"我的规则","filter":{"query":"test"},"note":"我自己判断"}`
	w := httptest.NewRecorder()
	s.handleLibRules(w, httptest.NewRequest(http.MethodPost, "/api/lib/rules", strings.NewReader(body)))
	if w.Code != 200 {
		t.Fatalf("应 200, got %d: %s", w.Code, w.Body.String())
	}
	saved := fs.store.(*fakeLibStore).savedRule
	if saved.Name != "我的规则" || saved.Filter.Query != "test" || saved.Note != "我自己判断" {
		t.Errorf("规则内容应原样传到 store: %+v", saved)
	}
	if !saved.Enabled {
		t.Error("默认应启用")
	}
}

func TestLibRulesSaveDisabled(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{}}
	s := newHandlerServer(t, fs)

	body := `{"name":"r","filter":{"query":"x"},"enabled":false}`
	w := httptest.NewRecorder()
	s.handleLibRules(w, httptest.NewRequest(http.MethodPost, "/api/lib/rules", strings.NewReader(body)))
	if w.Code != 200 {
		t.Fatalf("应 200, got %d", w.Code)
	}
	if fs.store.(*fakeLibStore).savedRule.Enabled {
		t.Error("显式 enabled=false 应生效")
	}
}

func TestLibRulesSaveRejectsEmptyFilter(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{
		saveRuleErr: errors.New("rule filter empty: 规则必须带至少一个过滤条件"),
	}}
	s := newHandlerServer(t, fs)

	body := `{"name":"r","filter":{}}`
	w := httptest.NewRecorder()
	s.handleLibRules(w, httptest.NewRequest(http.MethodPost, "/api/lib/rules", strings.NewReader(body)))
	if w.Code != 400 {
		t.Errorf("空条件应 400, got %d", w.Code)
	}
}

func TestLibRulesDelete(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{}}
	s := newHandlerServer(t, fs)

	w := httptest.NewRecorder()
	s.handleLibRules(w, httptest.NewRequest(http.MethodDelete, "/api/lib/rules?name=r1", nil))
	if w.Code != 200 {
		t.Fatalf("应 200, got %d", w.Code)
	}
	if fs.store.(*fakeLibStore).deletedRule != "r1" {
		t.Error("应把规则名传到 store")
	}
}

func TestLibRulesDeleteRequiresName(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{}}
	s := newHandlerServer(t, fs)

	w := httptest.NewRecorder()
	s.handleLibRules(w, httptest.NewRequest(http.MethodDelete, "/api/lib/rules", nil))
	if w.Code != 400 {
		t.Errorf("缺 name 应 400, got %d", w.Code)
	}
}

func TestLibRulesToggle(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{}}
	s := newHandlerServer(t, fs)

	w := httptest.NewRecorder()
	s.handleLibRules(w, httptest.NewRequest(http.MethodPatch, "/api/lib/rules?name=r1&enabled=0", nil))
	if w.Code != 200 {
		t.Fatalf("应 200, got %d", w.Code)
	}
	st := fs.store.(*fakeLibStore)
	if st.toggledRule != "r1" || st.toggledEnabled {
		t.Errorf("应停用 r1, got %s enabled=%v", st.toggledRule, st.toggledEnabled)
	}
}

func TestLibRulesMethodGuard(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{}}
	s := newHandlerServer(t, fs)

	w := httptest.NewRecorder()
	s.handleLibRules(w, httptest.NewRequest(http.MethodPut, "/api/lib/rules", nil))
	if w.Code != 405 {
		t.Errorf("PUT 应 405, got %d", w.Code)
	}
}

func TestLibRulesPreviewNeverDeletes(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{
		previews: []searchlib.RulePreview{
			{Rule: searchlib.Rule{Name: "r1"}, Matched: 148, Sample: []string{"a", "b"}},
		},
	}}
	s := newHandlerServer(t, fs)

	w := httptest.NewRecorder()
	s.handleLibRulesPreview(w, httptest.NewRequest(http.MethodPost, "/api/lib/rules/preview", nil))
	if w.Code != 200 {
		t.Fatalf("应 200, got %d", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, `"matched":148`) {
		t.Errorf("应返回命中数, got %s", body)
	}
	if !strings.Contains(body, `"count":1`) {
		t.Errorf("应返回 1 条预演, got %s", body)
	}
	// 预演不应触发任何 Apply
	if fs.store.(*fakeLibStore).appliedRule != "" {
		t.Error("预演绝不能触发执行")
	}
}

func TestLibRulesPreviewOnlyEnabledDefault(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{}}
	s := newHandlerServer(t, fs)

	w := httptest.NewRecorder()
	s.handleLibRulesPreview(w, httptest.NewRequest(http.MethodPost, "/api/lib/rules/preview", nil))
	if w.Code != 200 {
		t.Fatalf("应 200, got %d", w.Code)
	}
	if !fs.store.(*fakeLibStore).previewOnlyEnabled {
		t.Error("默认应只预演启用中的规则")
	}
}

func TestLibRulesApplyDryRun(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{
		applyRes: searchlib.PurgeResult{Matched: 20},
	}}
	s := newHandlerServer(t, fs)

	w := httptest.NewRecorder()
	s.handleLibRulesApply(w, httptest.NewRequest(http.MethodPost, "/api/lib/rules/apply?name=r1&dry_run=1", nil))
	if w.Code != 200 {
		t.Fatalf("应 200, got %d", w.Code)
	}
	st := fs.store.(*fakeLibStore)
	if st.appliedRule != "r1" {
		t.Error("应把规则名传到 store")
	}
	if !st.applyDry {
		t.Error("dry_run=1 应传 dryRun=true")
	}
	if !strings.Contains(w.Body.String(), `"deleted":0`) {
		t.Errorf("dry-run 应 deleted=0, got %s", w.Body.String())
	}
}

func TestLibRulesApplyRequiresName(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{}}
	s := newHandlerServer(t, fs)

	w := httptest.NewRecorder()
	s.handleLibRulesApply(w, httptest.NewRequest(http.MethodPost, "/api/lib/rules/apply", nil))
	if w.Code != 400 {
		t.Errorf("缺 name 应 400, got %d", w.Code)
	}
}

func TestLibRulesApplyMethodGuard(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{}}
	s := newHandlerServer(t, fs)

	w := httptest.NewRecorder()
	s.handleLibRulesApply(w, httptest.NewRequest(http.MethodGet, "/api/lib/rules/apply?name=r", nil))
	if w.Code != 405 {
		t.Errorf("GET 应 405, got %d", w.Code)
	}
}

func TestLibFacets(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{
		facets: []searchlib.Facet{
			{Dimension: "query", Total: 8340, Distinct: 1431, Buckets: []searchlib.Bucket{
				{Value: "test", Count: 148},
				{Value: "go", Count: 23},
			}},
		},
	}}
	s := newHandlerServer(t, fs)

	w := httptest.NewRecorder()
	s.handleLibFacets(w, httptest.NewRequest(http.MethodGet, "/api/lib/facets?limit=5&provider=x", nil))
	if w.Code != 200 {
		t.Fatalf("应 200, got %d", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, `"test"`) || !strings.Contains(body, `"count":148`) {
		t.Errorf("应返回分布, got %s", body)
	}
	o := fs.store.(*fakeLibStore).facetOpts
	if o.Limit != 5 || o.Provider != "x" {
		t.Errorf("参数应透传: %+v", o)
	}
}

func TestLibFacetsMethodGuard(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{}}
	s := newHandlerServer(t, fs)

	w := httptest.NewRecorder()
	s.handleLibFacets(w, httptest.NewRequest(http.MethodPost, "/api/lib/facets", nil))
	if w.Code != 405 {
		t.Errorf("POST 应 405, got %d", w.Code)
	}
}

func TestLibShape(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{
		shape: searchlib.Shape{Total: 8340, DistinctHash: 8207, DistinctQuery: 1431, DuplicateRows: 133},
	}}
	s := newHandlerServer(t, fs)

	w := httptest.NewRecorder()
	s.handleLibShape(w, httptest.NewRequest(http.MethodGet, "/api/lib/shape", nil))
	if w.Code != 200 {
		t.Fatalf("应 200, got %d", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, `"total":8340`) || !strings.Contains(body, `"distinct_query":1431`) {
		t.Errorf("应返回形状指标, got %s", body)
	}
}

func TestLibShapeMethodGuard(t *testing.T) {
	fs := &fakeLibService{store: &fakeLibStore{}}
	s := newHandlerServer(t, fs)

	w := httptest.NewRecorder()
	s.handleLibShape(w, httptest.NewRequest(http.MethodPost, "/api/lib/shape", nil))
	if w.Code != 405 {
		t.Errorf("POST 应 405, got %d", w.Code)
	}
}
