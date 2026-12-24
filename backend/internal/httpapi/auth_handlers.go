package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"gitlab.80bits.com/grokbot/registro-jornada-laboral/backend/internal/auth"
	"gitlab.80bits.com/grokbot/registro-jornada-laboral/backend/internal/db"
	"gitlab.80bits.com/grokbot/registro-jornada-laboral/backend/internal/db/sqlc"
)

type LoginRequest struct {
	Body struct {
		Email       string     `json:"email" minLength:"3" doc:"Correo electrónico de la cuenta"`
		Password    string     `json:"password" minLength:"1" doc:"Contraseña en texto plano"`
		EmployerID  *uuid.UUID `json:"employer_id,omitempty" doc:"UUID del empleador (omitir para super_admin)"`
		EmployerRFC *string    `json:"employer_rfc,omitempty" doc:"RFC del empleador (alternativa a employer_id)"`
		DeviceID    *uuid.UUID `json:"device_id,omitempty" doc:"UUID de dispositivo opcional"`
	}
}

type TokenPairBody struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	TokenType    string    `json:"token_type" example:"Bearer"`
	ExpiresAtUTC time.Time `json:"expires_at_utc"`
	User         UserBrief `json:"user"`
}

type UserBrief struct {
	ID         uuid.UUID  `json:"id"`
	Email      string     `json:"email"`
	Role       string     `json:"role"`
	Scope      string     `json:"scope"`
	EmployerID *uuid.UUID `json:"employer_id,omitempty"`
	EmployeeID *uuid.UUID `json:"employee_id,omitempty"`
}

type LoginResponse struct {
	Body TokenPairBody
}

type RefreshRequest struct {
	Body struct {
		RefreshToken string `json:"refresh_token" minLength:"10" doc:"Refresh token opaco vigente"`
	}
}

type LogoutRequest struct {
	Body struct {
		RefreshToken string `json:"refresh_token,omitempty" doc:"Refresh token a revocar"`
	}
}

type LogoutResponse struct {
	Status int
	Body   struct {
		Revoked bool `json:"revoked"`
	}
}

type MeResponse struct {
	Body struct {
		ID             uuid.UUID   `json:"id"`
		Email          string      `json:"email"`
		Role           string      `json:"role"`
		Scope          string      `json:"scope"`
		Active         bool        `json:"active"`
		EmployerID     *uuid.UUID  `json:"employer_id,omitempty"`
		EmployerStatus *string     `json:"employer_status,omitempty"`
		EmployeeID     *uuid.UUID  `json:"employee_id,omitempty"`
		WorkplaceIDs   []uuid.UUID `json:"workplace_ids,omitempty"`
	}
}

type TimeResponse struct {
	Body struct {
		ServerTimeUTC time.Time `json:"server_time_utc"`
	}
}

func (s *Server) registerAuthRoutes() {
	huma.Register(s.api, huma.Operation{
		OperationID: "post-auth-login",
		Method:      http.MethodPost,
		Path:        "/v1/auth/login",
		Summary:     "Iniciar sesión y obtener access token EdDSA + refresh token rotatorio",
		Tags:        []string{"auth"},
	}, s.handleLogin)

	huma.Register(s.api, huma.Operation{
		OperationID: "post-auth-refresh",
		Method:      http.MethodPost,
		Path:        "/v1/auth/refresh",
		Summary:     "Rotar refresh token y emitir un nuevo par de tokens",
		Tags:        []string{"auth"},
	}, s.handleRefresh)

	huma.Register(s.api, huma.Operation{
		OperationID: "post-auth-logout",
		Method:      http.MethodPost,
		Path:        "/v1/auth/logout",
		Summary:     "Cerrar sesión revocando el refresh token",
		Tags:        []string{"auth"},
	}, s.handleLogout)

	huma.Register(s.api, huma.Operation{
		OperationID: "get-auth-me",
		Method:      http.MethodGet,
		Path:        "/v1/auth/me",
		Summary:     "Consultar identidad y alcance de la sesión autenticada",
		Tags:        []string{"auth"},
	}, s.handleMe)

	huma.Register(s.api, huma.Operation{
		OperationID: "get-v1-time",
		Method:      http.MethodGet,
		Path:        "/v1/time",
		Summary:     "Obtener la hora oficial UTC del servidor para anclaje de reloj",
		Tags:        []string{"system"},
	}, s.handleTime)
}

func (s *Server) handleLogin(ctx context.Context, input *LoginRequest) (*LoginResponse, error) {
	if s.pool == nil {
		return nil, NewProblem(http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "La base de datos no está configurada.")
	}

	email := strings.TrimSpace(input.Body.Email)
	password := input.Body.Password
	if email == "" || password == "" {
		return nil, errValidation("Se requieren email y password.")
	}

	var targetEmployerID uuid.UUID
	if input.Body.EmployerID != nil && *input.Body.EmployerID != uuid.Nil {
		targetEmployerID = *input.Body.EmployerID
	} else if input.Body.EmployerRFC != nil && strings.TrimSpace(*input.Body.EmployerRFC) != "" {
		rfc := strings.TrimSpace(*input.Body.EmployerRFC)
		err := db.WithPlatformTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
			emp, err := sqlc.New(tx).GetEmployerByRFC(ctx, rfc)
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return errUnauthenticated("Credenciales inválidas.")
				}
				return err
			}
			targetEmployerID = emp.ID
			return nil
		})
		if err != nil {
			return nil, err
		}
	}

	// Si no se especificó empleador, intentar primero super_admin y después employer_admin único por correo.
	if targetEmployerID == uuid.Nil {
		var superUser *sqlc.User
		var uniqueAdminEmployerID uuid.UUID

		err := db.WithPlatformTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
			q := sqlc.New(tx)
			u, err := q.GetSuperAdminByEmail(ctx, email)
			if err == nil {
				superUser = &u
				return nil
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}

			admins, err := q.ListEmployerAdminsByEmail(ctx, email)
			if err != nil {
				return err
			}
			if len(admins) == 1 && admins[0].EmployerID.Valid {
				uniqueAdminEmployerID = admins[0].EmployerID.UUID
			}
			return nil
		})
		if err != nil {
			return nil, err
		}

		if superUser != nil {
			return s.finishLoginPlatform(ctx, *superUser, password, input.Body.DeviceID)
		}
		if uniqueAdminEmployerID == uuid.Nil {
			return nil, errUnauthenticated("Credenciales inválidas.")
		}
		targetEmployerID = uniqueAdminEmployerID
	}

	return s.finishLoginTenant(ctx, targetEmployerID, email, password, input.Body.DeviceID)
}

func (s *Server) finishLoginPlatform(ctx context.Context, u sqlc.User, password string, deviceID *uuid.UUID) (*LoginResponse, error) {
	if !u.Active || !u.PasswordHash.Valid {
		return nil, errUnauthenticated("Credenciales inválidas.")
	}
	ok, err := auth.VerifyPassword(password, u.PasswordHash.String)
	if err != nil || !ok {
		return nil, errUnauthenticated("Credenciales inválidas.")
	}

	now := s.clock.Now().UTC()
	p := auth.Principal{
		UserID: u.ID,
		Role:   u.Role,
		Scope:  auth.ScopePlatform,
	}
	if deviceID != nil && *deviceID != uuid.Nil {
		p.DeviceID = *deviceID
	}

	accessTok, exp, err := s.tokens.SignAccessToken(p)
	if err != nil {
		return nil, err
	}
	refreshRaw, refreshHash, err := auth.GenerateRefreshToken(auth.ScopePlatform, uuid.Nil)
	if err != nil {
		return nil, err
	}

	var devUUID uuid.NullUUID
	if p.DeviceID != uuid.Nil {
		devUUID = uuid.NullUUID{UUID: p.DeviceID, Valid: true}
	}

	err = db.WithPlatformTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		_, err := sqlc.New(tx).InsertRefreshSession(ctx, sqlc.InsertRefreshSessionParams{
			ID:          newUUIDv7(),
			EmployerID:  uuid.NullUUID{},
			UserID:      u.ID,
			DeviceID:    devUUID,
			TokenSha256: refreshHash,
			ExpiresAt:   pgtype.Timestamptz{Time: now.Add(s.tokens.RefreshTTL()), Valid: true},
		})
		return err
	})
	if err != nil {
		return nil, err
	}

	return &LoginResponse{
		Body: TokenPairBody{
			AccessToken:  accessTok,
			RefreshToken: refreshRaw,
			TokenType:    "Bearer",
			ExpiresAtUTC: exp,
			User: UserBrief{
				ID:    u.ID,
				Email: u.Email.String,
				Role:  u.Role,
				Scope: auth.ScopePlatform,
			},
		},
	}, nil
}

func (s *Server) finishLoginTenant(ctx context.Context, employerID uuid.UUID, email, password string, deviceID *uuid.UUID) (*LoginResponse, error) {
	var resp *LoginResponse

	err := db.WithTenantTx(ctx, s.pool, employerID, func(ctx context.Context, tx pgx.Tx) error {
		q := sqlc.New(tx)

		emp, err := q.GetEmployerByID(ctx, employerID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errUnauthenticated("Credenciales inválidas.")
			}
			return err
		}
		if emp.Status == "ARCHIVED" {
			return errTenantArchived()
		}

		u, err := q.GetTenantUserByEmail(ctx, sqlc.GetTenantUserByEmailParams{
			EmployerID: uuid.NullUUID{UUID: employerID, Valid: true},
			Lower:      email,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errUnauthenticated("Credenciales inválidas.")
			}
			return err
		}
		if !u.Active || !u.PasswordHash.Valid {
			return errUnauthenticated("Credenciales inválidas.")
		}
		ok, err := auth.VerifyPassword(password, u.PasswordHash.String)
		if err != nil || !ok {
			return errUnauthenticated("Credenciales inválidas.")
		}

		now := s.clock.Now().UTC()
		p := auth.Principal{
			UserID:     u.ID,
			EmployerID: employerID,
			Role:       u.Role,
			Scope:      auth.ScopeTenant,
		}
		if u.EmployeeID.Valid {
			p.EmployeeID = u.EmployeeID.UUID
		}
		if deviceID != nil && *deviceID != uuid.Nil {
			p.DeviceID = *deviceID
		}

		accessTok, exp, err := s.tokens.SignAccessToken(p)
		if err != nil {
			return err
		}
		refreshRaw, refreshHash, err := auth.GenerateRefreshToken(auth.ScopeTenant, employerID)
		if err != nil {
			return err
		}

		var devUUID uuid.NullUUID
		if p.DeviceID != uuid.Nil {
			devUUID = uuid.NullUUID{UUID: p.DeviceID, Valid: true}
		}

		_, err = q.InsertRefreshSession(ctx, sqlc.InsertRefreshSessionParams{
			ID:          newUUIDv7(),
			EmployerID:  uuid.NullUUID{UUID: employerID, Valid: true},
			UserID:      u.ID,
			DeviceID:    devUUID,
			TokenSha256: refreshHash,
			ExpiresAt:   pgtype.Timestamptz{Time: now.Add(s.tokens.RefreshTTL()), Valid: true},
		})
		if err != nil {
			return err
		}

		empIDCopy := employerID
		var empEmployeeID *uuid.UUID
		if u.EmployeeID.Valid {
			eid := u.EmployeeID.UUID
			empEmployeeID = &eid
		}

		resp = &LoginResponse{
			Body: TokenPairBody{
				AccessToken:  accessTok,
				RefreshToken: refreshRaw,
				TokenType:    "Bearer",
				ExpiresAtUTC: exp,
				User: UserBrief{
					ID:         u.ID,
					Email:      u.Email.String,
					Role:       u.Role,
					Scope:      auth.ScopeTenant,
					EmployerID: &empIDCopy,
					EmployeeID: empEmployeeID,
				},
			},
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return resp, nil
}

func (s *Server) handleRefresh(ctx context.Context, input *RefreshRequest) (*LoginResponse, error) {
	if s.pool == nil {
		return nil, NewProblem(http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "La base de datos no está configurada.")
	}

	parsed, err := auth.ParseRefreshToken(input.Body.RefreshToken)
	if err != nil {
		return nil, errUnauthenticated("Refresh token inválido.")
	}

	now := s.clock.Now().UTC()
	var resp *LoginResponse

	runRefresh := func(ctx context.Context, tx pgx.Tx) error {
		q := sqlc.New(tx)

		sess, err := q.GetRefreshSessionByHash(ctx, parsed.Hash)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errUnauthenticated("Refresh token inválido o revocado.")
			}
			return err
		}

		// Detección de reuso: si el token ya estaba revocado, revocamos toda la familia del usuario.
		if sess.RevokedAt.Valid {
			_ = q.RevokeAllUserRefreshSessions(ctx, sqlc.RevokeAllUserRefreshSessionsParams{
				UserID:    sess.UserID,
				RevokedAt: pgtype.Timestamptz{Time: now, Valid: true},
			})
			return errUnauthenticated("Refresh token ya utilizado; sesiones revocadas por seguridad.")
		}

		if !sess.ExpiresAt.Valid || !sess.ExpiresAt.Time.After(now) {
			return errUnauthenticated("Refresh token expirado.")
		}

		if parsed.Scope == auth.ScopeTenant {
			emp, err := q.GetEmployerByID(ctx, parsed.EmployerID)
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return errUnauthenticated("Empleador no encontrado.")
				}
				return err
			}
			if emp.Status == "ARCHIVED" {
				return errTenantArchived()
			}
		}

		u, err := q.GetUserByID(ctx, sess.UserID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errUnauthenticated("Cuenta de usuario no encontrada.")
			}
			return err
		}
		if !u.Active {
			return errUnauthenticated("La cuenta de usuario está desactivada.")
		}

		// Revocar el refresh token anterior y emitir uno nuevo (rotación atómica).
		if err := q.RevokeRefreshSession(ctx, sqlc.RevokeRefreshSessionParams{
			ID:        sess.ID,
			RevokedAt: pgtype.Timestamptz{Time: now, Valid: true},
		}); err != nil {
			return err
		}

		p := auth.Principal{
			UserID:     u.ID,
			EmployerID: parsed.EmployerID,
			Role:       u.Role,
			Scope:      parsed.Scope,
		}
		if u.EmployeeID.Valid {
			p.EmployeeID = u.EmployeeID.UUID
		}
		if sess.DeviceID.Valid {
			p.DeviceID = sess.DeviceID.UUID
		}

		accessTok, exp, err := s.tokens.SignAccessToken(p)
		if err != nil {
			return err
		}
		newRefreshRaw, newRefreshHash, err := auth.GenerateRefreshToken(parsed.Scope, parsed.EmployerID)
		if err != nil {
			return err
		}

		var empNull uuid.NullUUID
		if parsed.Scope == auth.ScopeTenant {
			empNull = uuid.NullUUID{UUID: parsed.EmployerID, Valid: true}
		}

		if _, err := q.InsertRefreshSession(ctx, sqlc.InsertRefreshSessionParams{
			ID:          newUUIDv7(),
			EmployerID:  empNull,
			UserID:      u.ID,
			DeviceID:    sess.DeviceID,
			TokenSha256: newRefreshHash,
			ExpiresAt:   pgtype.Timestamptz{Time: now.Add(s.tokens.RefreshTTL()), Valid: true},
		}); err != nil {
			return err
		}

		var empPtr *uuid.UUID
		if parsed.Scope == auth.ScopeTenant {
			idCopy := parsed.EmployerID
			empPtr = &idCopy
		}
		var eidPtr *uuid.UUID
		if u.EmployeeID.Valid {
			eidCopy := u.EmployeeID.UUID
			eidPtr = &eidCopy
		}

		resp = &LoginResponse{
			Body: TokenPairBody{
				AccessToken:  accessTok,
				RefreshToken: newRefreshRaw,
				TokenType:    "Bearer",
				ExpiresAtUTC: exp,
				User: UserBrief{
					ID:         u.ID,
					Email:      u.Email.String,
					Role:       u.Role,
					Scope:      parsed.Scope,
					EmployerID: empPtr,
					EmployeeID: eidPtr,
				},
			},
		}
		return nil
	}

	if parsed.Scope == auth.ScopePlatform {
		err = db.WithPlatformTx(ctx, s.pool, runRefresh)
	} else {
		err = db.WithTenantTx(ctx, s.pool, parsed.EmployerID, runRefresh)
	}
	if err != nil {
		// Si hubo detección de reuso (sess.RevokedAt.Valid), la transacción se revirtió;
		// aplicamos la revocación de familia fuera para que persista.
		var pe *ProblemError
		if errors.As(err, &pe) && strings.Contains(pe.Detail, "sesiones revocadas") {
			s.revokeSessionFamilyByTokenHash(ctx, parsed, now)
		}
		return nil, err
	}

	return resp, nil
}

func (s *Server) revokeSessionFamilyByTokenHash(ctx context.Context, parsed auth.ParsedRefreshToken, now time.Time) {
	fn := func(ctx context.Context, tx pgx.Tx) error {
		q := sqlc.New(tx)
		sess, err := q.GetRefreshSessionByHash(ctx, parsed.Hash)
		if err != nil {
			return nil
		}
		return q.RevokeAllUserRefreshSessions(ctx, sqlc.RevokeAllUserRefreshSessionsParams{
			UserID:    sess.UserID,
			RevokedAt: pgtype.Timestamptz{Time: now, Valid: true},
		})
	}
	if parsed.Scope == auth.ScopePlatform {
		_ = db.WithPlatformTx(ctx, s.pool, fn)
	} else {
		_ = db.WithTenantTx(ctx, s.pool, parsed.EmployerID, fn)
	}
}

func (s *Server) handleLogout(ctx context.Context, input *LogoutRequest) (*LogoutResponse, error) {
	if s.pool == nil {
		return nil, NewProblem(http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "La base de datos no está configurada.")
	}

	now := s.clock.Now().UTC()
	raw := strings.TrimSpace(input.Body.RefreshToken)

	if raw != "" {
		parsed, err := auth.ParseRefreshToken(raw)
		if err != nil {
			return nil, errUnauthenticated("Refresh token inválido.")
		}
		fn := func(ctx context.Context, tx pgx.Tx) error {
			q := sqlc.New(tx)
			sess, err := q.GetRefreshSessionByHash(ctx, parsed.Hash)
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return nil
				}
				return err
			}
			return q.RevokeRefreshSession(ctx, sqlc.RevokeRefreshSessionParams{
				ID:        sess.ID,
				RevokedAt: pgtype.Timestamptz{Time: now, Valid: true},
			})
		}
		var errTx error
		if parsed.Scope == auth.ScopePlatform {
			errTx = db.WithPlatformTx(ctx, s.pool, fn)
		} else {
			errTx = db.WithTenantTx(ctx, s.pool, parsed.EmployerID, fn)
		}
		if errTx != nil {
			return nil, errTx
		}
		resp := &LogoutResponse{Status: http.StatusOK}
		resp.Body.Revoked = true
		return resp, nil
	}

	p, err := requirePrincipal(ctx)
	if err != nil {
		return nil, err
	}

	fn := func(ctx context.Context, tx pgx.Tx) error {
		return sqlc.New(tx).RevokeAllUserRefreshSessions(ctx, sqlc.RevokeAllUserRefreshSessionsParams{
			UserID:    p.UserID,
			RevokedAt: pgtype.Timestamptz{Time: now, Valid: true},
		})
	}
	if p.Scope == auth.ScopePlatform {
		err = db.WithPlatformTx(ctx, s.pool, fn)
	} else {
		err = db.WithTenantTx(ctx, s.pool, p.EmployerID, fn)
	}
	if err != nil {
		return nil, err
	}

	resp := &LogoutResponse{Status: http.StatusOK}
	resp.Body.Revoked = true
	return resp, nil
}

func (s *Server) handleMe(ctx context.Context, _ *struct{}) (*MeResponse, error) {
	p, err := requirePrincipal(ctx)
	if err != nil {
		return nil, err
	}
	if s.pool == nil {
		return nil, NewProblem(http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "La base de datos no está configurada.")
	}

	resp := &MeResponse{}

	if p.Scope == auth.ScopePlatform {
		err = db.WithPlatformTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
			u, err := sqlc.New(tx).GetUserByID(ctx, p.UserID)
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return errUnauthenticated("Cuenta no encontrada.")
				}
				return err
			}
			if !u.Active {
				return errUnauthenticated("La cuenta está desactivada.")
			}
			resp.Body.ID = u.ID
			resp.Body.Email = u.Email.String
			resp.Body.Role = u.Role
			resp.Body.Scope = auth.ScopePlatform
			resp.Body.Active = u.Active
			return nil
		})
		if err != nil {
			return nil, err
		}
		return resp, nil
	}

	err = s.withTenantAccess(ctx, false, nil, func(ctx context.Context, tx pgx.Tx, q *sqlc.Queries, p auth.Principal, emp sqlc.Employer) error {
		u, err := q.GetUserByID(ctx, p.UserID)
		if err != nil {
			return err
		}
		scopes, err := q.ListUserScopeWorkplaceIDs(ctx, sqlc.ListUserScopeWorkplaceIDsParams{
			EmployerID: p.EmployerID,
			UserID:     p.UserID,
		})
		if err != nil {
			return err
		}

		empID := p.EmployerID
		status := emp.Status
		resp.Body.ID = u.ID
		resp.Body.Email = u.Email.String
		resp.Body.Role = u.Role
		resp.Body.Scope = auth.ScopeTenant
		resp.Body.Active = u.Active
		resp.Body.EmployerID = &empID
		resp.Body.EmployerStatus = &status
		if u.EmployeeID.Valid {
			eid := u.EmployeeID.UUID
			resp.Body.EmployeeID = &eid
		}
		if len(scopes) > 0 {
			resp.Body.WorkplaceIDs = scopes
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return resp, nil
}

func (s *Server) handleTime(ctx context.Context, _ *struct{}) (*TimeResponse, error) {
	if _, err := requirePrincipal(ctx); err != nil {
		return nil, err
	}
	resp := &TimeResponse{}
	resp.Body.ServerTimeUTC = s.clock.Now().UTC()
	return resp, nil
}
