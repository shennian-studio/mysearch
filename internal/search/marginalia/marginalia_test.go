package marginalia

import "testing"

const fixture = `<html><body>
<div class="bg-white dark:bg-gray-800 dark:text-white p-4 border flex rounded">
  <div class="flex flex-col grow"><a href="https://en.wikipedia.org/wiki/Rust">Rust (programming language)</a></div>
</div>
<div class="bg-white dark:bg-gray-800 dark:text-white p-4 border flex rounded">
  <div class="flex flex-col grow"><a href="https://web.archive.org/web/*/x">archive</a></div>
</div>
</body></html>`

func TestParseMarginalia(t *testing.T) {
	out := parseMarginalia(fixture, 10)
	if len(out.Results) != 1 {
		t.Fatalf("want 1 result (archive 应过滤), got %d: %+v", len(out.Results), out.Results)
	}
	if out.Results[0].Title != "Rust (programming language)" {
		t.Errorf("title: %q", out.Results[0].Title)
	}
}
