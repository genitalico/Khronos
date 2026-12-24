package httpapi

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"gitlab.80bits.com/grokbot/registro-jornada-laboral/backend/internal/auth"
	"gitlab.80bits.com/grokbot/registro-jornada-laboral/backend/internal/db"
	"gitlab.80bits.com/grokbot/registro-jornada-laboral/backend/internal/db/sqlc"
)

type authErrorCtxKey struct{}

// bearerAuthMiddleware extrae y valida el JWT Bearer si viene presente.
// Si no hay encabezado Authorization deja el contexto sin Principal; si viene un token inválido
// guarda el error en contexto para que los handlers protegidos respondan 401 UNAUTHENTICATED.
func (s *Server) bearerAuthMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw := strings.TrimSpace(r.Header.Get("Authorization"))
		if raw == "" {
			next.ServeHTTP(w, r)
			return
		}
		parts := strings.SplitN(raw, " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || strings.TrimSpace(parts[1]) == "" {
			ctx := context.WithValue(r.Context(), authErrorCtxKey{}, auth.ErrInvalidToken)
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}

		p, err := s.tokens.VerifyAccessToken(strings.TrimSpace(parts[1]))
		if err != nil {
			ctx := context.WithValue(r.Context(), authErrorCtxKey{}, err)
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}

		ctx := auth.WithPrincipal(r.Context(), p)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func requirePrincipal(ctx context.Context) (auth.Principal, error) {
	if err, ok := ctx.Value(authErrorCtxKey{}).(error); ok && err != nil {
		if errors.Is(err, auth.ErrExpiredToken) {
			return auth.Principal{}, errUnauthenticated("El token de acceso ha expirado.")
		}
		return auth.Principal{}, errUnauthenticated("El token de acceso es inválido.")
	}
	p, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return auth.Principal{}, errUnauthenticated("Se requiere un token Bearer válido.")
	}
	return p, nil
}

func requirePlatform(ctx context.Context) (auth.Principal, error) {
	p, err := requirePrincipal(ctx)
	if err != nil {
		return auth.Principal{}, err
	}
	if p.Scope != auth.ScopePlatform || p.Role != auth.RoleSuperAdmin {
		return auth.Principal{}, errForbidden("Esta ruta es exclusiva del rol super_admin de plataforma.")
	}
	return p, nil
}

// withTenantAccess abre una transacción RLS de tenant, verifica rol, estado de usuario activo
// y ciclo de vida del tenant (ACTIVE / SUSPENDED / ARCHIVED, spec 02 §1.1.1).
func (s *Server) withTenantAccess(
	ctx context.Context,
	writeOp bool,
	allowedRoles []string,
	fn func(ctx context.Context, tx pgx.Tx, q *sqlc.Queries, p auth.Principal, emp sqlc.Employer) error,
) error {
	p, err := requirePrincipal(ctx)
	if err != nil {
		return err
	}
	if p.Scope != auth.ScopeTenant || p.EmployerID == uuid.Nil {
		return errForbidden("Esta ruta operativa solo admite cuentas de tenant.")
	}
	if len(allowedRoles) > 0 && !slices.Contains(allowedRoles, p.Role) {
		return errForbidden("Tu rol no tiene permiso para esta operación.")
	}
	if s.pool == nil {
		return NewProblem(http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "La base de datos no está configurada.")
	}

	return db.WithTenantTx(ctx, s.pool, p.EmployerID, func(ctx context.Context, tx pgx.Tx) error {
		q := sqlc.New(tx)

		emp, err := q.GetEmployerByID(ctx, p.EmployerID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errUnauthenticated("Empleador no encontrado.")
			}
			return err
		}

		switch emp.Status {
		case "ARCHIVED":
			return errTenantArchived()
		case "SUSPENDED":
			if writeOp {
				return errTenantSuspended()
			}
		}

		u, err := q.GetUserByID(ctx, p.UserID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errUnauthenticated("Cuenta de usuario no encontrada.")
			}
			return err
		}
		if !u.Active {
			return errUnauthenticated("La cuenta de usuario está desactivada.")
		}

		return fn(ctx, tx, q, p, emp)
	})
}

func newUUIDv7() uuid.UUID {
	if id, err := uuid.NewV7(); err == nil {
		return id
	}
	return uuid.New()
}
