package config

import "testing"

func validEnvironment(t *testing.T) {
	t.Helper()
	t.Setenv("DATABASE_URL", "postgres://skyvisor:secret@localhost:5432/skyvisor")
	t.Setenv("OIDC_ISSUER_URL", "https://identity.example.com/")
	t.Setenv("OIDC_AUDIENCE", "https://api.skyvisor.app")
}

func TestLoadKeepsStreamingResponsesOpen(t *testing.T) {
	validEnvironment(t)
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.WriteTimeout != 0 {
		t.Fatalf("WriteTimeout = %v, want 0 for SSE", cfg.WriteTimeout)
	}
	if cfg.OIDCIssuerURL != "https://identity.example.com/" {
		t.Fatalf("OIDCIssuerURL = %q, want exact issuer preserved", cfg.OIDCIssuerURL)
	}
}

func TestLoadRejectsInsecureOIDCIssuer(t *testing.T) {
	validEnvironment(t)
	t.Setenv("OIDC_ISSUER_URL", "http://identity.example.com")
	if _, err := Load(); err == nil {
		t.Fatal("Load() expected an error for an insecure OIDC issuer")
	}
}

func TestLoadAutoMigrateDefaultsOff(t *testing.T) {
	validEnvironment(t)
	t.Setenv("AUTO_MIGRATE", "")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.AutoMigrate {
		t.Fatal("AutoMigrate default should be false (Helm Job in production)")
	}
}

func TestLoadAutoMigrateTruthy(t *testing.T) {
	validEnvironment(t)
	t.Setenv("AUTO_MIGRATE", "true")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if !cfg.AutoMigrate {
		t.Fatal("AutoMigrate should be true when AUTO_MIGRATE=true")
	}
}
