package httpapi

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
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

var curpRegex = regexp.MustCompile(`^[A-Z]{4}[0-9]{6}[HM][A-Z]{5}[A-Z0-9][0-9]$`)

var (
	rolesEmployerAdminOnly = []string{auth.RoleEmployerAdmin}
	rolesAdminAndHR        = []string{auth.RoleEmployerAdmin, auth.RoleHRReviewer}
	rolesAdminHRSup        = []string{auth.RoleEmployerAdmin, auth.RoleHRReviewer, auth.RoleSupervisor}
	rolesAllTenant         = []string{auth.RoleEmployerAdmin, auth.RoleHRReviewer, auth.RoleSupervisor, auth.RoleEmployee}
)

type WorkplaceDTO struct {
	ID                        uuid.UUID `json:"id"`
	EmployerID                uuid.UUID `json:"employer_id"`
	Name                      string    `json:"name"`
	Timezone                  string    `json:"timezone"`
	SizeBand                  *string   `json:"size_band,omitempty"`
	OfflineEnabled            bool      `json:"offline_enabled"`
	ClockSkewToleranceSeconds int32     `json:"clock_skew_tolerance_seconds"`
	BusinessDayCutoff         *string   `json:"business_day_cutoff,omitempty"`
	CreatedAt                 time.Time `json:"created_at"`
}

type ShiftPolicyDTO struct {
	ID                   uuid.UUID       `json:"id"`
	EmployerID           uuid.UUID       `json:"employer_id"`
	Name                 string          `json:"name"`
	ShiftKind            string          `json:"shift_kind"`
	DailyOrdinaryMinutes int32           `json:"daily_ordinary_minutes"`
	WeeklyDistribution   json.RawMessage `json:"weekly_distribution,omitempty"`
	WorkingDays          []int16         `json:"working_days"`
	CreatedAt            time.Time       `json:"created_at"`
}

type EmployeeDTO struct {
	ID                  uuid.UUID  `json:"id"`
	EmployerID          uuid.UUID  `json:"employer_id"`
	WorkplaceID         uuid.UUID  `json:"workplace_id"`
	EmployeeNumber      *string    `json:"employee_number,omitempty"`
	FullName            string     `json:"full_name"`
	CURP                string     `json:"curp"`
	Position            string     `json:"position"`
	ShiftPolicyID       *uuid.UUID `json:"shift_policy_id,omitempty"`
	WorkModality        string     `json:"work_modality"`
	ExemptionCode       *string    `json:"exemption_code,omitempty"`
	RegistrationMode    string     `json:"registration_mode"`
	HiredOn             *string    `json:"hired_on,omitempty"`
	TerminatedOn        *string    `json:"terminated_on,omitempty"`
	TrainedOn           *string    `json:"trained_on,omitempty"`
	RetentionEligibleAt *string    `json:"retention_eligible_at,omitempty"`
	CreatedAt           time.Time  `json:"created_at"`
}

type EmployeeAgreementDTO struct {
	ID             uuid.UUID  `json:"id"`
	EmployerID     uuid.UUID  `json:"employer_id"`
	EmployeeID     *uuid.UUID `json:"employee_id,omitempty"`
	Kind           string     `json:"kind"`
	Version        *string    `json:"version,omitempty"`
	SignedOn       string     `json:"signed_on"`
	DocumentSHA256 *string    `json:"document_sha256,omitempty"`
	StorageRef     *string    `json:"storage_ref,omitempty"`
	RecordedBy     uuid.UUID  `json:"recorded_by"`
	RecordedAt     time.Time  `json:"recorded_at"`
}

// --- Employer ---

type GetEmployerResponse struct {
	Body EmployerDTO
}

type PatchEmployerRequest struct {
	Body struct {
		LegalName                       *string `json:"legal_name,omitempty"`
		EmployerRegistration            *string `json:"employer_registration,omitempty"`
		SizeBand                        *string `json:"size_band,omitempty" enum:"MICRO,SMALL,MEDIUM,LARGE"`
		RetentionActiveMonths           *int32  `json:"retention_active_months,omitempty"`
		RetentionAfterTerminationMonths *int32  `json:"retention_after_termination_months,omitempty"`
		GeolocationEnabled              *bool   `json:"geolocation_enabled,omitempty"`
	}
}

// --- Workplaces ---

type ListWorkplacesResponse struct {
	Body struct {
		Items []WorkplaceDTO `json:"items"`
	}
}

type CreateWorkplaceRequest struct {
	Body struct {
		Name                      string  `json:"name"`
		Timezone                  string  `json:"timezone"`
		SizeBand                  *string `json:"size_band,omitempty" enum:"MICRO,SMALL,MEDIUM,LARGE"`
		OfflineEnabled            *bool   `json:"offline_enabled,omitempty"`
		ClockSkewToleranceSeconds *int32  `json:"clock_skew_tolerance_seconds,omitempty"`
		BusinessDayCutoff         *string `json:"business_day_cutoff,omitempty"`
	}
}

type WorkplaceResponse struct {
	Status int
	Body   WorkplaceDTO
}

type GetWorkplaceRequest struct {
	ID uuid.UUID `path:"id"`
}

type PatchWorkplaceRequest struct {
	ID   uuid.UUID `path:"id"`
	Body struct {
		Name                      *string `json:"name,omitempty"`
		Timezone                  *string `json:"timezone,omitempty"`
		SizeBand                  *string `json:"size_band,omitempty" enum:"MICRO,SMALL,MEDIUM,LARGE"`
		OfflineEnabled            *bool   `json:"offline_enabled,omitempty"`
		ClockSkewToleranceSeconds *int32  `json:"clock_skew_tolerance_seconds,omitempty"`
		BusinessDayCutoff         *string `json:"business_day_cutoff,omitempty"`
	}
}

// --- Shift Policies ---

type ListShiftPoliciesResponse struct {
	Body struct {
		Items []ShiftPolicyDTO `json:"items"`
	}
}

type CreateShiftPolicyRequest struct {
	Body struct {
		Name                 string          `json:"name"`
		ShiftKind            string          `json:"shift_kind" enum:"DAY,NIGHT,MIXED"`
		DailyOrdinaryMinutes int32           `json:"daily_ordinary_minutes"`
		WeeklyDistribution   json.RawMessage `json:"weekly_distribution,omitempty"`
		WorkingDays          []int16         `json:"working_days,omitempty"`
	}
}

type ShiftPolicyResponse struct {
	Status int
	Body   ShiftPolicyDTO
}

type PatchShiftPolicyRequest struct {
	ID   uuid.UUID `path:"id"`
	Body struct {
		Name                 *string         `json:"name,omitempty"`
		ShiftKind            *string         `json:"shift_kind,omitempty" enum:"DAY,NIGHT,MIXED"`
		DailyOrdinaryMinutes *int32          `json:"daily_ordinary_minutes,omitempty"`
		WeeklyDistribution   json.RawMessage `json:"weekly_distribution,omitempty"`
		WorkingDays          []int16         `json:"working_days,omitempty"`
	}
}

// --- Employees ---

type ListEmployeesRequest struct {
	WorkplaceID string `query:"workplace_id"`
	ActiveOnly  string `query:"active_only" doc:"true o false"`
}

type ListEmployeesResponse struct {
	Body struct {
		Items []EmployeeDTO `json:"items"`
	}
}

type CreateEmployeeRequest struct {
	Body struct {
		WorkplaceID      uuid.UUID  `json:"workplace_id"`
		EmployeeNumber   *string    `json:"employee_number,omitempty"`
		FullName         string     `json:"full_name"`
		CURP             string     `json:"curp"`
		Position         string     `json:"position"`
		ShiftPolicyID    *uuid.UUID `json:"shift_policy_id,omitempty"`
		WorkModality     *string    `json:"work_modality,omitempty" enum:"ONSITE,HYBRID,REMOTE"`
		ExemptionCode    *string    `json:"exemption_code,omitempty"`
		RegistrationMode *string    `json:"registration_mode,omitempty" enum:"MANDATORY,VOLUNTARY_EXEMPT"`
		HiredOn          *string    `json:"hired_on,omitempty"`
		TrainedOn        *string    `json:"trained_on,omitempty"`
	}
}

type EmployeeResponse struct {
	Status int
	Body   EmployeeDTO
}

type GetEmployeeRequest struct {
	ID uuid.UUID `path:"id"`
}

type PatchEmployeeRequest struct {
	ID   uuid.UUID `path:"id"`
	Body struct {
		WorkplaceID      *uuid.UUID `json:"workplace_id,omitempty"`
		EmployeeNumber   *string    `json:"employee_number,omitempty"`
		FullName         *string    `json:"full_name,omitempty"`
		Position         *string    `json:"position,omitempty"`
		ShiftPolicyID    *uuid.UUID `json:"shift_policy_id,omitempty"`
		WorkModality     *string    `json:"work_modality,omitempty" enum:"ONSITE,HYBRID,REMOTE"`
		ExemptionCode    *string    `json:"exemption_code,omitempty"`
		RegistrationMode *string    `json:"registration_mode,omitempty" enum:"MANDATORY,VOLUNTARY_EXEMPT"`
		HiredOn          *string    `json:"hired_on,omitempty"`
		TerminatedOn     *string    `json:"terminated_on,omitempty"`
		TrainedOn        *string    `json:"trained_on,omitempty"`
	}
}

// --- Employee Agreements ---

type ListEmployeeAgreementsRequest struct {
	ID uuid.UUID `path:"id"`
}

type ListEmployeeAgreementsResponse struct {
	Body struct {
		Items []EmployeeAgreementDTO `json:"items"`
	}
}

type CreateEmployeeAgreementRequest struct {
	ID   uuid.UUID `path:"id"`
	Body struct {
		Kind           string  `json:"kind" enum:"INDIVIDUAL_CONTRACT,COLLECTIVE_CONTRACT,INTERNAL_REGULATION,OTHER"`
		Version        *string `json:"version,omitempty"`
		SignedOn       string  `json:"signed_on"`
		DocumentSHA256 *string `json:"document_sha256,omitempty"`
		StorageRef     *string `json:"storage_ref,omitempty"`
	}
}

type EmployeeAgreementResponse struct {
	Status int
	Body   EmployeeAgreementDTO
}

func (s *Server) registerOrgRoutes() {
	// Employer
	huma.Register(s.api, huma.Operation{
		OperationID: "get-employer",
		Method:      http.MethodGet,
		Path:        "/v1/employer",
		Summary:     "Consultar datos y configuración del empleador actual",
		Tags:        []string{"organization"},
	}, s.handleGetEmployer)

	huma.Register(s.api, huma.Operation{
		OperationID: "patch-employer",
		Method:      http.MethodPatch,
		Path:        "/v1/employer",
		Summary:     "Actualizar configuración del empleador (retención, geolocalización)",
		Tags:        []string{"organization"},
	}, s.handlePatchEmployer)

	// Workplaces
	huma.Register(s.api, huma.Operation{
		OperationID: "get-workplaces",
		Method:      http.MethodGet,
		Path:        "/v1/workplaces",
		Summary:     "Listar centros de trabajo del empleador",
		Tags:        []string{"organization"},
	}, s.handleListWorkplaces)

	huma.Register(s.api, huma.Operation{
		OperationID:   "post-workplaces",
		Method:        http.MethodPost,
		Path:          "/v1/workplaces",
		Summary:       "Crear un centro de trabajo",
		Tags:          []string{"organization"},
		DefaultStatus: http.StatusCreated,
	}, s.handleCreateWorkplace)

	huma.Register(s.api, huma.Operation{
		OperationID: "get-workplace",
		Method:      http.MethodGet,
		Path:        "/v1/workplaces/{id}",
		Summary:     "Consultar un centro de trabajo",
		Tags:        []string{"organization"},
	}, s.handleGetWorkplace)

	huma.Register(s.api, huma.Operation{
		OperationID: "patch-workplace",
		Method:      http.MethodPatch,
		Path:        "/v1/workplaces/{id}",
		Summary:     "Actualizar un centro de trabajo",
		Tags:        []string{"organization"},
	}, s.handlePatchWorkplace)

	// Shift policies
	huma.Register(s.api, huma.Operation{
		OperationID: "get-shift-policies",
		Method:      http.MethodGet,
		Path:        "/v1/shift-policies",
		Summary:     "Listar políticas de jornada",
		Tags:        []string{"organization"},
	}, s.handleListShiftPolicies)

	huma.Register(s.api, huma.Operation{
		OperationID:   "post-shift-policies",
		Method:        http.MethodPost,
		Path:          "/v1/shift-policies",
		Summary:       "Crear una política de jornada (LFT art. 58 y 61)",
		Tags:          []string{"organization"},
		DefaultStatus: http.StatusCreated,
	}, s.handleCreateShiftPolicy)

	huma.Register(s.api, huma.Operation{
		OperationID: "patch-shift-policy",
		Method:      http.MethodPatch,
		Path:        "/v1/shift-policies/{id}",
		Summary:     "Actualizar una política de jornada",
		Tags:        []string{"organization"},
	}, s.handlePatchShiftPolicy)

	// Employees
	huma.Register(s.api, huma.Operation{
		OperationID: "get-employees",
		Method:      http.MethodGet,
		Path:        "/v1/employees",
		Summary:     "Listar personas trabajadoras",
		Tags:        []string{"organization"},
	}, s.handleListEmployees)

	huma.Register(s.api, huma.Operation{
		OperationID:   "post-employees",
		Method:        http.MethodPost,
		Path:          "/v1/employees",
		Summary:       "Dar de alta una persona trabajadora",
		Tags:          []string{"organization"},
		DefaultStatus: http.StatusCreated,
	}, s.handleCreateEmployee)

	huma.Register(s.api, huma.Operation{
		OperationID: "get-employee",
		Method:      http.MethodGet,
		Path:        "/v1/employees/{id}",
		Summary:     "Consultar detalle de una persona trabajadora",
		Tags:        []string{"organization"},
	}, s.handleGetEmployee)

	huma.Register(s.api, huma.Operation{
		OperationID: "patch-employee",
		Method:      http.MethodPatch,
		Path:        "/v1/employees/{id}",
		Summary:     "Actualizar o dar de baja lógica (terminated_on) a una persona trabajadora",
		Tags:        []string{"organization"},
	}, s.handlePatchEmployee)

	// Employee agreements
	huma.Register(s.api, huma.Operation{
		OperationID: "get-employee-agreements",
		Method:      http.MethodGet,
		Path:        "/v1/employees/{id}/agreements",
		Summary:     "Listar evidencias de acuerdo de una persona trabajadora (LFT 132 XXXIV)",
		Tags:        []string{"organization"},
	}, s.handleListEmployeeAgreements)

	huma.Register(s.api, huma.Operation{
		OperationID:   "post-employee-agreements",
		Method:        http.MethodPost,
		Path:          "/v1/employees/{id}/agreements",
		Summary:       "Registrar evidencia de acuerdo para una persona trabajadora",
		Tags:          []string{"organization"},
		DefaultStatus: http.StatusCreated,
	}, s.handleCreateEmployeeAgreement)

	s.registerOrgCatalogRoutes()
}

func (s *Server) writeTenantAudit(ctx context.Context, q *sqlc.Queries, p auth.Principal, action, entityType string, entityID uuid.UUID, before, after any) error {
	var bBytes, aBytes []byte
	if before != nil {
		bBytes, _ = json.Marshal(before)
	}
	if after != nil {
		aBytes, _ = json.Marshal(after)
	}
	reqID := RequestIDFromContext(ctx)
	_, err := q.InsertTenantAuditLog(ctx, sqlc.InsertTenantAuditLogParams{
		ID:            newUUIDv7(),
		EmployerID:    uuid.NullUUID{UUID: p.EmployerID, Valid: true},
		ActorType:     "USER",
		ActorID:       uuid.NullUUID{UUID: p.UserID, Valid: true},
		Action:        action,
		EntityType:    pgtype.Text{String: entityType, Valid: entityType != ""},
		EntityID:      uuid.NullUUID{UUID: entityID, Valid: entityID != uuid.Nil},
		BeforeValue:   bBytes,
		AfterValue:    aBytes,
		RequestID:     pgtype.Text{String: reqID, Valid: reqID != ""},
		OccurredAtUtc: pgtype.Timestamptz{Time: s.clock.Now().UTC(), Valid: true},
	})
	return err
}

func (s *Server) handleGetEmployer(ctx context.Context, _ *struct{}) (*GetEmployerResponse, error) {
	var out EmployerDTO
	err := s.withTenantAccess(ctx, false, rolesEmployerAdminOnly, func(ctx context.Context, tx pgx.Tx, q *sqlc.Queries, p auth.Principal, emp sqlc.Employer) error {
		out = toEmployerDTO(emp)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &GetEmployerResponse{Body: out}, nil
}

func (s *Server) handlePatchEmployer(ctx context.Context, input *PatchEmployerRequest) (*GetEmployerResponse, error) {
	var out EmployerDTO
	err := s.withTenantAccess(ctx, true, rolesEmployerAdminOnly, func(ctx context.Context, tx pgx.Tx, q *sqlc.Queries, p auth.Principal, emp sqlc.Employer) error {
		before := toEmployerDTO(emp)

		legalName := emp.LegalName
		if input.Body.LegalName != nil {
			ln := strings.TrimSpace(*input.Body.LegalName)
			if ln == "" {
				return errValidation("legal_name no puede quedar vacío.")
			}
			legalName = ln
		}
		empReg := emp.EmployerRegistration
		if input.Body.EmployerRegistration != nil {
			t := strings.TrimSpace(*input.Body.EmployerRegistration)
			empReg = pgtype.Text{String: t, Valid: t != ""}
		}
		sizeBand := emp.SizeBand
		if input.Body.SizeBand != nil {
			sizeBand = pgtype.Text{String: *input.Body.SizeBand, Valid: true}
		}
		retActive := emp.RetentionActiveMonths
		if input.Body.RetentionActiveMonths != nil {
			retActive = *input.Body.RetentionActiveMonths
		}
		retTerm := emp.RetentionAfterTerminationMonths
		if input.Body.RetentionAfterTerminationMonths != nil {
			retTerm = *input.Body.RetentionAfterTerminationMonths
		}
		if retActive < 12 || retTerm < 12 {
			return NewProblem(http.StatusUnprocessableEntity, CodeRetentionBelowMinimum, "La retención mínima legal es de 12 meses.")
		}
		geo := emp.GeolocationEnabled
		if input.Body.GeolocationEnabled != nil {
			geo = *input.Body.GeolocationEnabled
		}

		updated, err := q.UpdateEmployerTenant(ctx, sqlc.UpdateEmployerTenantParams{
			ID:                              emp.ID,
			LegalName:                       legalName,
			EmployerRegistration:            empReg,
			SizeBand:                        sizeBand,
			RetentionActiveMonths:           retActive,
			RetentionAfterTerminationMonths: retTerm,
			GeolocationEnabled:              geo,
			UpdatedAt:                       pgtype.Timestamptz{Time: s.clock.Now().UTC(), Valid: true},
		})
		if err != nil {
			return err
		}
		out = toEmployerDTO(updated)
		return s.writeTenantAudit(ctx, q, p, "employer.update", "employer", emp.ID, before, out)
	})
	if err != nil {
		return nil, err
	}
	return &GetEmployerResponse{Body: out}, nil
}

func (s *Server) handleListWorkplaces(ctx context.Context, _ *struct{}) (*ListWorkplacesResponse, error) {
	var items []WorkplaceDTO
	err := s.withTenantAccess(ctx, false, rolesAdminHRSup, func(ctx context.Context, tx pgx.Tx, q *sqlc.Queries, p auth.Principal, _ sqlc.Employer) error {
		var rows []sqlc.Workplace
		var err error
		if p.Role == auth.RoleSupervisor {
			scopes, err := q.ListUserScopeWorkplaceIDs(ctx, sqlc.ListUserScopeWorkplaceIDsParams{
				EmployerID: p.EmployerID,
				UserID:     p.UserID,
			})
			if err != nil {
				return err
			}
			if len(scopes) == 0 {
				items = []WorkplaceDTO{}
				return nil
			}
			rows, err = q.ListWorkplacesByIDs(ctx, sqlc.ListWorkplacesByIDsParams{
				EmployerID: p.EmployerID,
				Column2:    scopes,
			})
		} else {
			rows, err = q.ListWorkplaces(ctx, p.EmployerID)
		}
		if err != nil {
			return err
		}
		items = make([]WorkplaceDTO, 0, len(rows))
		for _, w := range rows {
			items = append(items, toWorkplaceDTO(w))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	resp := &ListWorkplacesResponse{}
	resp.Body.Items = items
	return resp, nil
}

func (s *Server) handleCreateWorkplace(ctx context.Context, input *CreateWorkplaceRequest) (*WorkplaceResponse, error) {
	name := strings.TrimSpace(input.Body.Name)
	tz := strings.TrimSpace(input.Body.Timezone)
	if name == "" || tz == "" {
		return nil, errValidation("name y timezone son obligatorios.")
	}
	if _, err := time.LoadLocation(tz); err != nil {
		return nil, errValidation("timezone debe ser una zona IANA válida (p. ej. America/Cancun).")
	}
	offline := true
	if input.Body.OfflineEnabled != nil {
		offline = *input.Body.OfflineEnabled
	}
	skew := int32(120)
	if input.Body.ClockSkewToleranceSeconds != nil {
		if *input.Body.ClockSkewToleranceSeconds < 0 {
			return nil, errValidation("clock_skew_tolerance_seconds no puede ser negativo.")
		}
		skew = *input.Body.ClockSkewToleranceSeconds
	}
	cutoff, err := parseOptionalPgTime(input.Body.BusinessDayCutoff)
	if err != nil {
		return nil, errValidation("business_day_cutoff debe tener formato HH:MM o HH:MM:SS.")
	}

	var out WorkplaceDTO
	err = s.withTenantAccess(ctx, true, rolesEmployerAdminOnly, func(ctx context.Context, tx pgx.Tx, q *sqlc.Queries, p auth.Principal, _ sqlc.Employer) error {
		w, err := q.CreateWorkplace(ctx, sqlc.CreateWorkplaceParams{
			ID:                        newUUIDv7(),
			EmployerID:                p.EmployerID,
			Name:                      name,
			Timezone:                  tz,
			SizeBand:                  toPgText(input.Body.SizeBand),
			OfflineEnabled:            offline,
			ClockSkewToleranceSeconds: skew,
			BusinessDayCutoff:         cutoff,
		})
		if err != nil {
			return err
		}
		out = toWorkplaceDTO(w)
		return s.writeTenantAudit(ctx, q, p, "workplace.create", "workplace", w.ID, nil, out)
	})
	if err != nil {
		return nil, err
	}
	return &WorkplaceResponse{Status: http.StatusCreated, Body: out}, nil
}

func (s *Server) handleGetWorkplace(ctx context.Context, input *GetWorkplaceRequest) (*WorkplaceResponse, error) {
	var out WorkplaceDTO
	err := s.withTenantAccess(ctx, false, rolesAdminHRSup, func(ctx context.Context, tx pgx.Tx, q *sqlc.Queries, p auth.Principal, _ sqlc.Employer) error {
		if p.Role == auth.RoleSupervisor {
			scopes, err := q.ListUserScopeWorkplaceIDs(ctx, sqlc.ListUserScopeWorkplaceIDsParams{
				EmployerID: p.EmployerID,
				UserID:     p.UserID,
			})
			if err != nil {
				return err
			}
			if !slices.Contains(scopes, input.ID) {
				return errForbidden("No tienes alcance asignado sobre este centro de trabajo.")
			}
		}
		w, err := q.GetWorkplaceByID(ctx, sqlc.GetWorkplaceByIDParams{
			EmployerID: p.EmployerID,
			ID:         input.ID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errNotFound("Centro de trabajo no encontrado.")
			}
			return err
		}
		out = toWorkplaceDTO(w)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &WorkplaceResponse{Status: http.StatusOK, Body: out}, nil
}

func (s *Server) handlePatchWorkplace(ctx context.Context, input *PatchWorkplaceRequest) (*WorkplaceResponse, error) {
	var out WorkplaceDTO
	err := s.withTenantAccess(ctx, true, rolesEmployerAdminOnly, func(ctx context.Context, tx pgx.Tx, q *sqlc.Queries, p auth.Principal, _ sqlc.Employer) error {
		cur, err := q.GetWorkplaceByID(ctx, sqlc.GetWorkplaceByIDParams{
			EmployerID: p.EmployerID,
			ID:         input.ID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errNotFound("Centro de trabajo no encontrado.")
			}
			return err
		}
		before := toWorkplaceDTO(cur)

		name := cur.Name
		if input.Body.Name != nil {
			n := strings.TrimSpace(*input.Body.Name)
			if n == "" {
				return errValidation("name no puede quedar vacío.")
			}
			name = n
		}
		tz := cur.Timezone
		if input.Body.Timezone != nil {
			t := strings.TrimSpace(*input.Body.Timezone)
			if _, err := time.LoadLocation(t); err != nil {
				return errValidation("timezone debe ser una zona IANA válida.")
			}
			tz = t
		}
		sizeBand := cur.SizeBand
		if input.Body.SizeBand != nil {
			sizeBand = pgtype.Text{String: *input.Body.SizeBand, Valid: true}
		}
		offline := cur.OfflineEnabled
		if input.Body.OfflineEnabled != nil {
			offline = *input.Body.OfflineEnabled
		}
		skew := cur.ClockSkewToleranceSeconds
		if input.Body.ClockSkewToleranceSeconds != nil {
			if *input.Body.ClockSkewToleranceSeconds < 0 {
				return errValidation("clock_skew_tolerance_seconds no puede ser negativo.")
			}
			skew = *input.Body.ClockSkewToleranceSeconds
		}
		cutoff := cur.BusinessDayCutoff
		if input.Body.BusinessDayCutoff != nil {
			c, err := parseOptionalPgTime(input.Body.BusinessDayCutoff)
			if err != nil {
				return errValidation("business_day_cutoff inválido.")
			}
			cutoff = c
		}

		updated, err := q.UpdateWorkplace(ctx, sqlc.UpdateWorkplaceParams{
			EmployerID:                p.EmployerID,
			ID:                        cur.ID,
			Name:                      name,
			Timezone:                  tz,
			SizeBand:                  sizeBand,
			OfflineEnabled:            offline,
			ClockSkewToleranceSeconds: skew,
			BusinessDayCutoff:         cutoff,
		})
		if err != nil {
			return err
		}
		out = toWorkplaceDTO(updated)
		return s.writeTenantAudit(ctx, q, p, "workplace.update", "workplace", cur.ID, before, out)
	})
	if err != nil {
		return nil, err
	}
	return &WorkplaceResponse{Status: http.StatusOK, Body: out}, nil
}

func validateShiftPolicyLFT(kind string, dailyMinutes int32, hasWeeklyDist bool) error {
	if dailyMinutes <= 0 {
		return errValidation("daily_ordinary_minutes debe ser mayor a 0.")
	}
	if hasWeeklyDist {
		// LFT art. 58 permite repartir la jornada semanal con tope razonable (12 h = 720 min diarios).
		if dailyMinutes > 720 {
			return errValidation("daily_ordinary_minutes no puede exceder 720 minutos.")
		}
		return nil
	}
	switch kind {
	case "DAY":
		if dailyMinutes > 480 {
			return errValidation("La jornada diurna ordinaria no puede exceder 480 minutos (8 h, LFT art. 61) sin distribución semanal acordada.")
		}
	case "NIGHT":
		if dailyMinutes > 420 {
			return errValidation("La jornada nocturna ordinaria no puede exceder 420 minutos (7 h, LFT art. 61) sin distribución semanal acordada.")
		}
	case "MIXED":
		if dailyMinutes > 450 {
			return errValidation("La jornada mixta ordinaria no puede exceder 450 minutos (7.5 h, LFT art. 61) sin distribución semanal acordada.")
		}
	default:
		return errValidation("shift_kind debe ser DAY, NIGHT o MIXED.")
	}
	return nil
}

func (s *Server) handleListShiftPolicies(ctx context.Context, _ *struct{}) (*ListShiftPoliciesResponse, error) {
	var items []ShiftPolicyDTO
	err := s.withTenantAccess(ctx, false, rolesAdminHRSup, func(ctx context.Context, tx pgx.Tx, q *sqlc.Queries, p auth.Principal, _ sqlc.Employer) error {
		rows, err := q.ListShiftPolicies(ctx, p.EmployerID)
		if err != nil {
			return err
		}
		items = make([]ShiftPolicyDTO, 0, len(rows))
		for _, r := range rows {
			items = append(items, toShiftPolicyDTO(r))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	resp := &ListShiftPoliciesResponse{}
	resp.Body.Items = items
	return resp, nil
}

func (s *Server) handleCreateShiftPolicy(ctx context.Context, input *CreateShiftPolicyRequest) (*ShiftPolicyResponse, error) {
	name := strings.TrimSpace(input.Body.Name)
	if name == "" {
		return nil, errValidation("name es obligatorio.")
	}
	hasDist := len(input.Body.WeeklyDistribution) > 0 && string(input.Body.WeeklyDistribution) != "null"
	if err := validateShiftPolicyLFT(input.Body.ShiftKind, input.Body.DailyOrdinaryMinutes, hasDist); err != nil {
		return nil, err
	}
	workingDays := input.Body.WorkingDays
	if len(workingDays) == 0 {
		workingDays = []int16{1, 2, 3, 4, 5}
	}
	var weeklyDist []byte
	if hasDist {
		weeklyDist = input.Body.WeeklyDistribution
	}

	var out ShiftPolicyDTO
	err := s.withTenantAccess(ctx, true, rolesEmployerAdminOnly, func(ctx context.Context, tx pgx.Tx, q *sqlc.Queries, p auth.Principal, _ sqlc.Employer) error {
		sp, err := q.CreateShiftPolicy(ctx, sqlc.CreateShiftPolicyParams{
			ID:                   newUUIDv7(),
			EmployerID:           p.EmployerID,
			Name:                 name,
			ShiftKind:            input.Body.ShiftKind,
			DailyOrdinaryMinutes: input.Body.DailyOrdinaryMinutes,
			WeeklyDistribution:   weeklyDist,
			WorkingDays:          workingDays,
		})
		if err != nil {
			return err
		}
		out = toShiftPolicyDTO(sp)
		return s.writeTenantAudit(ctx, q, p, "shift_policy.create", "shift_policy", sp.ID, nil, out)
	})
	if err != nil {
		return nil, err
	}
	return &ShiftPolicyResponse{Status: http.StatusCreated, Body: out}, nil
}

func (s *Server) handlePatchShiftPolicy(ctx context.Context, input *PatchShiftPolicyRequest) (*ShiftPolicyResponse, error) {
	var out ShiftPolicyDTO
	err := s.withTenantAccess(ctx, true, rolesEmployerAdminOnly, func(ctx context.Context, tx pgx.Tx, q *sqlc.Queries, p auth.Principal, _ sqlc.Employer) error {
		cur, err := q.GetShiftPolicyByID(ctx, sqlc.GetShiftPolicyByIDParams{
			EmployerID: p.EmployerID,
			ID:         input.ID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errNotFound("Política de jornada no encontrada.")
			}
			return err
		}
		before := toShiftPolicyDTO(cur)

		name := cur.Name
		if input.Body.Name != nil {
			n := strings.TrimSpace(*input.Body.Name)
			if n == "" {
				return errValidation("name no puede quedar vacío.")
			}
			name = n
		}
		kind := cur.ShiftKind
		if input.Body.ShiftKind != nil {
			kind = *input.Body.ShiftKind
		}
		mins := cur.DailyOrdinaryMinutes
		if input.Body.DailyOrdinaryMinutes != nil {
			mins = *input.Body.DailyOrdinaryMinutes
		}
		dist := cur.WeeklyDistribution
		if len(input.Body.WeeklyDistribution) > 0 {
			dist = input.Body.WeeklyDistribution
		}
		hasDist := len(dist) > 0 && string(dist) != "null"
		if err := validateShiftPolicyLFT(kind, mins, hasDist); err != nil {
			return err
		}
		days := cur.WorkingDays
		if len(input.Body.WorkingDays) > 0 {
			days = input.Body.WorkingDays
		}

		updated, err := q.UpdateShiftPolicy(ctx, sqlc.UpdateShiftPolicyParams{
			EmployerID:           p.EmployerID,
			ID:                   cur.ID,
			Name:                 name,
			ShiftKind:            kind,
			DailyOrdinaryMinutes: mins,
			WeeklyDistribution:   dist,
			WorkingDays:          days,
		})
		if err != nil {
			return err
		}
		out = toShiftPolicyDTO(updated)
		return s.writeTenantAudit(ctx, q, p, "shift_policy.update", "shift_policy", cur.ID, before, out)
	})
	if err != nil {
		return nil, err
	}
	return &ShiftPolicyResponse{Status: http.StatusOK, Body: out}, nil
}

func (s *Server) handleListEmployees(ctx context.Context, input *ListEmployeesRequest) (*ListEmployeesResponse, error) {
	var wpFilter uuid.NullUUID
	if strings.TrimSpace(input.WorkplaceID) != "" {
		id, err := uuid.Parse(strings.TrimSpace(input.WorkplaceID))
		if err != nil {
			return nil, errValidation("workplace_id debe ser un UUID válido.")
		}
		wpFilter = uuid.NullUUID{UUID: id, Valid: true}
	}
	var activeOnly pgtype.Bool
	switch strings.ToLower(strings.TrimSpace(input.ActiveOnly)) {
	case "true", "1":
		activeOnly = pgtype.Bool{Bool: true, Valid: true}
	case "false", "0":
		activeOnly = pgtype.Bool{Bool: false, Valid: true}
	case "":
	default:
		return nil, errValidation("active_only debe ser true o false.")
	}

	var items []EmployeeDTO
	err := s.withTenantAccess(ctx, false, rolesAdminHRSup, func(ctx context.Context, tx pgx.Tx, q *sqlc.Queries, p auth.Principal, _ sqlc.Employer) error {
		var rows []sqlc.Employee
		var err error
		if p.Role == auth.RoleSupervisor {
			scopes, err := q.ListUserScopeWorkplaceIDs(ctx, sqlc.ListUserScopeWorkplaceIDsParams{
				EmployerID: p.EmployerID,
				UserID:     p.UserID,
			})
			if err != nil {
				return err
			}
			if len(scopes) == 0 {
				items = []EmployeeDTO{}
				return nil
			}
			rows, err = q.ListEmployeesByWorkplaces(ctx, sqlc.ListEmployeesByWorkplacesParams{
				EmployerID:  p.EmployerID,
				Column2:     scopes,
				WorkplaceID: wpFilter,
				ActiveOnly:  activeOnly,
			})
		} else {
			rows, err = q.ListEmployees(ctx, sqlc.ListEmployeesParams{
				EmployerID:  p.EmployerID,
				WorkplaceID: wpFilter,
				ActiveOnly:  activeOnly,
			})
		}
		if err != nil {
			return err
		}
		items = make([]EmployeeDTO, 0, len(rows))
		for _, r := range rows {
			items = append(items, toEmployeeDTO(r))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	resp := &ListEmployeesResponse{}
	resp.Body.Items = items
	return resp, nil
}

func (s *Server) handleCreateEmployee(ctx context.Context, input *CreateEmployeeRequest) (*EmployeeResponse, error) {
	fullName := strings.TrimSpace(input.Body.FullName)
	position := strings.TrimSpace(input.Body.Position)
	curp := strings.ToUpper(strings.TrimSpace(input.Body.CURP))
	if fullName == "" || position == "" {
		return nil, errValidation("full_name y position son obligatorios.")
	}
	if !curpRegex.MatchString(curp) {
		return nil, errValidation("curp no cumple con el formato oficial de 18 caracteres.")
	}

	modality := "ONSITE"
	if input.Body.WorkModality != nil {
		modality = *input.Body.WorkModality
	}
	regMode := "MANDATORY"
	if input.Body.RegistrationMode != nil {
		regMode = *input.Body.RegistrationMode
	}
	hiredOn, err := parseOptionalPgDate(input.Body.HiredOn)
	if err != nil {
		return nil, errValidation("hired_on debe tener formato YYYY-MM-DD.")
	}
	trainedOn, err := parseOptionalPgDate(input.Body.TrainedOn)
	if err != nil {
		return nil, errValidation("trained_on debe tener formato YYYY-MM-DD.")
	}

	var spID uuid.NullUUID
	if input.Body.ShiftPolicyID != nil && *input.Body.ShiftPolicyID != uuid.Nil {
		spID = uuid.NullUUID{UUID: *input.Body.ShiftPolicyID, Valid: true}
	}

	var out EmployeeDTO
	err = s.withTenantAccess(ctx, true, rolesAdminAndHR, func(ctx context.Context, tx pgx.Tx, q *sqlc.Queries, p auth.Principal, _ sqlc.Employer) error {
		if _, err := q.GetWorkplaceByID(ctx, sqlc.GetWorkplaceByIDParams{
			EmployerID: p.EmployerID,
			ID:         input.Body.WorkplaceID,
		}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errValidation("workplace_id no existe en este empleador.")
			}
			return err
		}

		e, err := q.CreateEmployee(ctx, sqlc.CreateEmployeeParams{
			ID:               newUUIDv7(),
			EmployerID:       p.EmployerID,
			WorkplaceID:      input.Body.WorkplaceID,
			EmployeeNumber:   toPgText(trimPtr(input.Body.EmployeeNumber)),
			FullName:         fullName,
			Curp:             curp,
			Position:         position,
			ShiftPolicyID:    spID,
			WorkModality:     modality,
			ExemptionCode:    toPgText(trimPtr(input.Body.ExemptionCode)),
			RegistrationMode: regMode,
			HiredOn:          hiredOn,
			TrainedOn:        trainedOn,
		})
		if err != nil {
			if isUniqueViolation(err) {
				return errConflict(CodeConflict, "Ya existe una persona trabajadora con esa CURP en este empleador.")
			}
			return err
		}
		out = toEmployeeDTO(e)
		return s.writeTenantAudit(ctx, q, p, "employee.create", "employee", e.ID, nil, out)
	})
	if err != nil {
		return nil, err
	}
	return &EmployeeResponse{Status: http.StatusCreated, Body: out}, nil
}

func (s *Server) handleGetEmployee(ctx context.Context, input *GetEmployeeRequest) (*EmployeeResponse, error) {
	var out EmployeeDTO
	err := s.withTenantAccess(ctx, false, rolesAdminHRSup, func(ctx context.Context, tx pgx.Tx, q *sqlc.Queries, p auth.Principal, _ sqlc.Employer) error {
		e, err := q.GetEmployeeByID(ctx, sqlc.GetEmployeeByIDParams{
			EmployerID: p.EmployerID,
			ID:         input.ID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errNotFound("Persona trabajadora no encontrada.")
			}
			return err
		}
		if p.Role == auth.RoleSupervisor {
			scopes, err := q.ListUserScopeWorkplaceIDs(ctx, sqlc.ListUserScopeWorkplaceIDsParams{
				EmployerID: p.EmployerID,
				UserID:     p.UserID,
			})
			if err != nil {
				return err
			}
			if !slices.Contains(scopes, e.WorkplaceID) {
				return errForbidden("No tienes alcance asignado sobre el centro de trabajo de esta persona.")
			}
		}
		out = toEmployeeDTO(e)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &EmployeeResponse{Status: http.StatusOK, Body: out}, nil
}

func (s *Server) handlePatchEmployee(ctx context.Context, input *PatchEmployeeRequest) (*EmployeeResponse, error) {
	var out EmployeeDTO
	err := s.withTenantAccess(ctx, true, rolesAdminAndHR, func(ctx context.Context, tx pgx.Tx, q *sqlc.Queries, p auth.Principal, emp sqlc.Employer) error {
		cur, err := q.GetEmployeeByID(ctx, sqlc.GetEmployeeByIDParams{
			EmployerID: p.EmployerID,
			ID:         input.ID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errNotFound("Persona trabajadora no encontrada.")
			}
			return err
		}
		before := toEmployeeDTO(cur)

		wpID := cur.WorkplaceID
		if input.Body.WorkplaceID != nil && *input.Body.WorkplaceID != uuid.Nil {
			wpID = *input.Body.WorkplaceID
		}
		empNum := cur.EmployeeNumber
		if input.Body.EmployeeNumber != nil {
			empNum = toPgText(trimPtr(input.Body.EmployeeNumber))
		}
		fullName := cur.FullName
		if input.Body.FullName != nil {
			n := strings.TrimSpace(*input.Body.FullName)
			if n == "" {
				return errValidation("full_name no puede quedar vacío.")
			}
			fullName = n
		}
		position := cur.Position
		if input.Body.Position != nil {
			pos := strings.TrimSpace(*input.Body.Position)
			if pos == "" {
				return errValidation("position no puede quedar vacío.")
			}
			position = pos
		}
		spID := cur.ShiftPolicyID
		if input.Body.ShiftPolicyID != nil {
			spID = uuid.NullUUID{UUID: *input.Body.ShiftPolicyID, Valid: *input.Body.ShiftPolicyID != uuid.Nil}
		}
		modality := cur.WorkModality
		if input.Body.WorkModality != nil {
			modality = *input.Body.WorkModality
		}
		exCode := cur.ExemptionCode
		if input.Body.ExemptionCode != nil {
			exCode = toPgText(trimPtr(input.Body.ExemptionCode))
		}
		regMode := cur.RegistrationMode
		if input.Body.RegistrationMode != nil {
			regMode = *input.Body.RegistrationMode
		}
		hiredOn := cur.HiredOn
		if input.Body.HiredOn != nil {
			d, err := parseOptionalPgDate(input.Body.HiredOn)
			if err != nil {
				return errValidation("hired_on debe tener formato YYYY-MM-DD.")
			}
			hiredOn = d
		}
		terminatedOn := cur.TerminatedOn
		retentionEligible := cur.RetentionEligibleAt
		action := "employee.update"
		if input.Body.TerminatedOn != nil {
			d, err := parseOptionalPgDate(input.Body.TerminatedOn)
			if err != nil {
				return errValidation("terminated_on debe tener formato YYYY-MM-DD.")
			}
			terminatedOn = d
			if d.Valid {
				action = "employee.terminate"
				retMonths := int(emp.RetentionAfterTerminationMonths)
				if retMonths < 12 {
					retMonths = 12
				}
				retentionEligible = pgtype.Date{
					Time:  d.Time.AddDate(0, retMonths, 0),
					Valid: true,
				}
			}
		}
		trainedOn := cur.TrainedOn
		if input.Body.TrainedOn != nil {
			d, err := parseOptionalPgDate(input.Body.TrainedOn)
			if err != nil {
				return errValidation("trained_on debe tener formato YYYY-MM-DD.")
			}
			trainedOn = d
		}

		updated, err := q.UpdateEmployee(ctx, sqlc.UpdateEmployeeParams{
			EmployerID:          p.EmployerID,
			ID:                  cur.ID,
			WorkplaceID:         wpID,
			EmployeeNumber:      empNum,
			FullName:            fullName,
			Position:            position,
			ShiftPolicyID:       spID,
			WorkModality:        modality,
			ExemptionCode:       exCode,
			RegistrationMode:    regMode,
			HiredOn:             hiredOn,
			TerminatedOn:        terminatedOn,
			TrainedOn:           trainedOn,
			RetentionEligibleAt: retentionEligible,
		})
		if err != nil {
			return err
		}
		out = toEmployeeDTO(updated)
		return s.writeTenantAudit(ctx, q, p, action, "employee", cur.ID, before, out)
	})
	if err != nil {
		return nil, err
	}
	return &EmployeeResponse{Status: http.StatusOK, Body: out}, nil
}

func (s *Server) handleListEmployeeAgreements(ctx context.Context, input *ListEmployeeAgreementsRequest) (*ListEmployeeAgreementsResponse, error) {
	var items []EmployeeAgreementDTO
	err := s.withTenantAccess(ctx, false, rolesAdminAndHR, func(ctx context.Context, tx pgx.Tx, q *sqlc.Queries, p auth.Principal, _ sqlc.Employer) error {
		if _, err := q.GetEmployeeByID(ctx, sqlc.GetEmployeeByIDParams{
			EmployerID: p.EmployerID,
			ID:         input.ID,
		}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errNotFound("Persona trabajadora no encontrada.")
			}
			return err
		}
		rows, err := q.ListEmployeeAgreements(ctx, sqlc.ListEmployeeAgreementsParams{
			EmployerID: p.EmployerID,
			EmployeeID: uuid.NullUUID{UUID: input.ID, Valid: true},
		})
		if err != nil {
			return err
		}
		items = make([]EmployeeAgreementDTO, 0, len(rows))
		for _, r := range rows {
			items = append(items, toEmployeeAgreementDTO(r))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	resp := &ListEmployeeAgreementsResponse{}
	resp.Body.Items = items
	return resp, nil
}

func (s *Server) handleCreateEmployeeAgreement(ctx context.Context, input *CreateEmployeeAgreementRequest) (*EmployeeAgreementResponse, error) {
	signedOn, err := parsePgDate(input.Body.SignedOn)
	if err != nil {
		return nil, errValidation("signed_on es obligatorio y debe tener formato YYYY-MM-DD.")
	}
	var docHash []byte
	if input.Body.DocumentSHA256 != nil && strings.TrimSpace(*input.Body.DocumentSHA256) != "" {
		b, err := hex.DecodeString(strings.TrimSpace(*input.Body.DocumentSHA256))
		if err != nil || len(b) != 32 {
			return nil, errValidation("document_sha256 debe ser un hash SHA-256 hexadecimal de 64 caracteres.")
		}
		docHash = b
	}

	var out EmployeeAgreementDTO
	err = s.withTenantAccess(ctx, true, rolesAdminAndHR, func(ctx context.Context, tx pgx.Tx, q *sqlc.Queries, p auth.Principal, _ sqlc.Employer) error {
		if _, err := q.GetEmployeeByID(ctx, sqlc.GetEmployeeByIDParams{
			EmployerID: p.EmployerID,
			ID:         input.ID,
		}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errNotFound("Persona trabajadora no encontrada.")
			}
			return err
		}

		ag, err := q.CreateEmployeeAgreement(ctx, sqlc.CreateEmployeeAgreementParams{
			ID:             newUUIDv7(),
			EmployerID:     p.EmployerID,
			EmployeeID:     uuid.NullUUID{UUID: input.ID, Valid: true},
			Kind:           input.Body.Kind,
			Version:        toPgText(trimPtr(input.Body.Version)),
			SignedOn:       signedOn,
			DocumentSha256: docHash,
			StorageRef:     toPgText(trimPtr(input.Body.StorageRef)),
			RecordedBy:     p.UserID,
		})
		if err != nil {
			return err
		}
		out = toEmployeeAgreementDTO(ag)
		return s.writeTenantAudit(ctx, q, p, "employee_agreement.create", "employee_agreement", ag.ID, nil, out)
	})
	if err != nil {
		return nil, err
	}
	return &EmployeeAgreementResponse{Status: http.StatusCreated, Body: out}, nil
}

// --- DTO helpers ---

func toWorkplaceDTO(w sqlc.Workplace) WorkplaceDTO {
	dto := WorkplaceDTO{
		ID:                        w.ID,
		EmployerID:                w.EmployerID,
		Name:                      w.Name,
		Timezone:                  w.Timezone,
		OfflineEnabled:            w.OfflineEnabled,
		ClockSkewToleranceSeconds: w.ClockSkewToleranceSeconds,
		CreatedAt:                 w.CreatedAt.Time.UTC(),
	}
	if w.SizeBand.Valid {
		s := w.SizeBand.String
		dto.SizeBand = &s
	}
	if w.BusinessDayCutoff.Valid {
		s := formatPgTime(w.BusinessDayCutoff)
		dto.BusinessDayCutoff = &s
	}
	return dto
}

func toShiftPolicyDTO(sp sqlc.ShiftPolicy) ShiftPolicyDTO {
	days := sp.WorkingDays
	if days == nil {
		days = []int16{}
	}
	return ShiftPolicyDTO{
		ID:                   sp.ID,
		EmployerID:           sp.EmployerID,
		Name:                 sp.Name,
		ShiftKind:            sp.ShiftKind,
		DailyOrdinaryMinutes: sp.DailyOrdinaryMinutes,
		WeeklyDistribution:   sp.WeeklyDistribution,
		WorkingDays:          days,
		CreatedAt:            sp.CreatedAt.Time.UTC(),
	}
}

func toEmployeeDTO(e sqlc.Employee) EmployeeDTO {
	dto := EmployeeDTO{
		ID:               e.ID,
		EmployerID:       e.EmployerID,
		WorkplaceID:      e.WorkplaceID,
		FullName:         e.FullName,
		CURP:             e.Curp,
		Position:         e.Position,
		WorkModality:     e.WorkModality,
		RegistrationMode: e.RegistrationMode,
		CreatedAt:        e.CreatedAt.Time.UTC(),
	}
	if e.EmployeeNumber.Valid {
		s := e.EmployeeNumber.String
		dto.EmployeeNumber = &s
	}
	if e.ShiftPolicyID.Valid {
		id := e.ShiftPolicyID.UUID
		dto.ShiftPolicyID = &id
	}
	if e.ExemptionCode.Valid {
		s := e.ExemptionCode.String
		dto.ExemptionCode = &s
	}
	if e.HiredOn.Valid {
		s := e.HiredOn.Time.Format("2006-01-02")
		dto.HiredOn = &s
	}
	if e.TerminatedOn.Valid {
		s := e.TerminatedOn.Time.Format("2006-01-02")
		dto.TerminatedOn = &s
	}
	if e.TrainedOn.Valid {
		s := e.TrainedOn.Time.Format("2006-01-02")
		dto.TrainedOn = &s
	}
	if e.RetentionEligibleAt.Valid {
		s := e.RetentionEligibleAt.Time.Format("2006-01-02")
		dto.RetentionEligibleAt = &s
	}
	return dto
}

func toEmployeeAgreementDTO(ag sqlc.EmployeeAgreement) EmployeeAgreementDTO {
	dto := EmployeeAgreementDTO{
		ID:         ag.ID,
		EmployerID: ag.EmployerID,
		Kind:       ag.Kind,
		SignedOn:   ag.SignedOn.Time.Format("2006-01-02"),
		RecordedBy: ag.RecordedBy,
		RecordedAt: ag.RecordedAt.Time.UTC(),
	}
	if ag.EmployeeID.Valid {
		id := ag.EmployeeID.UUID
		dto.EmployeeID = &id
	}
	if ag.Version.Valid {
		s := ag.Version.String
		dto.Version = &s
	}
	if len(ag.DocumentSha256) > 0 {
		h := hex.EncodeToString(ag.DocumentSha256)
		dto.DocumentSHA256 = &h
	}
	if ag.StorageRef.Valid {
		s := ag.StorageRef.String
		dto.StorageRef = &s
	}
	return dto
}

func parsePgDate(s string) (pgtype.Date, error) {
	t, err := time.Parse("2006-01-02", strings.TrimSpace(s))
	if err != nil {
		return pgtype.Date{}, err
	}
	return pgtype.Date{Time: t, Valid: true}, nil
}

func parseOptionalPgDate(s *string) (pgtype.Date, error) {
	if s == nil || strings.TrimSpace(*s) == "" {
		return pgtype.Date{}, nil
	}
	return parsePgDate(*s)
}

func parseOptionalPgTime(s *string) (pgtype.Time, error) {
	if s == nil || strings.TrimSpace(*s) == "" {
		return pgtype.Time{}, nil
	}
	raw := strings.TrimSpace(*s)
	var t time.Time
	var err error
	if len(raw) == 5 {
		t, err = time.Parse("15:04", raw)
	} else {
		t, err = time.Parse("15:04:05", raw)
	}
	if err != nil {
		return pgtype.Time{}, err
	}
	micros := int64(t.Hour())*3600_000_000 + int64(t.Minute())*60_000_000 + int64(t.Second())*1_000_000
	return pgtype.Time{Microseconds: micros, Valid: true}, nil
}

func formatPgTime(t pgtype.Time) string {
	totalSec := t.Microseconds / 1_000_000
	h := totalSec / 3600
	m := (totalSec % 3600) / 60
	s := totalSec % 60
	return time.Date(0, 1, 1, int(h), int(m), int(s), 0, time.UTC).Format("15:04:05")
}
