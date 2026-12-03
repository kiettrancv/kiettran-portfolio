package config

import "testing"

func TestDevelopmentDefaults(t *testing.T) {
	cfg, err := Parse(func(string) string { return "" })
	if err != nil || cfg.Address() != "127.0.0.1:8080" || cfg.Secure {
		t.Fatalf("defaults: %v %v", cfg, err)
	}
}

func TestProductionConfiguration(t *testing.T) {
	env := map[string]string{"APP_ENV": "production", "APP_BASE_URL": "https://kiettran.site", "TRUSTED_PROXY_CIDRS": "127.0.0.1/32"}
	parse := func() (Config, error) { return Parse(func(key string) string { return env[key] }) }
	cfg, err := parse()
	if err != nil || !cfg.Secure || len(cfg.Proxies) != 1 {
		t.Fatalf("production: %v %v", cfg, err)
	}
	env["APP_BASE_URL"] = "http://kiettran.site"
	if _, err := parse(); err == nil {
		t.Fatal("allowed insecure production origin")
	}
}
