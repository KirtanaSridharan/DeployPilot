package config

import (
	"fmt"
	"os"
	"strconv"
)

// Config holds all configuration for the application.
// Values are read from environment variables with sensible defaults for local development.
type Config struct {
	// Server
	ServerPort string

	// PostgreSQL
	PostgresHost     string
	PostgresPort     int
	PostgresUser     string
	PostgresPassword string
	PostgresDB       string

	// MongoDB
	MongoURI string
	MongoDB  string

	// Redis
	RedisAddr string

	// JWT
	JWTSecret string
}

// Load reads configuration from environment variables.
// Every value has a default that works with our docker-compose.yml,
// so you can run locally without setting any env vars.
func Load() *Config {
	return &Config{
		ServerPort: getEnv("SERVER_PORT", "8080"),

		PostgresHost:     getEnv("POSTGRES_HOST", "localhost"),
		PostgresPort:     getEnvInt("POSTGRES_PORT", 5432),
		PostgresUser:     getEnv("POSTGRES_USER", "deploypilot"),
		PostgresPassword: getEnv("POSTGRES_PASSWORD", "deploypilot"),
		PostgresDB:       getEnv("POSTGRES_DB", "deploypilot"),

		MongoURI: getEnv("MONGO_URI", "mongodb://deploypilot:deploypilot@localhost:27017/?authSource=admin"),
		MongoDB:  getEnv("MONGO_DB", "deploypilot"),

		RedisAddr: getEnv("REDIS_ADDR", "localhost:6379"),

		JWTSecret: getEnv("JWT_SECRET", "dev-secret-change-in-production"),
	}
}

// PostgresDSN returns the PostgreSQL connection string.
func (c *Config) PostgresDSN() string {
	return fmt.Sprintf(
		"host=%s port=%d user=%s password=%s dbname=%s sslmode=disable",
		c.PostgresHost, c.PostgresPort, c.PostgresUser, c.PostgresPassword, c.PostgresDB,
	)
}

// getEnv reads an environment variable or returns a default value.
func getEnv(key, fallback string) string {
	if val, ok := os.LookupEnv(key); ok {
		return val
	}
	return fallback
}

// getEnvInt reads an environment variable as an integer or returns a default.
func getEnvInt(key string, fallback int) int {
	if val, ok := os.LookupEnv(key); ok {
		if i, err := strconv.Atoi(val); err == nil {
			return i
		}
	}
	return fallback
}
