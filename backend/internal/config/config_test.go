package config

import (
	"log/slog"
	"testing"
)

func TestLoadDefaults(t *testing.T) {
	t.Setenv("KHRONOS_HTTP_ADDR", "")
	t.Setenv("KHRONOS_DATABASE_URL", "")
	t.Setenv("DATABASE_URL", "")
	t.Setenv("KHRONOS_MIGRATION_DATABASE_URL", "")
	t.Setenv("KHRONOS_LOG_LEVEL", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() devolvió error inesperado: %v", err)
	}
	if cfg.HTTPAddr != ":8080" {
		t.Fatalf("HTTPAddr esperado :8080, obtenido %q", cfg.HTTPAddr)
	}
	if cfg.LogLevel != slog.LevelInfo {
		t.Fatalf("LogLevel esperado INFO, obtenido %v", cfg.LogLevel)
	}
}

func TestLoadOverrides(t *testing.T) {
	t.Setenv("KHRONOS_HTTP_ADDR", "127.0.0.1:9090")
	t.Setenv("KHRONOS_DATABASE_URL", "postgres://app@localhost/khronos")
	t.Setenv("KHRONOS_MIGRATION_DATABASE_URL", "postgres://owner@localhost/khronos")
	t.Setenv("KHRONOS_LOG_LEVEL", "debug")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() devolvió error inesperado: %v", err)
	}
	if cfg.HTTPAddr != "127.0.0.1:9090" {
		t.Fatalf("HTTPAddr inesperado: %q", cfg.HTTPAddr)
	}
	if cfg.DatabaseURL != "postgres://app@localhost/khronos" {
		t.Fatalf("DatabaseURL inesperado: %q", cfg.DatabaseURL)
	}
	if cfg.MigrationDatabaseURL != "postgres://owner@localhost/khronos" {
		t.Fatalf("MigrationDatabaseURL inesperado: %q", cfg.MigrationDatabaseURL)
	}
	if cfg.LogLevel != slog.LevelDebug {
		t.Fatalf("LogLevel esperado DEBUG, obtenido %v", cfg.LogLevel)
	}
}

func TestLoadInvalidLogLevel(t *testing.T) {
	t.Setenv("KHRONOS_LOG_LEVEL", "verbose")
	if _, err := Load(); err == nil {
		t.Fatal("se esperaba error con KHRONOS_LOG_LEVEL inválido")
	}
}
