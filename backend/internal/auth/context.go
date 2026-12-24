package auth

import (
	"context"

	"github.com/google/uuid"
)

const (
	ScopePlatform = "platform"
	ScopeTenant   = "tenant"
	ScopeSupport  = "support"

	RoleSuperAdmin    = "super_admin"
	RoleEmployerAdmin = "employer_admin"
	RoleHRReviewer    = "hr_reviewer"
	RoleSupervisor    = "supervisor"
	RoleEmployee      = "employee"
	RoleKioskDevice   = "kiosk_device"
)

// Principal representa la identidad autenticada extraída del access token JWT.
type Principal struct {
	UserID     uuid.UUID
	EmployerID uuid.UUID // uuid.Nil para super_admin
	EmployeeID uuid.UUID // uuid.Nil si no aplica
	DeviceID   uuid.UUID // uuid.Nil si no aplica
	Role       string
	Scope      string
	TokenID    string
}

type principalCtxKey struct{}

// WithPrincipal adjunta el Principal autenticado al contexto.
func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, principalCtxKey{}, p)
}

// PrincipalFromContext devuelve el Principal del contexto si existe.
func PrincipalFromContext(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalCtxKey{}).(Principal)
	return p, ok
}
