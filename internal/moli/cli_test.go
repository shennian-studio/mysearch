package moli

import (
	"strings"
	"testing"
)

func TestBuildArgsDefault(t *testing.T) {
	args := buildArgs("https://example.com/", Opts{})
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "--wait domcontentloaded") {
		t.Errorf("default wait should be domcontentloaded: %v", args)
	}
	if args[len(args)-1] != "https://example.com/" {
		t.Errorf("url must be last arg: %v", args)
	}
}

func TestBuildArgsWithProxyAndCA(t *testing.T) {
	args := buildArgs("https://x/", Opts{Proxy: "http://127.0.0.1:10090", CACert: "/tmp/ca.pem"})
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "--http-proxy http://127.0.0.1:10090") {
		t.Errorf("proxy missing: %v", args)
	}
	if !strings.Contains(joined, "--ca-cert /tmp/ca.pem") {
		t.Errorf("ca-cert missing: %v", args)
	}
}

func TestBuildArgsWaitSelectorWins(t *testing.T) {
	args := buildArgs("https://x/", Opts{WaitSelector: "article.result", WaitScript: "true"})
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "--wait-selector article.result") {
		t.Errorf("selector should win: %v", args)
	}
	if strings.Contains(joined, "--wait-script") {
		t.Errorf("script should not be used together: %v", args)
	}
}

func TestBuildArgsWaitScript(t *testing.T) {
	args := buildArgs("https://x/", Opts{WaitScript: "document.title==='x'"})
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "--wait-script document.title==='x'") {
		t.Errorf("script missing: %v", args)
	}
}

func TestBinVersionMissingBinary(t *testing.T) {
	if _, err := BinVersion("/nonexistent/moli-binary-xyz"); err == nil {
		t.Error("expected error for missing binary")
	}
}

func TestBuildArgsWithHeader(t *testing.T) {
	args := buildArgs("https://x/", Opts{Header: []string{"Cookie: a=b", "X-Test: 1"}})
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "--header Cookie: a=b") {
		t.Errorf("cookie header missing: %v", args)
	}
	if !strings.Contains(joined, "--header X-Test: 1") {
		t.Errorf("custom header missing: %v", args)
	}
}
