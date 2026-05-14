package config

import "os"

const (
	defaultPort        = "8080"
	defaultDatabaseURL = "postgres://postgres:postgres@localhost:5632/logsparser?sslmode=disable"
	defaultLogLevel    = "info"
	defaultDataDir     = "data"
)

const defaultMigrationsDir = "migrations"

type Config struct {
	Port        string
	DatabaseURL string
	LogLevel    string
	DataDir     string
}

func Load() Config {
	return Config{
		Port:        getEnv("PORT", defaultPort),
		DatabaseURL: getEnv("DATABASE_URL", defaultDatabaseURL),
		LogLevel:    getEnv("LOG_LEVEL", defaultLogLevel),
		DataDir:     getEnv("DATA_DIR", defaultDataDir),
	}
}

func MigrationsDir() string {
	return getEnv("MIGRATIONS_DIR", defaultMigrationsDir)
}

func getEnv(key, fallback string) string {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	return value
}
