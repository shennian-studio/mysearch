package config

import "testing"

// validCfg 造一份带默认模板（duckduckgo）的合法配置
func validCfg() *Config {
	c := DefaultConfig()
	c.Templates["duckduckgo"] = &Template{Name: "duckduckgo", Type: "duckduckgo", Kind: "scrape", NoAuth: true, Enabled: true}
	// DefaultConfig 的 Default=duckduckgo-moli，需在模板集里（否则 Validate 报 default 不存在）
	c.Templates["duckduckgo-moli"] = &Template{Name: "duckduckgo-moli", Type: "duckduckgo-moli", Kind: "moli", NoAuth: true, Enabled: true}
	return c
}

func TestValidateOK(t *testing.T) {
	c := validCfg()
	c.Templates["bing"] = &Template{Name: "bing", Type: "bing", Kind: "scrape", NoAuth: true, Enabled: true}
	c.Instances = []*Instance{{ID: "bing-1", Template: "bing", Enabled: true}}
	c.Default = "bing"
	v := c.Validate()
	if !v.OK() {
		t.Fatalf("default config should be valid, errors: %v", v.Errors)
	}
	if len(v.Warns) != 0 {
		t.Logf("warns (acceptable): %v", v.Warns)
	}
}

func TestValidateBadPort(t *testing.T) {
	c := validCfg()
	c.Port = 70000
	v := c.Validate()
	if v.OK() {
		t.Fatal("port 70000 should be an error")
	}
}

func TestValidateInstanceUnknownTemplate(t *testing.T) {
	c := validCfg()
	c.Instances = []*Instance{{ID: "x-1", Template: "nope", Enabled: true}}
	v := c.Validate()
	if v.OK() {
		t.Fatal("instance referencing unknown template should error")
	}
}

func TestValidateDuplicateInstanceID(t *testing.T) {
	c := validCfg()
	c.Templates["bing"] = &Template{Name: "bing", Type: "bing", Kind: "scrape", Enabled: true}
	c.Instances = []*Instance{
		{ID: "dup", Template: "bing", Enabled: true},
		{ID: "dup", Template: "bing", Enabled: true},
	}
	v := c.Validate()
	if v.OK() {
		t.Fatal("duplicate instance id should error")
	}
}

func TestValidateUnknownProxyPool(t *testing.T) {
	c := validCfg()
	c.Templates["bing"] = &Template{Name: "bing", Type: "bing", Kind: "scrape", Enabled: true}
	c.Instances = []*Instance{{ID: "bing-1", Template: "bing", ProxyPool: "missing", Enabled: true}}
	v := c.Validate()
	if v.OK() {
		t.Fatal("instance referencing missing pool should error")
	}
}

func TestValidateBadEgressJSON(t *testing.T) {
	c := validCfg()
	c.Templates["searxng"] = &Template{Name: "searxng", Type: "searxng", Kind: "scrape", Enabled: true}
	c.Instances = []*Instance{{
		ID: "s-1", Template: "searxng", Enabled: true,
		Extra: map[string]string{"egress": "{not json"},
	}}
	v := c.Validate()
	if v.OK() {
		t.Fatal("invalid egress JSON should error")
	}
}

func TestValidateDefaultUnknown(t *testing.T) {
	c := validCfg()
	c.Default = "ghost"
	v := c.Validate()
	if v.OK() {
		t.Fatal("default pointing to unknown template should error")
	}
}

func TestValidateWarnsOnly(t *testing.T) {
	c := validCfg()
	c.Templates["bing"] = &Template{Name: "bing", Type: "bing", Kind: "scrape", Enabled: false}
	c.Instances = []*Instance{{ID: "bing-1", Template: "bing", Enabled: true}}
	v := c.Validate()
	if !v.OK() {
		t.Fatalf("disabled template should only warn, got errors: %v", v.Errors)
	}
	if len(v.Warns) == 0 {
		t.Error("expected a warning about disabled template")
	}
}

func TestValidateOrError(t *testing.T) {
	c := validCfg()
	if err := c.ValidateOrError(); err != nil {
		t.Fatalf("valid config should pass: %v", err)
	}
	c.Port = -1
	if err := c.ValidateOrError(); err == nil {
		t.Fatal("invalid config should return error")
	}
}
