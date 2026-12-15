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
