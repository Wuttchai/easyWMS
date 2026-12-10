package config

import "testing"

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
