package baidu

import "testing"

func TestIsBaiduShell(t *testing.T) {
	// 跳转壳/广告域 → true
	for _, u := range []string{
		"https://www.baidu.com/link?url=abc",
		"https://cpro.baidu.com/cpro/xyz",
		"https://pos.baidu.com/ok",
		"https://ads.baidu.com/xx",
		"https://passport.baidu.com/login",
	} {
		if !isBaiduShell(u) {
			t.Errorf("isBaiduShell(%q) 应 true", u)
		}
	}
	// 真实结果页 → false
	for _, u := range []string{
		"https://www.baidu.com/s?wd=go",
		"https://example.com/article",
	} {
		if isBaiduShell(u) {
			t.Errorf("isBaiduShell(%q) 应 false", u)
		}
	}
}

func TestIsBaiduSelfRefresh(t *testing.T) {
	if !isBaiduSelfRefresh("0;url=/s?wd=FEX") {
		t.Errorf("同页刷新应 true")
	}
	if isBaiduSelfRefresh("0;url=https://www.baidu.com/pass-challenge") {
		t.Errorf("Anubis 挑战不应视为自刷新")
	}
	if isBaiduSelfRefresh("") {
		t.Errorf("空应 false")
	}
}
