package db

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"gitlab.80bits.com/grokbot/registro-jornada-laboral/backend/internal/db/sqlc"
)

// NewPool abre un pool pgx/v5 contra PostgreSQL y verifica conectividad inicial.
func NewPool(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	if databaseURL == "" {
		return nil, fmt.Errorf("se requiere la URL de conexión a PostgreSQL")
	}

	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("error analizando URL de PostgreSQL: %w", err)
	}

	cfg.MaxConns = 16
	cfg.MinConns = 1
	cfg.MaxConnLifetime = 30 * time.Minute
	cfg.MaxConnIdleTime = 5 * time.Minute

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("error creando pool de PostgreSQL: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("error conectando a PostgreSQL: %w", err)
	}

	return pool, nil
}

// HealthCheck verifica que el pool responde a consultas SQL simples.
func HealthCheck(ctx context.Context, pool *pgxpool.Pool) error {
	q := sqlc.New(pool)
	ok, err := q.Ping(ctx)
	if err != nil {
		return err
	}
	if ok != 1 {
		return fmt.Errorf("respuesta inesperada de Ping: %d", ok)
	}
	return nil
}
