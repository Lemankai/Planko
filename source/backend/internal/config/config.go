package config

import (
	"fmt"
	"os"
)

// Config holds all environment-based configuration for the application.
type Config struct {
	DBHost         string
	DBPort         string
	DBName         string
	DBUser         string
	DBPassword     string
	DBSSLMode      string
	JWTSecret      string
	AdminEmail     string
	AdminPass      string
	Port           string
	SwaggerEnabled bool
}

// Load reads configuration from environment variables and validates required values.
// Returns an error naming the first missing required variable.
func Load() (*Config, error) {
	c := &Config{
		DBHost:         os.Getenv("DB_HOST"),
		DBPort:         getEnvOrDefault("DB_PORT", "5432"),
		DBName:         os.Getenv("DB_NAME"),
		DBUser:         os.Getenv("DB_USER"),
		DBPassword:     os.Getenv("DB_PASSWORD"),
		DBSSLMode:      getEnvOrDefault("DB_SSLMODE", "disable"),
		JWTSecret:      os.Getenv("JWT_SECRET"),
		AdminEmail:     os.Getenv("ADMIN_EMAIL"),
		AdminPass:      os.Getenv("ADMIN_PASSWORD"),
		Port:           getEnvOrDefault("PORT", "8080"),
		SwaggerEnabled: os.Getenv("SWAGGER_ENABLED") == "true",
	}

	required := []struct {
		name  string
		value string
	}{
		{"DB_HOST", c.DBHost},
		{"DB_NAME", c.DBName},
		{"DB_USER", c.DBUser},
		{"DB_PASSWORD", c.DBPassword},
		{"JWT_SECRET", c.JWTSecret},
		{"ADMIN_EMAIL", c.AdminEmail},
		{"ADMIN_PASSWORD", c.AdminPass},
	}

	for _, r := range required {
		if r.value == "" {
			return nil, fmt.Errorf("required env var %s is not set", r.name)
		}
	}

	return c, nil
}

// DSN returns the key=value format connection string for sqlx.
func (c *Config) DSN() string {
	return fmt.Sprintf("host=%s port=%s dbname=%s user=%s password=%s sslmode=%s",
		c.DBHost, c.DBPort, c.DBName, c.DBUser, c.DBPassword, c.DBSSLMode)
}

// MigrateDSN returns the postgres:// URL format DSN for golang-migrate.
func (c *Config) MigrateDSN() string {
	return fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=%s",
		c.DBUser, c.DBPassword, c.DBHost, c.DBPort, c.DBName, c.DBSSLMode)
}

func getEnvOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
