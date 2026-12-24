package httpapi

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"gitlab.80bits.com/grokbot/registro-jornada-laboral/backend/internal/auth"
	"gitlab.80bits.com/grokbot/registro-jornada-laboral/backend/internal/db/sqlc"
)

type DeviceDTO struct {
	ID                uuid.UUID  `json:"id"`
	EmployerID        uuid.UUID  `json:"employer_id"`
	Kind              string     `json:"kind"`
	EmployeeID        *uuid.UUID `json:"employee_id,omitempty"`
	WorkplaceID       *uuid.UUID `json:"workplace_id,omitempty"`
	Platform          *string    `json:"platform,omitempty"`
	LastServerTimeUTC *time.Time `json:"last_server_time_utc,omitempty"`
	RevokedAt         *time.Time `json:"revoked_at,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
}

type IncidentTypeDTO struct {
	ID         uuid.UUID `json:"id"`
	EmployerID uuid.UUID `json:"employer_id"`
	Code       string    `json:"code"`
	Name       string    `json:"name"`
	IsSystem   bool      `json:"is_system"`
	Active     bool      `json:"active"`
}

type HolidayDTO struct {
	ID          uuid.UUID `json:"id"`
	EmployerID  uuid.UUID `json:"employer_id"`
	HolidayDate string    `json:"holiday_date"`
	Name        string    `json:"name"`
}

type DisputePolicyDTO struct {
	EmployerID    uuid.UUID `json:"employer_id"`
	WindowDays    int32     `json:"window_days"`
	DayCount      string    `json:"day_count"`
	ApproverRoles []string  `json:"approver_roles"`
	LatePolicy    string    `json:"late_policy"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type TenantUserDTO struct {
	ID            uuid.UUID   `json:"id"`
	EmployerID    uuid.UUID   `json:"employer_id"`
	EmployeeID    *uuid.UUID  `json:"employee_id,omitempty"`
	Email         string      `json:"email"`
	Role          string      `json:"role"`
	AuthMechanism string      `json:"auth_mechanism"`
	Active        bool        `json:"active"`
	WorkplaceIDs  []uuid.UUID `json:"workplace_ids,omitempty"`
	CreatedAt     time.Time   `json:"created_at"`
}

// --- Requests / Responses ---

type ListDevicesResponse struct {
	Body struct {
		Items []DeviceDTO `json:"items"`
	}
}

type CreateDeviceRequest struct {
	Body struct {
		Kind        string     `json:"kind" enum:"MOBILE,KIOSK,WEB"`
		EmployeeID  *uuid.UUID `json:"employee_id,omitempty"`
		WorkplaceID *uuid.UUID `json:"workplace_id,omitempty"`
		Platform    *string    `json:"platform,omitempty" enum:"ANDROID,IOS,WEB"`
		PublicKeyB64 *string   `json:"public_key_b64,omitempty"`
	}
}

type DeviceResponse struct {
	Status int
	Body   DeviceDTO
}

type RevokeDeviceRequest struct {
	ID uuid.UUID `path:"id"`
}

type ListIncidentTypesResponse struct {
	Body struct {
		Items []IncidentTypeDTO `json:"items"`
	}
}

type CreateIncidentTypeRequest struct {
	Body struct {
		Code string `json:"code"`
		Name string `json:"name"`
	}
}

type IncidentTypeResponse struct {
	Status int
	Body   IncidentTypeDTO
}

type PatchIncidentTypeRequest struct {
	ID   uuid.UUID `path:"id"`
	Body struct {
		Name   *string `json:"name,omitempty"`
		Active *bool   `json:"active,omitempty"`
	}
}

type ListHolidaysResponse struct {
	Body struct {
		Items []HolidayDTO `json:"items"`
	}
}

type CreateHolidayRequest struct {
	Body struct {
		HolidayDate string `json:"holiday_date"`
		Name        string `json:"name"`
	}
}

type HolidayResponse struct {
	Status int
	Body   HolidayDTO
}

type DeleteHolidayRequest struct {
	ID uuid.UUID `path:"id"`
}

type DeleteHolidayResponse struct {
	Body struct {
		Deleted bool      `json:"deleted"`
		ID      uuid.UUID `json:"id"`
	}
}

type DisputePolicyResponse struct {
	Body DisputePolicyDTO
}

type PutDisputePolicyRequest struct {
	Body struct {
		WindowDays    int32    `json:"window_days"`
		DayCount      string   `json:"day_count" enum:"CALENDAR,BUSINESS"`
		ApproverRoles []string `json:"approver_roles"`
		LatePolicy    string   `json:"late_policy" enum:"ALLOW_FLAGGED,REQUIRE_ADMIN_OVERRIDE,REJECT"`
	}
}

type ListTenantUsersResponse struct {
	Body struct {
		Items []TenantUserDTO `json:"items"`
	}
}

type CreateTenantUserRequest struct {
	Body struct {
		Email         string      `json:"email"`
		Password      *string     `json:"password,omitempty"`
		Role          string      `json:"role" enum:"employer_admin,hr_reviewer,supervisor,employee"`
		EmployeeID    *uuid.UUID  `json:"employee_id,omitempty"`
		AuthMechanism *string     `json:"auth_mechanism,omitempty" enum:"PASSWORD,MOBILE_DEVICE,VERIFICATION_CODE,DIGITAL_CERTIFICATE,PASSKEY,CARD"`
		WorkplaceIDs  []uuid.UUID `json:"workplace_ids,omitempty"`
	}
}

type TenantUserResponse struct {
	Status int
	Body   TenantUserDTO
}

type PatchTenantUserRequest struct {
	ID   uuid.UUID `path:"id"`
	Body struct {
		Role       *string    `json:"role,omitempty" enum:"employer_admin,hr_reviewer,supervisor,employee"`
		Active     *bool      `json:"active,omitempty"`
		EmployeeID *uuid.UUID `json:"employee_id,omitempty"`
	}
}

type PutUserScopesRequest struct {
	ID   uuid.UUID `path:"id"`
	Body struct {
		WorkplaceIDs []uuid.UUID `json:"workplace_ids"`
	}
}

type PutUserScopesResponse struct {
	Body struct {
		UserID       uuid.UUID   `json:"user_id"`
		WorkplaceIDs []uuid.UUID `json:"workplace_ids"`
	}
}

func (s *Server) registerOrgCatalogRoutes() {
	// Devices
	huma.Register(s.api, huma.Operation{
		OperationID: "get-devices",
		Method:      http.MethodGet,
		Path:        "/v1/devices",
		Summary:     "Listar dispositivos y kioscos autorizados",
		Tags:        []string{"organization"},
	}, s.handleListDevices)

	huma.Register(s.api, huma.Operation{
		OperationID:   "post-devices",
		Method:        http.MethodPost,
		Path:          "/v1/devices",
		Summary:       "Registrar un dispositivo móvil, web o kiosco",
		Tags:          []string{"organization"},
		DefaultStatus: http.StatusCreated,
	}, s.handleCreateDevice)

	huma.Register(s.api, huma.Operation{
		OperationID: "post-device-revoke",
		Method:      http.MethodPost,
		Path:        "/v1/devices/{id}/revoke",
		Summary:     "Revocar un dispositivo o kiosco",
		Tags:        []string{"organization"},
	}, s.handleRevokeDevice)

	// Incident types
	huma.Register(s.api, huma.Operation{
		OperationID: "get-incident-types",
		Method:      http.MethodGet,
		Path:        "/v1/incident-types",
		Summary:     "Listar catálogo de tipos de incidencia",
		Tags:        []string{"organization"},
	}, s.handleListIncidentTypes)

	huma.Register(s.api, huma.Operation{
		OperationID:   "post-incident-types",
		Method:        http.MethodPost,
		Path:          "/v1/incident-types",
		Summary:       "Agregar un tipo de incidencia personalizado al catálogo del tenant",
		Tags:          []string{"organization"},
		DefaultStatus: http.StatusCreated,
	}, s.handleCreateIncidentType)

	huma.Register(s.api, huma.Operation{
		OperationID: "patch-incident-type",
		Method:      http.MethodPatch,
		Path:        "/v1/incident-types/{id}",
		Summary:     "Actualizar nombre o estado de un tipo de incidencia",
		Tags:        []string{"organization"},
	}, s.handlePatchIncidentType)

	// Holidays
	huma.Register(s.api, huma.Operation{
		OperationID: "get-employer-holidays",
		Method:      http.MethodGet,
		Path:        "/v1/employer/holidays",
		Summary:     "Listar días inhábiles configurados para el empleador",
		Tags:        []string{"organization"},
	}, s.handleListHolidays)

	huma.Register(s.api, huma.Operation{
		OperationID:   "post-employer-holidays",
		Method:        http.MethodPost,
		Path:          "/v1/employer/holidays",
		Summary:       "Agregar un día inhábil al calendario del empleador",
		Tags:          []string{"organization"},
		DefaultStatus: http.StatusCreated,
	}, s.handleCreateHoliday)

	huma.Register(s.api, huma.Operation{
		OperationID: "delete-employer-holiday",
		Method:      http.MethodDelete,
		Path:        "/v1/employer/holidays/{id}",
		Summary:     "Eliminar un día inhábil del calendario de configuración",
		Tags:        []string{"organization"},
	}, s.handleDeleteHoliday)

	// Dispute policy
	huma.Register(s.api, huma.Operation{
		OperationID: "get-employer-dispute-policy",
		Method:      http.MethodGet,
		Path:        "/v1/employer/dispute-policy",
		Summary:     "Consultar política de aclaraciones del empleador (ventana 15 días)",
		Tags:        []string{"organization"},
	}, s.handleGetDisputePolicy)

	huma.Register(s.api, huma.Operation{
		OperationID: "put-employer-dispute-policy",
		Method:      http.MethodPut,
		Path:        "/v1/employer/dispute-policy",
		Summary:     "Actualizar política de aclaraciones del empleador",
		Tags:        []string{"organization"},
	}, s.handlePutDisputePolicy)

	// Tenant users & scopes
	huma.Register(s.api, huma.Operation{
		OperationID: "get-users",
		Method:      http.MethodGet,
		Path:        "/v1/users",
		Summary:     "Listar cuentas de usuario del tenant",
		Tags:        []string{"organization"},
	}, s.handleListTenantUsers)

	huma.Register(s.api, huma.Operation{
		OperationID:   "post-users",
		Method:        http.MethodPost,
		Path:          "/v1/users",
		Summary:       "Crear una cuenta de usuario del tenant",
		Tags:          []string{"organization"},
		DefaultStatus: http.StatusCreated,
	}, s.handleCreateTenantUser)

	huma.Register(s.api, huma.Operation{
		OperationID: "patch-user",
		Method:      http.MethodPatch,
		Path:        "/v1/users/{id}",
		Summary:     "Actualizar rol o estado activo de una cuenta del tenant",
		Tags:        []string{"organization"},
	}, s.handlePatchTenantUser)

	huma.Register(s.api, huma.Operation{
		OperationID: "put-user-scopes",
		Method:      http.MethodPut,
		Path:        "/v1/users/{id}/scopes",
		Summary:     "Reemplazar el alcance de centros de trabajo (user_scopes) de un supervisor",
		Tags:        []string{"organization"},
	}, s.handlePutUserScopes)
}

func (s *Server) handleListDevices(ctx context.Context, _ *struct{}) (*ListDevicesResponse, error) {
	var items []DeviceDTO
	err := s.withTenantAccess(ctx, false, rolesEmployerAdminOnly, func(ctx context.Context, tx pgx.Tx, q *sqlc.Queries, p auth.Principal, _ sqlc.Employer) error {
		rows, err := q.ListDevices(ctx, p.EmployerID)
		if err != nil {
			return err
		}
		items = make([]DeviceDTO, 0, len(rows))
		for _, d := range rows {
			items = append(items, toDeviceDTO(d))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	resp := &ListDevicesResponse{}
	resp.Body.Items = items
	return resp, nil
}

func (s *Server) handleCreateDevice(ctx context.Context, input *CreateDeviceRequest) (*DeviceResponse, error) {
	var pubKey []byte
	if input.Body.PublicKeyB64 != nil && strings.TrimSpace(*input.Body.PublicKeyB64) != "" {
		b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(*input.Body.PublicKeyB64))
		if err != nil {
			return nil, errValidation("public_key_b64 debe ser base64 válido.")
		}
		pubKey = b
	}
	var empID, wpID uuid.NullUUID
	if input.Body.EmployeeID != nil && *input.Body.EmployeeID != uuid.Nil {
		empID = uuid.NullUUID{UUID: *input.Body.EmployeeID, Valid: true}
	}
	if input.Body.WorkplaceID != nil && *input.Body.WorkplaceID != uuid.Nil {
		wpID = uuid.NullUUID{UUID: *input.Body.WorkplaceID, Valid: true}
	}

	var out DeviceDTO
	err := s.withTenantAccess(ctx, true, rolesEmployerAdminOnly, func(ctx context.Context, tx pgx.Tx, q *sqlc.Queries, p auth.Principal, _ sqlc.Employer) error {
		d, err := q.CreateDevice(ctx, sqlc.CreateDeviceParams{
			ID:          newUUIDv7(),
			EmployerID:  p.EmployerID,
			Kind:        input.Body.Kind,
			EmployeeID:  empID,
			WorkplaceID: wpID,
			PublicKey:   pubKey,
			Platform:    toPgText(input.Body.Platform),
		})
		if err != nil {
			return err
		}
		out = toDeviceDTO(d)
		return s.writeTenantAudit(ctx, q, p, "device.create", "device", d.ID, nil, out)
	})
	if err != nil {
		return nil, err
	}
	return &DeviceResponse{Status: http.StatusCreated, Body: out}, nil
}

func (s *Server) handleRevokeDevice(ctx context.Context, input *RevokeDeviceRequest) (*DeviceResponse, error) {
	var out DeviceDTO
	err := s.withTenantAccess(ctx, true, rolesEmployerAdminOnly, func(ctx context.Context, tx pgx.Tx, q *sqlc.Queries, p auth.Principal, _ sqlc.Employer) error {
		cur, err := q.GetDeviceByID(ctx, sqlc.GetDeviceByIDParams{
			EmployerID: p.EmployerID,
			ID:         input.ID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errNotFound("Dispositivo no encontrado.")
			}
			return err
		}
		if cur.RevokedAt.Valid {
			out = toDeviceDTO(cur)
			return nil
		}
		revoked, err := q.RevokeDevice(ctx, sqlc.RevokeDeviceParams{
			EmployerID: p.EmployerID,
			ID:         cur.ID,
			RevokedAt:  pgtype.Timestamptz{Time: s.clock.Now().UTC(), Valid: true},
		})
		if err != nil {
			return err
		}
		out = toDeviceDTO(revoked)
		return s.writeTenantAudit(ctx, q, p, "device.revoke", "device", cur.ID, toDeviceDTO(cur), out)
	})
	if err != nil {
		return nil, err
	}
	return &DeviceResponse{Status: http.StatusOK, Body: out}, nil
}

func (s *Server) handleListIncidentTypes(ctx context.Context, _ *struct{}) (*ListIncidentTypesResponse, error) {
	var items []IncidentTypeDTO
	err := s.withTenantAccess(ctx, false, rolesAllTenant, func(ctx context.Context, tx pgx.Tx, q *sqlc.Queries, p auth.Principal, _ sqlc.Employer) error {
		rows, err := q.ListIncidentTypes(ctx, p.EmployerID)
		if err != nil {
			return err
		}
		items = make([]IncidentTypeDTO, 0, len(rows))
		for _, r := range rows {
			items = append(items, toIncidentTypeDTO(r))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	resp := &ListIncidentTypesResponse{}
	resp.Body.Items = items
	return resp, nil
}

func (s *Server) handleCreateIncidentType(ctx context.Context, input *CreateIncidentTypeRequest) (*IncidentTypeResponse, error) {
	code := strings.ToUpper(strings.TrimSpace(input.Body.Code))
	name := strings.TrimSpace(input.Body.Name)
	if code == "" || name == "" {
		return nil, errValidation("code y name son obligatorios.")
	}

	var out IncidentTypeDTO
	err := s.withTenantAccess(ctx, true, rolesEmployerAdminOnly, func(ctx context.Context, tx pgx.Tx, q *sqlc.Queries, p auth.Principal, _ sqlc.Employer) error {
		it, err := q.CreateIncidentType(ctx, sqlc.CreateIncidentTypeParams{
			ID:         newUUIDv7(),
			EmployerID: p.EmployerID,
			Code:       code,
			Name:       name,
		})
		if err != nil {
			if isUniqueViolation(err) {
				return errConflict(CodeConflict, "Ya existe un tipo de incidencia con ese código.")
			}
			return err
		}
		out = toIncidentTypeDTO(it)
		return s.writeTenantAudit(ctx, q, p, "incident_type.create", "incident_type", it.ID, nil, out)
	})
	if err != nil {
		return nil, err
	}
	return &IncidentTypeResponse{Status: http.StatusCreated, Body: out}, nil
}

func (s *Server) handlePatchIncidentType(ctx context.Context, input *PatchIncidentTypeRequest) (*IncidentTypeResponse, error) {
	var out IncidentTypeDTO
	err := s.withTenantAccess(ctx, true, rolesEmployerAdminOnly, func(ctx context.Context, tx pgx.Tx, q *sqlc.Queries, p auth.Principal, _ sqlc.Employer) error {
		cur, err := q.GetIncidentTypeByID(ctx, sqlc.GetIncidentTypeByIDParams{
			EmployerID: p.EmployerID,
			ID:         input.ID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errNotFound("Tipo de incidencia no encontrado.")
			}
			return err
		}
		if cur.IsSystem && input.Body.Active != nil && !*input.Body.Active {
			return errValidation("Los tipos de incidencia base del sistema (STPS Segunda VIII) no se pueden desactivar.")
		}
		before := toIncidentTypeDTO(cur)
		name := cur.Name
		if input.Body.Name != nil {
			n := strings.TrimSpace(*input.Body.Name)
			if n == "" {
				return errValidation("name no puede quedar vacío.")
			}
			name = n
		}
		active := cur.Active
		if input.Body.Active != nil {
			active = *input.Body.Active
		}

		updated, err := q.UpdateIncidentType(ctx, sqlc.UpdateIncidentTypeParams{
			EmployerID: p.EmployerID,
			ID:         cur.ID,
			Name:       name,
			Active:     active,
		})
		if err != nil {
			return err
		}
		out = toIncidentTypeDTO(updated)
		return s.writeTenantAudit(ctx, q, p, "incident_type.update", "incident_type", cur.ID, before, out)
	})
	if err != nil {
		return nil, err
	}
	return &IncidentTypeResponse{Status: http.StatusOK, Body: out}, nil
}

func (s *Server) handleListHolidays(ctx context.Context, _ *struct{}) (*ListHolidaysResponse, error) {
	var items []HolidayDTO
	err := s.withTenantAccess(ctx, false, rolesAdminHRSup, func(ctx context.Context, tx pgx.Tx, q *sqlc.Queries, p auth.Principal, _ sqlc.Employer) error {
		rows, err := q.ListHolidays(ctx, p.EmployerID)
		if err != nil {
			return err
		}
		items = make([]HolidayDTO, 0, len(rows))
		for _, h := range rows {
			items = append(items, toHolidayDTO(h))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	resp := &ListHolidaysResponse{}
	resp.Body.Items = items
	return resp, nil
}

func (s *Server) handleCreateHoliday(ctx context.Context, input *CreateHolidayRequest) (*HolidayResponse, error) {
	dt, err := parsePgDate(input.Body.HolidayDate)
	if err != nil {
		return nil, errValidation("holiday_date debe tener formato YYYY-MM-DD.")
	}
	name := strings.TrimSpace(input.Body.Name)
	if name == "" {
		return nil, errValidation("name es obligatorio.")
	}

	var out HolidayDTO
	err = s.withTenantAccess(ctx, true, rolesEmployerAdminOnly, func(ctx context.Context, tx pgx.Tx, q *sqlc.Queries, p auth.Principal, _ sqlc.Employer) error {
		h, err := q.CreateHoliday(ctx, sqlc.CreateHolidayParams{
			ID:          newUUIDv7(),
			EmployerID:  p.EmployerID,
			HolidayDate: dt,
			Name:        name,
		})
		if err != nil {
			if isUniqueViolation(err) {
				return errConflict(CodeConflict, "Ya existe un día inhábil configurado en esa fecha.")
			}
			return err
		}
		out = toHolidayDTO(h)
		return s.writeTenantAudit(ctx, q, p, "holiday.create", "holiday", h.ID, nil, out)
	})
	if err != nil {
		return nil, err
	}
	return &HolidayResponse{Status: http.StatusCreated, Body: out}, nil
}

func (s *Server) handleDeleteHoliday(ctx context.Context, input *DeleteHolidayRequest) (*DeleteHolidayResponse, error) {
	err := s.withTenantAccess(ctx, true, rolesEmployerAdminOnly, func(ctx context.Context, tx pgx.Tx, q *sqlc.Queries, p auth.Principal, _ sqlc.Employer) error {
		deleted, err := q.DeleteHoliday(ctx, sqlc.DeleteHolidayParams{
			EmployerID: p.EmployerID,
			ID:         input.ID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errNotFound("Día inhábil no encontrado.")
			}
			return err
		}
		return s.writeTenantAudit(ctx, q, p, "holiday.delete", "holiday", deleted.ID, toHolidayDTO(deleted), nil)
	})
	if err != nil {
		return nil, err
	}
	resp := &DeleteHolidayResponse{}
	resp.Body.Deleted = true
	resp.Body.ID = input.ID
	return resp, nil
}

func (s *Server) handleGetDisputePolicy(ctx context.Context, _ *struct{}) (*DisputePolicyResponse, error) {
	var out DisputePolicyDTO
	err := s.withTenantAccess(ctx, false, rolesAdminAndHR, func(ctx context.Context, tx pgx.Tx, q *sqlc.Queries, p auth.Principal, _ sqlc.Employer) error {
		dp, err := q.GetEmployerDisputePolicy(ctx, p.EmployerID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errNotFound("Política de aclaraciones no encontrada.")
			}
			return err
		}
		out = toDisputePolicyDTO(dp)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &DisputePolicyResponse{Body: out}, nil
}

func (s *Server) handlePutDisputePolicy(ctx context.Context, input *PutDisputePolicyRequest) (*DisputePolicyResponse, error) {
	if input.Body.WindowDays < 1 {
		return nil, errValidation("window_days debe ser al menos 1.")
	}
	if len(input.Body.ApproverRoles) == 0 {
		return nil, errValidation("approver_roles debe incluir al menos un rol aprobador.")
	}
	for _, r := range input.Body.ApproverRoles {
		if !slices.Contains([]string{auth.RoleEmployerAdmin, auth.RoleHRReviewer, auth.RoleSupervisor}, r) {
			return nil, errValidation("Rol aprobador inválido: " + r)
		}
	}

	var out DisputePolicyDTO
	err := s.withTenantAccess(ctx, true, rolesEmployerAdminOnly, func(ctx context.Context, tx pgx.Tx, q *sqlc.Queries, p auth.Principal, _ sqlc.Employer) error {
		var before any
		if cur, err := q.GetEmployerDisputePolicy(ctx, p.EmployerID); err == nil {
			before = toDisputePolicyDTO(cur)
		}
		dp, err := q.UpsertEmployerDisputePolicy(ctx, sqlc.UpsertEmployerDisputePolicyParams{
			EmployerID:    p.EmployerID,
			WindowDays:    input.Body.WindowDays,
			DayCount:      input.Body.DayCount,
			ApproverRoles: input.Body.ApproverRoles,
			LatePolicy:    input.Body.LatePolicy,
			UpdatedAt:     pgtype.Timestamptz{Time: s.clock.Now().UTC(), Valid: true},
		})
		if err != nil {
			return err
		}
		out = toDisputePolicyDTO(dp)
		return s.writeTenantAudit(ctx, q, p, "dispute_policy.update", "employer_dispute_policy", p.EmployerID, before, out)
	})
	if err != nil {
		return nil, err
	}
	return &DisputePolicyResponse{Body: out}, nil
}

func (s *Server) handleListTenantUsers(ctx context.Context, _ *struct{}) (*ListTenantUsersResponse, error) {
	var items []TenantUserDTO
	err := s.withTenantAccess(ctx, false, rolesEmployerAdminOnly, func(ctx context.Context, tx pgx.Tx, q *sqlc.Queries, p auth.Principal, _ sqlc.Employer) error {
		rows, err := q.ListTenantUsers(ctx, uuid.NullUUID{UUID: p.EmployerID, Valid: true})
		if err != nil {
			return err
		}
		items = make([]TenantUserDTO, 0, len(rows))
		for _, u := range rows {
			scopes, err := q.ListUserScopeWorkplaceIDs(ctx, sqlc.ListUserScopeWorkplaceIDsParams{
				EmployerID: p.EmployerID,
				UserID:     u.ID,
			})
			if err != nil {
				return err
			}
			items = append(items, toTenantUserDTO(u, scopes))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	resp := &ListTenantUsersResponse{}
	resp.Body.Items = items
	return resp, nil
}

func (s *Server) handleCreateTenantUser(ctx context.Context, input *CreateTenantUserRequest) (*TenantUserResponse, error) {
	email := strings.TrimSpace(input.Body.Email)
	if email == "" {
		return nil, errValidation("email es obligatorio.")
	}
	if input.Body.Role == auth.RoleSuperAdmin {
		return nil, errForbidden("No se pueden crear cuentas super_admin desde un tenant.")
	}
	mech := "PASSWORD"
	if input.Body.AuthMechanism != nil {
		mech = *input.Body.AuthMechanism
	}
	var passHash pgtype.Text
	active := false
	if input.Body.Password != nil && strings.TrimSpace(*input.Body.Password) != "" {
		h, err := auth.HashPassword(*input.Body.Password)
		if err != nil {
			return nil, errValidation("Contraseña inválida.")
		}
		passHash = pgtype.Text{String: h, Valid: true}
		active = true
	}
	var empID uuid.NullUUID
	if input.Body.EmployeeID != nil && *input.Body.EmployeeID != uuid.Nil {
		empID = uuid.NullUUID{UUID: *input.Body.EmployeeID, Valid: true}
	}

	var out TenantUserDTO
	err := s.withTenantAccess(ctx, true, rolesEmployerAdminOnly, func(ctx context.Context, tx pgx.Tx, q *sqlc.Queries, p auth.Principal, _ sqlc.Employer) error {
		u, err := q.CreateTenantUser(ctx, sqlc.CreateTenantUserParams{
			ID:              newUUIDv7(),
			EmployerID:      uuid.NullUUID{UUID: p.EmployerID, Valid: true},
			EmployeeID:      empID,
			Email:           pgtype.Text{String: email, Valid: true},
			PasswordHash:    passHash,
			Role:            input.Body.Role,
			InvitedByUserID: uuid.NullUUID{UUID: p.UserID, Valid: true},
			AuthMechanism:   mech,
			Active:          active,
		})
		if err != nil {
			if isUniqueViolation(err) {
				return errConflict(CodeConflict, "Ya existe un usuario con ese correo en el empleador.")
			}
			return err
		}

		for _, wpID := range input.Body.WorkplaceIDs {
			if err := q.InsertUserScope(ctx, sqlc.InsertUserScopeParams{
				EmployerID:  p.EmployerID,
				UserID:      u.ID,
				WorkplaceID: wpID,
			}); err != nil {
				return errValidation("Uno de los workplace_ids no pertenece a este empleador.")
			}
		}

		out = toTenantUserDTO(u, input.Body.WorkplaceIDs)
		return s.writeTenantAudit(ctx, q, p, "user.create", "user", u.ID, nil, out)
	})
	if err != nil {
		return nil, err
	}
	return &TenantUserResponse{Status: http.StatusCreated, Body: out}, nil
}

func (s *Server) handlePatchTenantUser(ctx context.Context, input *PatchTenantUserRequest) (*TenantUserResponse, error) {
	if input.Body.Role != nil && *input.Body.Role == auth.RoleSuperAdmin {
		return nil, errForbidden("No se puede asignar el rol super_admin desde un tenant.")
	}

	var out TenantUserDTO
	err := s.withTenantAccess(ctx, true, rolesEmployerAdminOnly, func(ctx context.Context, tx pgx.Tx, q *sqlc.Queries, p auth.Principal, _ sqlc.Employer) error {
		cur, err := q.GetUserByID(ctx, input.ID)
		if err != nil || !cur.EmployerID.Valid || cur.EmployerID.UUID != p.EmployerID {
			if err == nil || errors.Is(err, pgx.ErrNoRows) {
				return errNotFound("Usuario no encontrado.")
			}
			return err
		}
		before := toTenantUserDTO(cur, nil)

		role := cur.Role
		if input.Body.Role != nil {
			role = *input.Body.Role
		}
		active := cur.Active
		if input.Body.Active != nil {
			active = *input.Body.Active
		}
		empID := cur.EmployeeID
		if input.Body.EmployeeID != nil {
			empID = uuid.NullUUID{UUID: *input.Body.EmployeeID, Valid: *input.Body.EmployeeID != uuid.Nil}
		}

		updated, err := q.UpdateTenantUser(ctx, sqlc.UpdateTenantUserParams{
			EmployerID: uuid.NullUUID{UUID: p.EmployerID, Valid: true},
			ID:         cur.ID,
			Role:       role,
			Active:     active,
			EmployeeID: empID,
		})
		if err != nil {
			return err
		}
		if !active && cur.Active {
			if err := q.RevokeAllUserRefreshSessions(ctx, sqlc.RevokeAllUserRefreshSessionsParams{
				UserID:    cur.ID,
				RevokedAt: pgtype.Timestamptz{Time: s.clock.Now().UTC(), Valid: true},
			}); err != nil {
				return err
			}
		}

		scopes, err := q.ListUserScopeWorkplaceIDs(ctx, sqlc.ListUserScopeWorkplaceIDsParams{
			EmployerID: p.EmployerID,
			UserID:     cur.ID,
		})
		if err != nil {
			return err
		}
		out = toTenantUserDTO(updated, scopes)
		return s.writeTenantAudit(ctx, q, p, "user.update", "user", cur.ID, before, out)
	})
	if err != nil {
		return nil, err
	}
	return &TenantUserResponse{Status: http.StatusOK, Body: out}, nil
}

func (s *Server) handlePutUserScopes(ctx context.Context, input *PutUserScopesRequest) (*PutUserScopesResponse, error) {
	var finalScopes []uuid.UUID
	err := s.withTenantAccess(ctx, true, rolesEmployerAdminOnly, func(ctx context.Context, tx pgx.Tx, q *sqlc.Queries, p auth.Principal, _ sqlc.Employer) error {
		cur, err := q.GetUserByID(ctx, input.ID)
		if err != nil || !cur.EmployerID.Valid || cur.EmployerID.UUID != p.EmployerID {
			if err == nil || errors.Is(err, pgx.ErrNoRows) {
				return errNotFound("Usuario no encontrado.")
			}
			return err
		}
		beforeScopes, err := q.ListUserScopeWorkplaceIDs(ctx, sqlc.ListUserScopeWorkplaceIDsParams{
			EmployerID: p.EmployerID,
			UserID:     cur.ID,
		})
		if err != nil {
			return err
		}
		if err := q.DeleteUserScopes(ctx, sqlc.DeleteUserScopesParams{
			EmployerID: p.EmployerID,
			UserID:     cur.ID,
		}); err != nil {
			return err
		}
		for _, wpID := range input.Body.WorkplaceIDs {
			if err := q.InsertUserScope(ctx, sqlc.InsertUserScopeParams{
				EmployerID:  p.EmployerID,
				UserID:      cur.ID,
				WorkplaceID: wpID,
			}); err != nil {
				return errValidation("Uno de los workplace_ids no pertenece a este empleador.")
			}
		}
		finalScopes, err = q.ListUserScopeWorkplaceIDs(ctx, sqlc.ListUserScopeWorkplaceIDsParams{
			EmployerID: p.EmployerID,
			UserID:     cur.ID,
		})
		if err != nil {
			return err
		}
		return s.writeTenantAudit(ctx, q, p, "user_scopes.update", "user", cur.ID, beforeScopes, finalScopes)
	})
	if err != nil {
		return nil, err
	}
	resp := &PutUserScopesResponse{}
	resp.Body.UserID = input.ID
	resp.Body.WorkplaceIDs = finalScopes
	return resp, nil
}

func toDeviceDTO(d sqlc.Device) DeviceDTO {
	dto := DeviceDTO{
		ID:         d.ID,
		EmployerID: d.EmployerID,
		Kind:       d.Kind,
		CreatedAt:  d.CreatedAt.Time.UTC(),
	}
	if d.EmployeeID.Valid {
		id := d.EmployeeID.UUID
		dto.EmployeeID = &id
	}
	if d.WorkplaceID.Valid {
		id := d.WorkplaceID.UUID
		dto.WorkplaceID = &id
	}
	if d.Platform.Valid {
		s := d.Platform.String
		dto.Platform = &s
	}
	if d.LastServerTimeUtc.Valid {
		t := d.LastServerTimeUtc.Time.UTC()
		dto.LastServerTimeUTC = &t
	}
	if d.RevokedAt.Valid {
		t := d.RevokedAt.Time.UTC()
		dto.RevokedAt = &t
	}
	return dto
}

func toIncidentTypeDTO(it sqlc.IncidentType) IncidentTypeDTO {
	return IncidentTypeDTO{
		ID:         it.ID,
		EmployerID: it.EmployerID,
		Code:       it.Code,
		Name:       it.Name,
		IsSystem:   it.IsSystem,
		Active:     it.Active,
	}
}

func toHolidayDTO(h sqlc.Holiday) HolidayDTO {
	return HolidayDTO{
		ID:          h.ID,
		EmployerID:  h.EmployerID,
		HolidayDate: h.HolidayDate.Time.Format("2006-01-02"),
		Name:        h.Name,
	}
}

func toDisputePolicyDTO(dp sqlc.EmployerDisputePolicy) DisputePolicyDTO {
	roles := dp.ApproverRoles
	if roles == nil {
		roles = []string{}
	}
	return DisputePolicyDTO{
		EmployerID:    dp.EmployerID,
		WindowDays:    dp.WindowDays,
		DayCount:      dp.DayCount,
		ApproverRoles: roles,
		LatePolicy:    dp.LatePolicy,
		UpdatedAt:     dp.UpdatedAt.Time.UTC(),
	}
}

func toTenantUserDTO(u sqlc.User, scopes []uuid.UUID) TenantUserDTO {
	dto := TenantUserDTO{
		ID:            u.ID,
		EmployerID:    u.EmployerID.UUID,
		Email:         u.Email.String,
		Role:          u.Role,
		AuthMechanism: u.AuthMechanism,
		Active:        u.Active,
		WorkplaceIDs:  scopes,
		CreatedAt:     u.CreatedAt.Time.UTC(),
	}
	if u.EmployeeID.Valid {
		id := u.EmployeeID.UUID
		dto.EmployeeID = &id
	}
	return dto
}
