package search

import "testing"

func TestIsBlockedDomain(t *testing.T) {
	blocked := []string{"decodo.com", ".spam.net", ""}
	cases := []struct {
		url  string
		want bool
	}{
		{"https://decodo.com/blog/x", true},
		{"https://sub.decodo.com/blog/x", true},
		{"https://spam.net/", true},
		{"https://x.spam.net/", true},
		{"https://real.com/", false},
		{"https://notdecodo.com/", false},
		{"", false},
	}
	for _, c := range cases {
		if got := IsBlockedDomain(c.url, blocked); got != c.want {
			t.Errorf("IsBlockedDomain(%q) = %v, want %v", c.url, got, c.want)
		}
	}
}

func TestFilterBlocked(t *testing.T) {
	results := []Result{
		{Title: "a", URL: "https://decodo.com/x"},
		{Title: "b", URL: "https://go.dev/"},
		{Title: "c", URL: "https://statproxies.com/x"},
	}
	out := FilterBlocked(results, []string{"decodo.com", "statproxies.com"})
	if len(out) != 1 || out[0].Title != "b" {
		t.Fatalf("expected only 'b' kept, got %d: %v", len(out), out)
	}
}

func TestFilterBlockedEmpty(t *testing.T) {
	results := []Result{{Title: "a", URL: "https://decodo.com/x"}}
	if out := FilterBlocked(results, nil); len(out) != 1 {
		t.Fatalf("empty blocklist must keep all, got %d", len(out))
	}
}

// TestIsDictionaryPage 覆盖搜狗词典卡片：域名各不相同（youdao/iciba/
// abbreviationfinder/dict.cn），标题常被高亮打散，需双保险识别。
func TestIsDictionaryPage(t *testing.T) {
	cases := []struct {
		name, title, url string
		want             bool
	}{
		{"有道结果页", "Fex", "https://www.youdao.com/result?word=Fex&lang=en", true},
		{"爱词霸", "fex 是什么意思_fex 的翻译_音标_读音_用法_例句", "https://www.iciba.com/fex", true},
		{"缩写查询站", "What does FEX mean?", "https://www.abbreviationfinder.org/cn/acronyms/fex.html", true},
		{"dict.cn", "File Extension的英文简称是FEX_海词缩略语词典", "https://abbr.dict.cn/File%20Extension/FEX", true},
		{"标题含网络释义", "FEX 网络释义 专业释义", "https://unknown.example.com/x", true},
		{"正常技术文章", "ARM 设备运行 x86-64 Windows 程序:FEX-Emu、Wine 与 DXMT 跨架构兼容实战", "https://blog.csdn.net/x/article/1", false},
		{"正常英文技术页", "Understanding FEX-Emu translation layer", "https://github.com/FEX-Emu/FEX", false},
	}
	for _, c := range cases {
		if got := IsDictionaryPage(c.title, c.url); got != c.want {
			t.Errorf("%s: IsDictionaryPage = %v, want %v", c.name, got, c.want)
		}
	}
}
