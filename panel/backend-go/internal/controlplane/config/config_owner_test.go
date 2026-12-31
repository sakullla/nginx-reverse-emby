//go:build !integration

package config

import (
	"strings"
	"testing"
	"time"
)

func requiredTokens(t *testing.T) {
	t.Helper()
	t.Setenv("NRE_PANEL_TOKEN", "secret")
	t.Setenv("NRE_REGISTER_TOKEN", "register-secret")
}

func TestLoadFromEnvDefaultsAndRejectsUnsafeCombinations(t *testing.T) {
	requiredTokens(t)
	t.Setenv("NRE_MANAGED_CERT_ACME_TIMEOUT", "")
	cfg, err := LoadFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ListenAddr == "" || cfg.DatabaseDriver != "sqlite" || !cfg.EnableLocalAgent {
		t.Fatalf("defaults = %+v", cfg)
	}
	if cfg.ManagedCertificateACMETimeout != 60*time.Minute {
		t.Fatalf("managed certificate ACME timeout = %s, want 60m", cfg.ManagedCertificateACMETimeout)
	}
	t.Setenv("NRE_MANAGED_CERT_ACME_TIMEOUT", "90m")
	cfg, err = LoadFromEnv()
	if err != nil || cfg.ManagedCertificateACMETimeout != 90*time.Minute {
		t.Fatalf("configured managed certificate ACME timeout = %s, err=%v", cfg.ManagedCertificateACMETimeout, err)
	}

	t.Setenv("NRE_PANEL_TOKEN", "change-this-token")
	if _, err := LoadFromEnv(); err == nil || !strings.Contains(err.Error(), "placeholder") {
		t.Fatalf("placeholder token err=%v", err)
	}
	t.Setenv("NRE_PANEL_TOKEN", "secret")
	t.Setenv("NRE_DATABASE_DRIVER", "oracle")
	if _, err := LoadFromEnv(); err == nil || !strings.Contains(err.Error(), "NRE_DATABASE_DRIVER") {
		t.Fatalf("invalid driver err=%v", err)
	}
	t.Setenv("NRE_DATABASE_DRIVER", "")
	t.Setenv("NRE_PUBLIC_URL", "not-a-url")
	if _, err := LoadFromEnv(); err == nil {
		t.Fatal("invalid public URL accepted")
	}
	t.Setenv("NRE_PUBLIC_URL", "")
	t.Setenv("NRE_PANEL_PUBLIC_PATH", "no-leading-slash")
	if _, err := LoadFromEnv(); err == nil {
		t.Fatal("invalid public path accepted")
	}
	t.Setenv("NRE_PANEL_PUBLIC_PATH", "")
	t.Setenv("NRE_DDNS_IP_PROBE_INTERVAL", "30s")
	cfg, err = LoadFromEnv()
	if err != nil || cfg.LocalAgentDDNSIPProbeInterval != 30*time.Second {
		t.Fatalf("ddns interval = %+v err=%v", cfg.LocalAgentDDNSIPProbeInterval, err)
	}
}
