package quark

import (
	"os"
	"testing"
)

func TestParseSample(t *testing.T) {
	b, err := os.ReadFile("/tmp/probe_quark2.html")
	if err != nil {
		t.Skip("no sample")
	}
	out := parseQuark(string(b), 5)
	t.Logf("results=%d provider=%s", len(out.Results), out.Provider)
	for i, r := range out.Results {
		t.Logf("%d. %s | %s", i+1, r.Title, r.URL)
	}
	if len(out.Results) == 0 {
		t.Fatal("no results parsed")
	}
}
