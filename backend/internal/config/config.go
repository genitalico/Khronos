package config

import (
	"fmt"
	"log/slog"
	"os"
	"strings"
)

// Config contiene la configuración en tiempo de ejecución del binario Khronos.
type Config struct {
	HTTPAddr             string
	DatabaseURL          string
	MigrationDatabaseURL string
	LogLevel             slog.Level
}

// Load lee la configuración desde variables de entorno con valores por defecto seguros para desarrollo.
func Load() (Config, error) {
	addr := getEnvOrDefault("KHRONOS_HTTP_ADDR", ":8080")
	dbURL := os.Getenv("KHRONOS_DATABASE_URL")
	if dbURL == "" {
		dbURL = os.Getenv("DATABASE_URL")
	}
	migURL := os.Getenv("KHRONOS_MIGRATION_DATABASE_URL")
	if migURL == "" {
		migURL = dbURL
	}

	level, err := parseLogLevel(getEnvOrDefault("KHRONOS_LOG_LEVEL", "info"))
	if err != nil {
		return Config{}, err
	}

	return Config{
		HTTPAddr:             addr,
		DatabaseURL:          dbURL,
		MigrationDatabaseURL: migURL,
		LogLevel:             level,
	}, nil
}

func getEnvOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func parseLogLevel(raw string) (slog.Level, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "debug":
		return slog.LevelDebug, nil
	case "info", "":
		return slog.LevelInfo, nil
	case "warn", "warning":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return slog.LevelInfo, fmt.Errorf("nivel de log no válido: %q", raw)
	}
}
