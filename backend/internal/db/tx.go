package db

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrMissingEmployerID se devuelve cuando se intenta abrir una transacción de tenant sin employer_id válido.
var ErrMissingEmployerID = errors.New("se requiere un employer_id válido para abrir una transacción de tenant")

// WithPlatformTx ejecuta fn dentro de una transacción con app.current_scope = 'platform'
// y app.current_employer_id vacío (spec 01 §2.1). Al finalizar la transacción los valores
// locales se descartan automáticamente, manteniendo seguro el pool de conexiones.
func WithPlatformTx(ctx context.Context, pool *pgxpool.Pool, fn func(ctx context.Context, tx pgx.Tx) error) error {
	return withTx(ctx, pool, pgx.TxOptions{}, "platform", "", fn)
}

// WithPlatformTenantTx ejecuta fn dentro de una transacción de escritura en alcance platform
// acotada a un employer_id concreto (p. ej. alta de tenant con semillas iniciales, o registro
// atómico de sesión de soporte en platform_audit_log + audit_log del tenant).
func WithPlatformTenantTx(ctx context.Context, pool *pgxpool.Pool, employerID uuid.UUID, fn func(ctx context.Context, tx pgx.Tx) error) error {
	if employerID == uuid.Nil {
		return ErrMissingEmployerID
	}
	return withTx(ctx, pool, pgx.TxOptions{}, "platform", employerID.String(), fn)
}

// WithTenantTx ejecuta fn dentro de una transacción con app.current_scope = 'tenant'
// y app.current_employer_id fijado al empleador indicado (spec 01 §2).
func WithTenantTx(ctx context.Context, pool *pgxpool.Pool, employerID uuid.UUID, fn func(ctx context.Context, tx pgx.Tx) error) error {
	if employerID == uuid.Nil {
		return ErrMissingEmployerID
	}
	return withTx(ctx, pool, pgx.TxOptions{}, "tenant", employerID.String(), fn)
}

// WithSupportReadOnlyTx ejecuta fn dentro de una transacción de solo lectura en vista de soporte
// de plataforma acotada a un único empleador (spec 01 §2.1 regla 4).
func WithSupportReadOnlyTx(ctx context.Context, pool *pgxpool.Pool, employerID uuid.UUID, fn func(ctx context.Context, tx pgx.Tx) error) error {
	if employerID == uuid.Nil {
		return ErrMissingEmployerID
	}
	return withTx(ctx, pool, pgx.TxOptions{AccessMode: pgx.ReadOnly}, "platform", employerID.String(), fn)
}

func withTx(
	ctx context.Context,
	pool *pgxpool.Pool,
	opts pgx.TxOptions,
	scope string,
	employerID string,
	fn func(ctx context.Context, tx pgx.Tx) error,
) (err error) {
	tx, err := pool.BeginTx(ctx, opts)
	if err != nil {
		return fmt.Errorf("error iniciando transacción: %w", err)
	}
	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback(ctx)
			panic(p)
		}
		if err != nil {
			_ = tx.Rollback(ctx)
		}
	}()

	if _, err = tx.Exec(ctx, "SELECT set_config('app.current_scope', $1, true)", scope); err != nil {
		return fmt.Errorf("error fijando app.current_scope: %w", err)
	}
	if _, err = tx.Exec(ctx, "SELECT set_config('app.current_employer_id', $1, true)", employerID); err != nil {
		return fmt.Errorf("error fijando app.current_employer_id: %w", err)
	}

	if err = fn(ctx, tx); err != nil {
		return err
	}

	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("error confirmando transacción: %w", err)
	}
	return nil
}
