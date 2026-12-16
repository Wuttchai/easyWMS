package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDotEnv(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte("APP_ENV=development\n"), 0600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("APP_ENV", "")
	if err := os.Unsetenv("APP_ENV"); err != nil {
		t.Fatal(err)
	}
	if err := LoadDotEnv(path); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("APP_ENV"); got != "development" {
		t.Fatalf("APP_ENV = %q, want development", got)
	}

	t.Setenv("APP_ENV", "test")
	if err := LoadDotEnv(path); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("APP_ENV"); got != "test" {
		t.Fatalf("existing APP_ENV = %q, want test", got)
	}
}

func TestLoadDotEnvMissingFile(t *testing.T) {
	if err := LoadDotEnv(filepath.Join(t.TempDir(), ".env")); err != nil {
		t.Fatalf("missing .env should be optional: %v", err)
	}
}

func TestEnvironmentValidation(t *testing.T) {
	cfg := Config{JWTSecret: "a-random-production-key-with-enough-length", DBPassword: "a-private-password", DBHost: "localhost"}
	for _, env := range []string{"", "prod", "Production"} {
		t.Setenv("APP_ENV", env)
		if cfg.Validate() == nil {
			t.Fatalf("accepted environment %q", env)
		}
	}
	t.Setenv("APP_ENV", "production")
	t.Setenv("SEED_DEMO", "false")
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	bad := cfg
	bad.JWTSecret = "easywms-demo-secret-change-me"
	if bad.Validate() == nil {
		t.Fatal("accepted default secret")
	}
	bad = cfg
	bad.DBPassword = "easywms123"
	if bad.Validate() == nil {
		t.Fatal("accepted default DB password")
	}
	bad = cfg
	bad.DBHost = "db.example.com"
	bad.DBSSLMode = "disable"
	if bad.Validate() == nil {
		t.Fatal("accepted remote plaintext DB")
	}
	bad.DBSSLMode = "verify-full"
	if err := bad.Validate(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SEED_DEMO", "true")
	if cfg.Validate() == nil {
		t.Fatal("accepted demo seed")
	}
	t.Setenv("APP_ENV", "development")
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
}
