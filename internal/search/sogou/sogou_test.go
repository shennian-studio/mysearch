package sogou

import "testing"

const fixture = `<html><body>
<div class="vrwrap"><h3><a href="https://go-lang.org.cn/">Go 编程语言</a></h3><div class="str_info">简介</div></div>
<div class="vrwrap"><h3><a href="/link?url=xyz">搜狗百科</a></h3></div>
</body></html>`

func TestParseSogou(t *testing.T) {
	out := parseSogou(fixture, 10)
	if len(out.Results) < 1 {
		t.Fatalf("want >=1 results, got %d", len(out.Results))
	}
	if out.Results[0].Title != "Go 编程语言" {
		t.Errorf("title: %q", out.Results[0].Title)
	}
	if out.Results[0].URL != "https://go-lang.org.cn/" {
		t.Errorf("url: %q", out.Results[0].URL)
	}
}

func TestParseSogouRelativeLinkBecomesAbsolute(t *testing.T) {
	out := parseSogou(fixture, 10)
	found := false
	for _, r := range out.Results {
		if r.Title == "搜狗百科" {
			found = true
			if r.URL != "https://www.sogou.com/link?url=xyz" {
				t.Errorf("relative /link? should be absolute, got %q", r.URL)
			}
		}
	}
	if !found {
		t.Fatal("second result missing")
	}
}
