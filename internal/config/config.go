package config

import "os"

const (
	defaultPort        = "8080"
	defaultDatabaseURL = "postgres://postgres:postgres@localhost:5632/logoparser?sslmode=disable"
	defaultLogLevel    = "info"
	defaultDataDir     = "data"
)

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

func getEnv(key, fallback string) string {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	return value
}
