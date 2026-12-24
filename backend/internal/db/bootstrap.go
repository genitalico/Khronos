package db

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"gitlab.80bits.com/grokbot/registro-jornada-laboral/backend/internal/auth"
	"gitlab.80bits.com/grokbot/registro-jornada-laboral/backend/internal/db/sqlc"
)

const minBootstrapPasswordLen = 12

// BootstrapResult indica el resultado de ejecutar bootstrap-super-admin.
type BootstrapResult struct {
	Created bool
	UserID  uuid.UUID
	Email   string
}

// BootstrapSuperAdmin crea el primer super_admin de plataforma de forma idempotente (spec 01 §4.7).
// Si ya existe al menos un super_admin, termina sin cambios (Created = false).
// En la misma transacción registra la acción 'super_admin.bootstrap' en platform_audit_log.
func BootstrapSuperAdmin(ctx context.Context, pool *pgxpool.Pool, email, password string) (BootstrapResult, error) {
	cleanEmail := strings.TrimSpace(strings.ToLower(email))
	if cleanEmail == "" || !strings.Contains(cleanEmail, "@") {
		return BootstrapResult{}, errors.New("correo de bootstrap inválido (KHRONOS_BOOTSTRAP_SUPERADMIN_EMAIL)")
	}
	if len(password) < minBootstrapPasswordLen {
		return BootstrapResult{}, fmt.Errorf("la contraseña de bootstrap debe tener al menos %d caracteres", minBootstrapPasswordLen)
	}

	var result BootstrapResult
	err := WithPlatformTx(ctx, pool, func(ctx context.Context, tx pgx.Tx) error {
		q := sqlc.New(tx)

		count, err := q.CountSuperAdmins(ctx)
		if err != nil {
			return fmt.Errorf("error consultando super_admin existentes: %w", err)
		}
		if count > 0 {
			result = BootstrapResult{Created: false}
			return nil
		}

		passwordHash, err := auth.HashPassword(password)
		if err != nil {
			return fmt.Errorf("error generando hash Argon2id: %w", err)
		}

		userID, err := uuid.NewV7()
		if err != nil {
			return fmt.Errorf("error generando UUID v7 para super_admin: %w", err)
		}

		auditID, err := uuid.NewV7()
		if err != nil {
			return fmt.Errorf("error generando UUID v7 para platform_audit_log: %w", err)
		}

		created, err := q.CreateSuperAdmin(ctx, sqlc.CreateSuperAdminParams{
			ID:           userID,
			Email:        pgtype.Text{String: cleanEmail, Valid: true},
			PasswordHash: pgtype.Text{String: passwordHash, Valid: true},
		})
		if err != nil {
			return fmt.Errorf("error creando super_admin: %w", err)
		}

		metaBytes, err := json.Marshal(map[string]any{
			"email":          cleanEmail,
			"auth_mechanism": "PASSWORD",
			"source":         "cli",
		})
		if err != nil {
			return fmt.Errorf("error serializando metadata de auditoría: %w", err)
		}

		if _, err := q.InsertPlatformAuditLog(ctx, sqlc.InsertPlatformAuditLogParams{
			ID:               auditID,
			ActorUserID:      uuid.NullUUID{Valid: false},
			ActorType:        "SYSTEM",
			Action:           "super_admin.bootstrap",
			TargetEmployerID: uuid.NullUUID{Valid: false},
			TargetUserID:     uuid.NullUUID{UUID: created.ID, Valid: true},
			Reason:           pgtype.Text{String: "bootstrap inicial de super_admin por CLI", Valid: true},
			Metadata:         metaBytes,
			RequestID:        pgtype.Text{Valid: false},
			CreatedAtUtc:     pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true},
		}); err != nil {
			return fmt.Errorf("error registrando super_admin.bootstrap en platform_audit_log: %w", err)
		}

		result = BootstrapResult{
			Created: true,
			UserID:  created.ID,
			Email:   cleanEmail,
		}
		return nil
	})
	if err != nil {
		return BootstrapResult{}, err
	}
	return result, nil
}
