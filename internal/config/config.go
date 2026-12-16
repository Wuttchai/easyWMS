package config

import (
	"fmt"
	"os"
	"strings"

	"github.com/joho/godotenv"
)

func LoadDotEnv(path string) error {
	if err := godotenv.Load(path); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("load environment file %q: %w", path, err)
	}
	return nil
}

func (c Config) Validate() error {
	env := os.Getenv("APP_ENV")
	if env != "production" && env != "development" && env != "test" {
		return fmt.Errorf("APP_ENV must be explicitly set to production, development or test")
	}
	if env != "production" {
		return nil
	}
	if len(c.JWTSecret) < 32 || strings.Contains(c.JWTSecret, "demo") {
		return fmt.Errorf("production requires a random JWT_SECRET of at least 32 characters")
	}
	if c.DBPassword == "easywms123" || c.DBPassword == "" {
		return fmt.Errorf("production requires a non-default database password")
	}
	if os.Getenv("SEED_DEMO") == "true" {
		return fmt.Errorf("demo seeding is forbidden in production")
	}
	if c.DBHost != "localhost" && c.DBHost != "127.0.0.1" && c.DBHost != "::1" && c.DBSSLMode != "verify-full" {
		return fmt.Errorf("remote production database requires DB_SSLMODE=verify-full")
	}
	return nil
}

type Config struct{ AppHost, AppPort, DBHost, DBPort, DBName, DBUser, DBPassword, DBSSLMode, JWTSecret string }

func Load() Config {
	return Config{AppHost: getEnv("APP_HOST", "127.0.0.1"), AppPort: getEnv("APP_PORT", "8080"), DBHost: getEnv("DB_HOST", "localhost"), DBPort: getEnv("DB_PORT", "5432"), DBName: getEnv("DB_NAME", "easywms"), DBUser: getEnv("DB_USER", "easywms"), DBPassword: getEnv("DB_PASSWORD", "easywms123"), DBSSLMode: getEnv("DB_SSLMODE", "disable"), JWTSecret: getEnv("JWT_SECRET", "easywms-demo-secret-change-me")}
}
func getEnv(k, f string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return f
}
