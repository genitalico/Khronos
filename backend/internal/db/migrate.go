package db

import (
	"context"
	"database/sql"
	"fmt"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"gitlab.80bits.com/grokbot/registro-jornada-laboral/backend/migrations"
)

// MigrateAction representa una acción soportada por el subcomando de migraciones goose.
type MigrateAction string

const (
	MigrateUp     MigrateAction = "up"
	MigrateDown   MigrateAction = "down"
	MigrateStatus MigrateAction = "status"
)

// RunMigrations ejecuta migraciones goose embebidas contra la URL de PostgreSQL indicada.
// Debe ejecutarse con el rol dueño de las tablas (khronos_owner), nunca con khronos_app.
func RunMigrations(ctx context.Context, databaseURL string, action MigrateAction) error {
	if databaseURL == "" {
		return fmt.Errorf("se requiere la URL de base de datos para migraciones (KHRONOS_MIGRATION_DATABASE_URL)")
	}

	sqlDB, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return fmt.Errorf("error abriendo conexión para migraciones: %w", err)
	}
	defer sqlDB.Close()

	if err := sqlDB.PingContext(ctx); err != nil {
		return fmt.Errorf("error conectando a PostgreSQL para migraciones: %w", err)
	}

	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations.FS)
	if err != nil {
		return fmt.Errorf("error inicializando proveedor goose: %w", err)
	}

	switch action {
	case MigrateUp:
		if _, err := provider.Up(ctx); err != nil {
			return fmt.Errorf("error aplicando migraciones goose up: %w", err)
		}
		return nil
	case MigrateDown:
		if _, err := provider.Down(ctx); err != nil {
			return fmt.Errorf("error revirtiendo migración goose down: %w", err)
		}
		return nil
	case MigrateStatus:
		statuses, err := provider.Status(ctx)
		if err != nil {
			return fmt.Errorf("error consultando estado de migraciones: %w", err)
		}
		for _, st := range statuses {
			fmt.Printf("%-10s %05d %s\n", st.State, st.Source.Version, st.Source.Path)
		}
		return nil
	default:
		return fmt.Errorf("acción de migración desconocida: %q (usa up, down o status)", action)
	}
}
