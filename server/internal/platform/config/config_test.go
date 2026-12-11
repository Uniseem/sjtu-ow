package config

import "testing"

func TestConfigValidation(t *testing.T) {
	if _, err := Load(func(string) string { return "" }); err == nil {
		t.Fatal("expected missing env failure")
	}
	env := map[string]string{
		"SITE_URL":             "https://ow.sjtu.edu.cn",
		"SIGNING_KEY":          "0123456789abcdef0123456789abcdef",
		"FIELD_ENCRYPTION_KEY": "fedcba9876543210fedcba9876543210",
		"SJTUOW_ENV":           "prod",
		"TRUSTED_PROXIES":      "127.0.0.0/8",
		"TEST_ENVIRONMENT":     "true",
	}
	cfg, err := Load(func(k string) string { return env[k] })
	if err != nil || !cfg.Prod || !cfg.TestEnvironment || len(cfg.TrustedProxies) != 1 || cfg.DataDir != "data" {
		t.Fatalf("cfg=%+v err=%v", cfg, err)
	}
}
