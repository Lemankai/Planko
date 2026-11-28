package config

import (
	"os"
	"strings"
	"testing"
)

var allVars = map[string]string{
	"DB_HOST":        "localhost",
	"DB_PORT":        "5432",
	"DB_NAME":        "testdb",
	"DB_USER":        "testuser",
	"DB_PASSWORD":    "testpass",
	"DB_SSLMODE":     "disable",
	"JWT_SECRET":     "testjwtsecret",
	"ADMIN_EMAIL":    "admin@test.com",
	"ADMIN_PASSWORD": "adminpass",
	"PORT":           "8080",
}

func setEnv(vars map[string]string) {
	for k, v := range vars {
		os.Setenv(k, v)
	}
}

func clearEnv() {
	keys := []string{
		"DB_HOST", "DB_PORT", "DB_NAME", "DB_USER", "DB_PASSWORD",
		"DB_SSLMODE", "JWT_SECRET", "ADMIN_EMAIL", "ADMIN_PASSWORD", "PORT",
	}
	for _, k := range keys {
		os.Unsetenv(k)
	}
}

func TestLoad_AllSet(t *testing.T) {
	clearEnv()
	setEnv(allVars)
	defer clearEnv()

	cfg, err := Load()
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if cfg == nil {
		t.Fatal("expected non-nil Config")
	}
	if cfg.DBHost != "localhost" {
		t.Errorf("DBHost = %q, want %q", cfg.DBHost, "localhost")
	}
	if cfg.DBName != "testdb" {
		t.Errorf("DBName = %q, want %q", cfg.DBName, "testdb")
	}
	if cfg.DBUser != "testuser" {
		t.Errorf("DBUser = %q, want %q", cfg.DBUser, "testuser")
	}
	if cfg.DBPassword != "testpass" {
		t.Errorf("DBPassword = %q, want %q", cfg.DBPassword, "testpass")
	}
	if cfg.JWTSecret != "testjwtsecret" {
		t.Errorf("JWTSecret = %q, want %q", cfg.JWTSecret, "testjwtsecret")
	}
	if cfg.AdminEmail != "admin@test.com" {
		t.Errorf("AdminEmail = %q, want %q", cfg.AdminEmail, "admin@test.com")
	}
	if cfg.AdminPass != "adminpass" {
		t.Errorf("AdminPass = %q, want %q", cfg.AdminPass, "adminpass")
	}
}

func TestLoad_MissingRequired(t *testing.T) {
	requiredVars := []string{
		"DB_HOST", "DB_NAME", "DB_USER", "DB_PASSWORD",
		"JWT_SECRET", "ADMIN_EMAIL", "ADMIN_PASSWORD",
	}

	for _, missing := range requiredVars {
		t.Run("missing_"+missing, func(t *testing.T) {
			clearEnv()
			// Set all vars except the one being tested
			for k, v := range allVars {
				if k != missing {
					os.Setenv(k, v)
				}
			}
			defer clearEnv()

			_, err := Load()
			if err == nil {
				t.Fatalf("expected error for missing %s, got nil", missing)
			}
			if !strings.Contains(err.Error(), missing) {
				t.Errorf("expected error to contain %q, got: %v", missing, err)
			}
		})
	}
}

func TestLoad_Defaults(t *testing.T) {
	clearEnv()
	setEnv(allVars)
	// Remove optional vars to test defaults
	os.Unsetenv("DB_PORT")
	os.Unsetenv("DB_SSLMODE")
	os.Unsetenv("PORT")
	defer clearEnv()

	cfg, err := Load()
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if cfg.DBPort != "5432" {
		t.Errorf("DBPort default = %q, want %q", cfg.DBPort, "5432")
	}
	if cfg.DBSSLMode != "disable" {
		t.Errorf("DBSSLMode default = %q, want %q", cfg.DBSSLMode, "disable")
	}
	if cfg.Port != "8080" {
		t.Errorf("Port default = %q, want %q", cfg.Port, "8080")
	}
}

func TestDSN(t *testing.T) {
	cfg := &Config{
		DBHost:     "localhost",
		DBPort:     "5432",
		DBName:     "testdb",
		DBUser:     "testuser",
		DBPassword: "testpass",
		DBSSLMode:  "disable",
	}
	expected := "host=localhost port=5432 dbname=testdb user=testuser password=testpass sslmode=disable"
	got := cfg.DSN()
	if got != expected {
		t.Errorf("DSN() = %q, want %q", got, expected)
	}
}

func TestMigrateDSN(t *testing.T) {
	cfg := &Config{
		DBHost:     "localhost",
		DBPort:     "5432",
		DBName:     "testdb",
		DBUser:     "testuser",
		DBPassword: "testpass",
		DBSSLMode:  "disable",
	}
	expected := "postgres://testuser:testpass@localhost:5432/testdb?sslmode=disable"
	got := cfg.MigrateDSN()
	if got != expected {
		t.Errorf("MigrateDSN() = %q, want %q", got, expected)
	}
}
