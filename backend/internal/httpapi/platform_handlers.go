package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"gitlab.80bits.com/grokbot/registro-jornada-laboral/backend/internal/auth"
	"gitlab.80bits.com/grokbot/registro-jornada-laboral/backend/internal/db"
	"gitlab.80bits.com/grokbot/registro-jornada-laboral/backend/internal/db/sqlc"
)

const SupportTokenHeader = "X-Support-Token"

var baseIncidentTypes = []struct {
	Code string
	Name string
}{
	{Code: "TECHNICAL_FAILURE", Name: "Falla técnica"},
	{Code: "MISSED_CLOCK", Name: "Omisión de marcación"},
	{Code: "INCONSISTENCY_CORRECTION", Name: "Corrección de inconsistencias"},
	{Code: "JUSTIFIED_ABSENCE", Name: "Inasistencia justificada"},
	{Code: "VACATION", Name: "Periodo vacacional"},
	{Code: "DISABILITY", Name: "Incapacidad"},
	{Code: "WORK_COMMISSION", Name: "Comisión de trabajo"},
}

type EmployerDTO struct {
	ID                              uuid.UUID  `json:"id"`
	LegalName                       string     `json:"legal_name"`
	RFC                             *string    `json:"rfc,omitempty"`
	EmployerRegistration            *string    `json:"employer_registration,omitempty"`
	SizeBand                        *string    `json:"size_band,omitempty"`
	RetentionActiveMonths           int32      `json:"retention_active_months"`
	RetentionAfterTerminationMonths int32      `json:"retention_after_termination_months"`
	GeolocationEnabled              bool       `json:"geolocation_enabled"`
	Status                          string     `json:"status"`
	StatusReason                    *string    `json:"status_reason,omitempty"`
	StatusChangedAtUTC              *time.Time `json:"status_changed_at_utc,omitempty"`
	CreatedByUserID                 *uuid.UUID `json:"created_by_user_id,omitempty"`
	CreatedAt                       time.Time  `json:"created_at"`
	UpdatedAt                       time.Time  `json:"updated_at"`
}

type EmployerMetricsDTO struct {
	WorkplacesCount                 int64      `json:"workplaces_count"`
	EmployeesActiveCount            int64      `json:"employees_active_count"`
	EmployeesTotalCount             int64      `json:"employees_total_count"`
	EmployerAdminsActiveCount       int64      `json:"employer_admins_active_count"`
	LastEventRecordedAtUTC          *time.Time `json:"last_event_recorded_at_utc,omitempty"`
	RetentionEligibleEmployeesCount int64      `json:"retention_eligible_employees_count"`
}

type PlatformAdminDTO struct {
	ID               uuid.UUID  `json:"id"`
	EmployerID       uuid.UUID  `json:"employer_id"`
	Email            string     `json:"email"`
	Role             string     `json:"role"`
	Active           bool       `json:"active"`
	InvitationStatus string     `json:"invitation_status"`
	InvitedByUserID  *uuid.UUID `json:"invited_by_user_id,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
}

type CreatePlatformEmployerRequest struct {
	Body struct {
		LegalName                       string  `json:"legal_name"`
		RFC                             *string `json:"rfc,omitempty"`
		EmployerRegistration            *string `json:"employer_registration,omitempty"`
		SizeBand                        *string `json:"size_band,omitempty" enum:"MICRO,SMALL,MEDIUM,LARGE"`
		RetentionActiveMonths           *int32  `json:"retention_active_months,omitempty"`
		RetentionAfterTerminationMonths *int32  `json:"retention_after_termination_months,omitempty"`
		GeolocationEnabled              *bool   `json:"geolocation_enabled,omitempty"`
		InitialAdmin                    *struct {
			Email    string  `json:"email"`
			Password *string `json:"password,omitempty"`
		} `json:"initial_admin,omitempty"`
	}
}

type CreatePlatformEmployerResponse struct {
	Status int
	Body   struct {
		Employer     EmployerDTO       `json:"employer"`
		InitialAdmin *PlatformAdminDTO `json:"initial_admin,omitempty"`
	}
}

type ListPlatformEmployersRequest struct {
	Status    string `query:"status" doc:"Filtro por estado (ACTIVE, SUSPENDED, ARCHIVED)"`
	RFC       string `query:"rfc" doc:"Filtro exacto por RFC"`
	LegalName string `query:"legal_name" doc:"Búsqueda parcial por razón social"`
	Q         string `query:"q" doc:"Búsqueda parcial por razón social o RFC"`
	Cursor    string `query:"cursor" doc:"Cursor UUID de paginación"`
	Limit     int32  `query:"limit" default:"20" minimum:"1" maximum:"100"`
}

type ListPlatformEmployersResponse struct {
	Body struct {
		Items      []EmployerDTO `json:"items"`
		NextCursor *string       `json:"next_cursor,omitempty"`
	}
}

type GetPlatformEmployerRequest struct {
	EmployerID uuid.UUID `path:"employer_id"`
}

type GetPlatformEmployerResponse struct {
	Body struct {
		Employer EmployerDTO        `json:"employer"`
		Metrics  EmployerMetricsDTO `json:"metrics"`
	}
}

type PatchPlatformEmployerRequest struct {
	EmployerID uuid.UUID `path:"employer_id"`
	Body       struct {
		LegalName                       *string `json:"legal_name,omitempty"`
		RFC                             *string `json:"rfc,omitempty"`
		EmployerRegistration            *string `json:"employer_registration,omitempty"`
		SizeBand                        *string `json:"size_band,omitempty" enum:"MICRO,SMALL,MEDIUM,LARGE"`
		RetentionActiveMonths           *int32  `json:"retention_active_months,omitempty"`
		RetentionAfterTerminationMonths *int32  `json:"retention_after_termination_months,omitempty"`
		GeolocationEnabled              *bool   `json:"geolocation_enabled,omitempty"`
		Status                          *string `json:"status,omitempty" enum:"ACTIVE,SUSPENDED,ARCHIVED"`
		Reason                          *string `json:"reason,omitempty"`
	}
}

type PatchPlatformEmployerResponse struct {
	Body EmployerDTO
}

type ListPlatformAdminsRequest struct {
	EmployerID uuid.UUID `path:"employer_id"`
}

type ListPlatformAdminsResponse struct {
	Body struct {
		Items []PlatformAdminDTO `json:"items"`
	}
}

type CreatePlatformAdminRequest struct {
	EmployerID uuid.UUID `path:"employer_id"`
	Body       struct {
		Email    string  `json:"email"`
		Password *string `json:"password,omitempty"`
		Reason   *string `json:"reason,omitempty"`
	}
}

type CreatePlatformAdminResponse struct {
	Status int
	Body   PlatformAdminDTO
}

type PatchPlatformAdminRequest struct {
	EmployerID uuid.UUID `path:"employer_id"`
	UserID     uuid.UUID `path:"user_id"`
	Body       struct {
		Active bool    `json:"active"`
		Reason *string `json:"reason,omitempty"`
	}
}

type PatchPlatformAdminResponse struct {
	Body PlatformAdminDTO
}

type PlatformAuditEntryDTO struct {
	ID               uuid.UUID       `json:"id"`
	ActorUserID      *uuid.UUID      `json:"actor_user_id,omitempty"`
	ActorType        string          `json:"actor_type"`
	Action           string          `json:"action"`
	TargetEmployerID *uuid.UUID      `json:"target_employer_id,omitempty"`
	TargetUserID     *uuid.UUID      `json:"target_user_id,omitempty"`
	Reason           *string         `json:"reason,omitempty"`
	Metadata         json.RawMessage `json:"metadata"`
	RequestID        *string         `json:"request_id,omitempty"`
	CreatedAtUTC     time.Time       `json:"created_at_utc"`
}

type ListPlatformAuditLogRequest struct {
	ActorUserID      string `query:"actor_user_id"`
	Action           string `query:"action"`
	TargetEmployerID string `query:"target_employer_id"`
	DateFrom         string `query:"date_from"`
	DateTo           string `query:"date_to"`
	Limit            int32  `query:"limit" default:"50" minimum:"1" maximum:"200"`
	Offset           int32  `query:"offset" default:"0" minimum:"0"`
}

type ListPlatformAuditLogResponse struct {
	Body struct {
		Items []PlatformAuditEntryDTO `json:"items"`
	}
}

type CreateSupportSessionRequest struct {
	EmployerID uuid.UUID `path:"employer_id"`
	Body       struct {
		Reason string `json:"reason"`
	}
}

type CreateSupportSessionResponse struct {
	Status int
	Body   struct {
		SupportToken string    `json:"support_token"`
		EmployerID   uuid.UUID `json:"employer_id"`
		ExpiresAtUTC time.Time `json:"expires_at_utc"`
		ReadOnly     bool      `json:"read_only"`
	}
}

type SupportAuditLogRequest struct {
	EmployerID   uuid.UUID `path:"employer_id"`
	SupportToken string    `header:"X-Support-Token"`
	Limit        int32     `query:"limit" default:"50" minimum:"1" maximum:"200"`
	Offset       int32     `query:"offset" default:"0" minimum:"0"`
}

type TenantAuditEntryDTO struct {
	ID            uuid.UUID       `json:"id"`
	EmployerID    *uuid.UUID      `json:"employer_id,omitempty"`
	ActorType     string          `json:"actor_type"`
	ActorID       *uuid.UUID      `json:"actor_id,omitempty"`
	Action        string          `json:"action"`
	EntityType    *string         `json:"entity_type,omitempty"`
	EntityID      *uuid.UUID      `json:"entity_id,omitempty"`
	BeforeValue   json.RawMessage `json:"before_value,omitempty"`
	AfterValue    json.RawMessage `json:"after_value,omitempty"`
	RequestID     *string         `json:"request_id,omitempty"`
	OccurredAtUTC time.Time       `json:"occurred_at_utc"`
}

type SupportAuditLogResponse struct {
	Body struct {
		Items []TenantAuditEntryDTO `json:"items"`
	}
}

type SupportAttendanceEventsRequest struct {
	EmployerID   uuid.UUID `path:"employer_id"`
	SupportToken string    `header:"X-Support-Token"`
	Limit        int32     `query:"limit" default:"50" minimum:"1" maximum:"200"`
	Offset       int32     `query:"offset" default:"0" minimum:"0"`
}

type SupportAttendanceEventDTO struct {
	ID             uuid.UUID `json:"id"`
	SeqNo          int64     `json:"seq_no"`
	EmployeeID     uuid.UUID `json:"employee_id"`
	WorkplaceID    uuid.UUID `json:"workplace_id"`
	EventType      string    `json:"event_type"`
	Modality       string    `json:"modality"`
	Source         string    `json:"source"`
	OccurredAtUTC  time.Time `json:"occurred_at_utc"`
	RecordedAtUTC  time.Time `json:"recorded_at_utc"`
	RequiresReview bool      `json:"requires_review"`
	ReviewReasons  []string  `json:"review_reasons"`
}

type SupportAttendanceEventsResponse struct {
	Body struct {
		Items []SupportAttendanceEventDTO `json:"items"`
	}
}

func (s *Server) registerPlatformRoutes() {
	huma.Register(s.api, huma.Operation{
		OperationID:   "post-platform-employers",
		Method:        http.MethodPost,
		Path:          "/v1/platform/employers",
		Summary:       "Dar de alta un nuevo tenant (empleador) con catálogos base y admin inicial opcional",
		Tags:          []string{"platform"},
		DefaultStatus: http.StatusCreated,
	}, s.handleCreatePlatformEmployer)

	huma.Register(s.api, huma.Operation{
		OperationID: "get-platform-employers",
		Method:      http.MethodGet,
		Path:        "/v1/platform/employers",
		Summary:     "Listar tenants con filtros y paginación por cursor",
		Tags:        []string{"platform"},
	}, s.handleListPlatformEmployers)

	huma.Register(s.api, huma.Operation{
		OperationID: "get-platform-employer",
		Method:      http.MethodGet,
		Path:        "/v1/platform/employers/{employer_id}",
		Summary:     "Consultar detalle y métricas agregadas de un tenant",
		Tags:        []string{"platform"},
	}, s.handleGetPlatformEmployer)

	huma.Register(s.api, huma.Operation{
		OperationID: "patch-platform-employer",
		Method:      http.MethodPatch,
		Path:        "/v1/platform/employers/{employer_id}",
		Summary:     "Actualizar metadatos o cambiar el estado de ciclo de vida del tenant",
		Tags:        []string{"platform"},
	}, s.handlePatchPlatformEmployer)

	huma.Register(s.api, huma.Operation{
		OperationID: "get-platform-employer-admins",
		Method:      http.MethodGet,
		Path:        "/v1/platform/employers/{employer_id}/admins",
		Summary:     "Listar administradores (employer_admin) de un tenant",
		Tags:        []string{"platform"},
	}, s.handleListPlatformAdmins)

	huma.Register(s.api, huma.Operation{
		OperationID:   "post-platform-employer-admins",
		Method:        http.MethodPost,
		Path:          "/v1/platform/employers/{employer_id}/admins",
		Summary:       "Crear o invitar un employer_admin para un tenant",
		Tags:          []string{"platform"},
		DefaultStatus: http.StatusCreated,
	}, s.handleCreatePlatformAdmin)

	huma.Register(s.api, huma.Operation{
		OperationID: "patch-platform-employer-admin",
		Method:      http.MethodPatch,
		Path:        "/v1/platform/employers/{employer_id}/admins/{user_id}",
		Summary:     "Activar o desactivar un employer_admin",
		Tags:        []string{"platform"},
	}, s.handlePatchPlatformAdmin)

	huma.Register(s.api, huma.Operation{
		OperationID: "get-platform-audit-log",
		Method:      http.MethodGet,
		Path:        "/v1/platform/audit-log",
		Summary:     "Consultar la bitácora inmutable de plataforma (platform_audit_log)",
		Tags:        []string{"platform"},
	}, s.handleListPlatformAuditLog)

	huma.Register(s.api, huma.Operation{
		OperationID:   "post-platform-support-sessions",
		Method:        http.MethodPost,
		Path:          "/v1/platform/employers/{employer_id}/support-sessions",
		Summary:       "Abrir una vista de soporte de solo lectura acotada a un tenant",
		Tags:          []string{"platform"},
		DefaultStatus: http.StatusCreated,
	}, s.handleCreateSupportSession)

	huma.Register(s.api, huma.Operation{
		OperationID: "get-platform-support-audit-log",
		Method:      http.MethodGet,
		Path:        "/v1/platform/employers/{employer_id}/support/audit/log",
		Summary:     "Leer bitácora del tenant en vista de soporte de solo lectura",
		Tags:        []string{"platform"},
	}, s.handleSupportAuditLog)

	huma.Register(s.api, huma.Operation{
		OperationID: "get-platform-support-attendance-events",
		Method:      http.MethodGet,
		Path:        "/v1/platform/employers/{employer_id}/support/attendance/events",
		Summary:     "Leer eventos de jornada del tenant en vista de soporte de solo lectura",
		Tags:        []string{"platform"},
	}, s.handleSupportAttendanceEvents)

	// Cualquier intento de escritura bajo /v1/platform/employers/{employer_id}/support/* responde 403 SUPPORT_READ_ONLY (SA-17).
	s.router.HandleFunc("/v1/platform/employers/{employer_id}/support/*", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			writeProblemHTTP(w, NewProblem(http.StatusNotFound, CodeNotFound, "Recurso de soporte no encontrado."))
			return
		}
		if _, err := requirePlatform(r.Context()); err != nil {
			var pe *ProblemError
			if errors.As(err, &pe) {
				writeProblemHTTP(w, pe)
				return
			}
			writeProblemHTTP(w, NewProblem(http.StatusForbidden, CodeForbidden, "Acceso denegado."))
			return
		}
		writeProblemHTTP(w, NewProblem(http.StatusForbidden, CodeSupportReadOnly, "La vista de soporte es estrictamente de solo lectura."))
	})
}

func writeProblemHTTP(w http.ResponseWriter, p *ProblemError) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(p.Status)
	_ = json.NewEncoder(w).Encode(p)
}

func (s *Server) handleCreatePlatformEmployer(ctx context.Context, input *CreatePlatformEmployerRequest) (*CreatePlatformEmployerResponse, error) {
	p, err := requirePlatform(ctx)
	if err != nil {
		return nil, err
	}
	if s.pool == nil {
		return nil, NewProblem(http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "La base de datos no está configurada.")
	}

	legalName := strings.TrimSpace(input.Body.LegalName)
	rfc := trimPtr(input.Body.RFC)
	if rfc != nil {
		upper := strings.ToUpper(*rfc)
		rfc = &upper
	}
	empReg := trimPtr(input.Body.EmployerRegistration)
	if legalName == "" {
		return nil, errValidation("legal_name es obligatorio.")
	}
	if rfc == nil && empReg == nil {
		return nil, errValidation("Se requiere al menos rfc o employer_registration.")
	}

	retActive := int32(12)
	if input.Body.RetentionActiveMonths != nil {
		retActive = *input.Body.RetentionActiveMonths
	}
	retTerm := int32(12)
	if input.Body.RetentionAfterTerminationMonths != nil {
		retTerm = *input.Body.RetentionAfterTerminationMonths
	}
	if retActive < 12 || retTerm < 12 {
		return nil, NewProblem(http.StatusUnprocessableEntity, CodeRetentionBelowMinimum, "La retención mínima legal es de 12 meses activos y 12 meses posteriores a la baja.")
	}

	geoEnabled := false
	if input.Body.GeolocationEnabled != nil {
		geoEnabled = *input.Body.GeolocationEnabled
	}

	var initAdminEmail string
	var initAdminPassHash pgtype.Text
	var initAdminActive bool
	if input.Body.InitialAdmin != nil {
		initAdminEmail = strings.TrimSpace(input.Body.InitialAdmin.Email)
		if initAdminEmail == "" {
			return nil, errValidation("initial_admin.email es obligatorio cuando se envía initial_admin.")
		}
		if input.Body.InitialAdmin.Password != nil && strings.TrimSpace(*input.Body.InitialAdmin.Password) != "" {
			h, err := auth.HashPassword(*input.Body.InitialAdmin.Password)
			if err != nil {
				return nil, errValidation("Contraseña inválida para initial_admin.")
			}
			initAdminPassHash = pgtype.Text{String: h, Valid: true}
			initAdminActive = true
		}
	}

	empID := newUUIDv7()
	now := s.clock.Now().UTC()
	var createdEmp sqlc.Employer
	var createdAdmin *sqlc.User

	err = db.WithPlatformTenantTx(ctx, s.pool, empID, func(ctx context.Context, tx pgx.Tx) error {
		q := sqlc.New(tx)

		var err error
		createdEmp, err = q.CreateEmployer(ctx, sqlc.CreateEmployerParams{
			ID:                              empID,
			LegalName:                       legalName,
			Rfc:                             toPgText(rfc),
			EmployerRegistration:            toPgText(empReg),
			SizeBand:                        toPgText(input.Body.SizeBand),
			RetentionActiveMonths:           retActive,
			RetentionAfterTerminationMonths: retTerm,
			GeolocationEnabled:              geoEnabled,
			CreatedByUserID:                 uuid.NullUUID{UUID: p.UserID, Valid: true},
		})
		if err != nil {
			if isUniqueViolation(err) {
				return errConflict(CodeConflict, "Ya existe un empleador registrado con ese RFC.")
			}
			return err
		}

		// Sembrar ledger_heads con hash génesis de 32 bytes en cero.
		if err := q.InitLedgerHead(ctx, sqlc.InitLedgerHeadParams{
			EmployerID: empID,
			LastHash:   make([]byte, 32),
		}); err != nil {
			return err
		}

		// Sembrar política de aclaraciones D6 por defecto (15 días naturales).
		if err := q.InitEmployerDisputePolicy(ctx, empID); err != nil {
			return err
		}

		// Sembrar catálogo base de 7 incidencias (STPS Segunda VIII).
		for _, it := range baseIncidentTypes {
			if err := q.InsertSystemIncidentType(ctx, sqlc.InsertSystemIncidentTypeParams{
				ID:         newUUIDv7(),
				EmployerID: empID,
				Code:       it.Code,
				Name:       it.Name,
			}); err != nil {
				return err
			}
		}

		var targetUser uuid.NullUUID
		if initAdminEmail != "" {
			u, err := q.CreateEmployerAdminUser(ctx, sqlc.CreateEmployerAdminUserParams{
				ID:              newUUIDv7(),
				EmployerID:      uuid.NullUUID{UUID: empID, Valid: true},
				Email:           pgtype.Text{String: initAdminEmail, Valid: true},
				PasswordHash:    initAdminPassHash,
				InvitedByUserID: uuid.NullUUID{UUID: p.UserID, Valid: true},
				Active:          initAdminActive,
			})
			if err != nil {
				if isUniqueViolation(err) {
					return errConflict(CodeConflict, "Ya existe un usuario con ese correo en el tenant.")
				}
				return err
			}
			createdAdmin = &u
			targetUser = uuid.NullUUID{UUID: u.ID, Valid: true}
		}

		meta, _ := json.Marshal(map[string]any{
			"legal_name": legalName,
			"has_admin":  createdAdmin != nil,
		})
		if _, err := q.InsertPlatformAuditLog(ctx, sqlc.InsertPlatformAuditLogParams{
			ID:               newUUIDv7(),
			ActorUserID:      uuid.NullUUID{UUID: p.UserID, Valid: true},
			ActorType:        "SUPER_ADMIN",
			Action:           "tenant.create",
			TargetEmployerID: uuid.NullUUID{UUID: empID, Valid: true},
			TargetUserID:     targetUser,
			Metadata:         meta,
			RequestID:        pgtype.Text{String: RequestIDFromContext(ctx), Valid: RequestIDFromContext(ctx) != ""},
			CreatedAtUtc:     pgtype.Timestamptz{Time: now, Valid: true},
		}); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	resp := &CreatePlatformEmployerResponse{Status: http.StatusCreated}
	resp.Body.Employer = toEmployerDTO(createdEmp)
	if createdAdmin != nil {
		dto := toPlatformAdminDTO(*createdAdmin)
		resp.Body.InitialAdmin = &dto
	}
	return resp, nil
}

func (s *Server) handleListPlatformEmployers(ctx context.Context, input *ListPlatformEmployersRequest) (*ListPlatformEmployersResponse, error) {
	if _, err := requirePlatform(ctx); err != nil {
		return nil, err
	}
	if s.pool == nil {
		return nil, NewProblem(http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "La base de datos no está configurada.")
	}

	limit := input.Limit
	if limit <= 0 {
		limit = 20
	}
	var cursor uuid.NullUUID
	if strings.TrimSpace(input.Cursor) != "" {
		id, err := uuid.Parse(strings.TrimSpace(input.Cursor))
		if err != nil {
			return nil, errValidation("cursor debe ser un UUID válido.")
		}
		cursor = uuid.NullUUID{UUID: id, Valid: true}
	}

	var rows []sqlc.Employer
	err := db.WithPlatformTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		rows, err = sqlc.New(tx).ListEmployersPlatform(ctx, sqlc.ListEmployersPlatformParams{
			Limit:     limit + 1,
			Status:    toPgTextStr(input.Status),
			Rfc:       toPgTextStr(input.RFC),
			LegalName: toPgTextStr(input.LegalName),
			Q:         toPgTextStr(input.Q),
			CursorID:  cursor,
		})
		return err
	})
	if err != nil {
		return nil, err
	}

	var nextCursor *string
	if int32(len(rows)) > limit {
		rows = rows[:limit]
		nc := rows[len(rows)-1].ID.String()
		nextCursor = &nc
	}

	items := make([]EmployerDTO, 0, len(rows))
	for _, r := range rows {
		items = append(items, toEmployerDTO(r))
	}

	resp := &ListPlatformEmployersResponse{}
	resp.Body.Items = items
	resp.Body.NextCursor = nextCursor
	return resp, nil
}

func (s *Server) handleGetPlatformEmployer(ctx context.Context, input *GetPlatformEmployerRequest) (*GetPlatformEmployerResponse, error) {
	if _, err := requirePlatform(ctx); err != nil {
		return nil, err
	}
	if s.pool == nil {
		return nil, NewProblem(http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "La base de datos no está configurada.")
	}

	var emp sqlc.Employer
	var metrics sqlc.GetEmployerMetricsRow

	err := db.WithSupportReadOnlyTx(ctx, s.pool, input.EmployerID, func(ctx context.Context, tx pgx.Tx) error {
		q := sqlc.New(tx)
		var err error
		emp, err = q.GetEmployerByID(ctx, input.EmployerID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errNotFound("Empleador no encontrado.")
			}
			return err
		}
		metrics, err = q.GetEmployerMetrics(ctx, input.EmployerID)
		return err
	})
	if err != nil {
		return nil, err
	}

	var lastEvt *time.Time
	if ts, ok := metrics.LastEventRecordedAtUtc.(time.Time); ok {
		u := ts.UTC()
		lastEvt = &u
	}

	resp := &GetPlatformEmployerResponse{}
	resp.Body.Employer = toEmployerDTO(emp)
	resp.Body.Metrics = EmployerMetricsDTO{
		WorkplacesCount:                 metrics.WorkplacesCount,
		EmployeesActiveCount:            metrics.EmployeesActiveCount,
		EmployeesTotalCount:             metrics.EmployeesTotalCount,
		EmployerAdminsActiveCount:       metrics.EmployerAdminsActiveCount,
		LastEventRecordedAtUTC:          lastEvt,
		RetentionEligibleEmployeesCount: metrics.RetentionEligibleEmployeesCount,
	}
	return resp, nil
}

func (s *Server) handlePatchPlatformEmployer(ctx context.Context, input *PatchPlatformEmployerRequest) (*PatchPlatformEmployerResponse, error) {
	p, err := requirePlatform(ctx)
	if err != nil {
		return nil, err
	}
	if s.pool == nil {
		return nil, NewProblem(http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "La base de datos no está configurada.")
	}

	now := s.clock.Now().UTC()
	var updated sqlc.Employer

	err = db.WithPlatformTenantTx(ctx, s.pool, input.EmployerID, func(ctx context.Context, tx pgx.Tx) error {
		q := sqlc.New(tx)
		cur, err := q.GetEmployerByID(ctx, input.EmployerID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errNotFound("Empleador no encontrado.")
			}
			return err
		}

		legalName := cur.LegalName
		if input.Body.LegalName != nil {
			ln := strings.TrimSpace(*input.Body.LegalName)
			if ln == "" {
				return errValidation("legal_name no puede quedar vacío.")
			}
			legalName = ln
		}
		rfc := cur.Rfc
		if input.Body.RFC != nil {
			trimmed := strings.ToUpper(strings.TrimSpace(*input.Body.RFC))
			rfc = pgtype.Text{String: trimmed, Valid: trimmed != ""}
		}
		empReg := cur.EmployerRegistration
		if input.Body.EmployerRegistration != nil {
			trimmed := strings.TrimSpace(*input.Body.EmployerRegistration)
			empReg = pgtype.Text{String: trimmed, Valid: trimmed != ""}
		}
		if !rfc.Valid && !empReg.Valid {
			return errValidation("Se requiere al menos rfc o employer_registration.")
		}

		sizeBand := cur.SizeBand
		if input.Body.SizeBand != nil {
			sizeBand = pgtype.Text{String: *input.Body.SizeBand, Valid: true}
		}
		retActive := cur.RetentionActiveMonths
		if input.Body.RetentionActiveMonths != nil {
			retActive = *input.Body.RetentionActiveMonths
		}
		retTerm := cur.RetentionAfterTerminationMonths
		if input.Body.RetentionAfterTerminationMonths != nil {
			retTerm = *input.Body.RetentionAfterTerminationMonths
		}
		if retActive < 12 || retTerm < 12 {
			return NewProblem(http.StatusUnprocessableEntity, CodeRetentionBelowMinimum, "La retención mínima legal es de 12 meses.")
		}
		geo := cur.GeolocationEnabled
		if input.Body.GeolocationEnabled != nil {
			geo = *input.Body.GeolocationEnabled
		}

		status := cur.Status
		statusReason := cur.StatusReason
		statusChangedAt := cur.StatusChangedAtUtc
		auditAction := "tenant.update"
		var auditReason pgtype.Text
		if input.Body.Reason != nil && strings.TrimSpace(*input.Body.Reason) != "" {
			auditReason = pgtype.Text{String: strings.TrimSpace(*input.Body.Reason), Valid: true}
		}

		if input.Body.Status != nil && *input.Body.Status != cur.Status {
			nextStatus := *input.Body.Status
			if !auditReason.Valid {
				return NewProblem(http.StatusUnprocessableEntity, CodeReasonRequired, "Se requiere un motivo (reason) al cambiar el estado del tenant.")
			}
			action, ok := allowedTenantStatusTransition(cur.Status, nextStatus)
			if !ok {
				return errConflict(CodeInvalidTenantStatusTransition, "Transición de estado de tenant no permitida: "+cur.Status+" -> "+nextStatus)
			}
			status = nextStatus
			statusReason = auditReason
			statusChangedAt = pgtype.Timestamptz{Time: now, Valid: true}
			auditAction = action
		}

		updated, err = q.UpdateEmployerPlatform(ctx, sqlc.UpdateEmployerPlatformParams{
			ID:                              cur.ID,
			LegalName:                       legalName,
			Rfc:                             rfc,
			EmployerRegistration:            empReg,
			SizeBand:                        sizeBand,
			RetentionActiveMonths:           retActive,
			RetentionAfterTerminationMonths: retTerm,
			GeolocationEnabled:              geo,
			Status:                          status,
			StatusReason:                    statusReason,
			StatusChangedAtUtc:              statusChangedAt,
			UpdatedAt:                       pgtype.Timestamptz{Time: now, Valid: true},
		})
		if err != nil {
			if isUniqueViolation(err) {
				return errConflict(CodeConflict, "Ya existe otro empleador con ese RFC.")
			}
			return err
		}

		if status == "ARCHIVED" && cur.Status != "ARCHIVED" {
			if err := q.RevokeAllEmployerRefreshSessions(ctx, sqlc.RevokeAllEmployerRefreshSessionsParams{
				EmployerID: uuid.NullUUID{UUID: cur.ID, Valid: true},
				RevokedAt:  pgtype.Timestamptz{Time: now, Valid: true},
			}); err != nil {
				return err
			}
		}

		meta, _ := json.Marshal(map[string]any{
			"previous_status": cur.Status,
			"new_status":      status,
		})
		if _, err := q.InsertPlatformAuditLog(ctx, sqlc.InsertPlatformAuditLogParams{
			ID:               newUUIDv7(),
			ActorUserID:      uuid.NullUUID{UUID: p.UserID, Valid: true},
			ActorType:        "SUPER_ADMIN",
			Action:           auditAction,
			TargetEmployerID: uuid.NullUUID{UUID: cur.ID, Valid: true},
			Reason:           auditReason,
			Metadata:         meta,
			RequestID:        pgtype.Text{String: RequestIDFromContext(ctx), Valid: RequestIDFromContext(ctx) != ""},
			CreatedAtUtc:     pgtype.Timestamptz{Time: now, Valid: true},
		}); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return &PatchPlatformEmployerResponse{Body: toEmployerDTO(updated)}, nil
}

func allowedTenantStatusTransition(from, to string) (string, bool) {
	switch from + "->" + to {
	case "ACTIVE->SUSPENDED":
		return "tenant.suspend", true
	case "SUSPENDED->ACTIVE":
		return "tenant.reactivate", true
	case "ACTIVE->ARCHIVED", "SUSPENDED->ARCHIVED":
		return "tenant.archive", true
	case "ARCHIVED->ACTIVE":
		return "tenant.reactivate", true
	default:
		return "", false
	}
}

func (s *Server) handleListPlatformAdmins(ctx context.Context, input *ListPlatformAdminsRequest) (*ListPlatformAdminsResponse, error) {
	if _, err := requirePlatform(ctx); err != nil {
		return nil, err
	}
	if s.pool == nil {
		return nil, NewProblem(http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "La base de datos no está configurada.")
	}

	var rows []sqlc.User
	err := db.WithPlatformTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		q := sqlc.New(tx)
		if _, err := q.GetEmployerByID(ctx, input.EmployerID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errNotFound("Empleador no encontrado.")
			}
			return err
		}
		var err error
		rows, err = q.ListEmployerAdmins(ctx, uuid.NullUUID{UUID: input.EmployerID, Valid: true})
		return err
	})
	if err != nil {
		return nil, err
	}

	items := make([]PlatformAdminDTO, 0, len(rows))
	for _, u := range rows {
		items = append(items, toPlatformAdminDTO(u))
	}
	resp := &ListPlatformAdminsResponse{}
	resp.Body.Items = items
	return resp, nil
}

func (s *Server) handleCreatePlatformAdmin(ctx context.Context, input *CreatePlatformAdminRequest) (*CreatePlatformAdminResponse, error) {
	p, err := requirePlatform(ctx)
	if err != nil {
		return nil, err
	}
	if s.pool == nil {
		return nil, NewProblem(http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "La base de datos no está configurada.")
	}

	email := strings.TrimSpace(input.Body.Email)
	if email == "" {
		return nil, errValidation("email es obligatorio.")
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

	now := s.clock.Now().UTC()
	var created sqlc.User

	err = db.WithPlatformTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		q := sqlc.New(tx)
		if _, err := q.GetEmployerByID(ctx, input.EmployerID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errNotFound("Empleador no encontrado.")
			}
			return err
		}

		var err error
		created, err = q.CreateEmployerAdminUser(ctx, sqlc.CreateEmployerAdminUserParams{
			ID:              newUUIDv7(),
			EmployerID:      uuid.NullUUID{UUID: input.EmployerID, Valid: true},
			Email:           pgtype.Text{String: email, Valid: true},
			PasswordHash:    passHash,
			InvitedByUserID: uuid.NullUUID{UUID: p.UserID, Valid: true},
			Active:          active,
		})
		if err != nil {
			if isUniqueViolation(err) {
				return errConflict(CodeConflict, "Ya existe un usuario con ese correo en el empleador.")
			}
			return err
		}

		meta, _ := json.Marshal(map[string]any{"email": email, "active": active})
		if _, err := q.InsertPlatformAuditLog(ctx, sqlc.InsertPlatformAuditLogParams{
			ID:               newUUIDv7(),
			ActorUserID:      uuid.NullUUID{UUID: p.UserID, Valid: true},
			ActorType:        "SUPER_ADMIN",
			Action:           "tenant_admin.create",
			TargetEmployerID: uuid.NullUUID{UUID: input.EmployerID, Valid: true},
			TargetUserID:     uuid.NullUUID{UUID: created.ID, Valid: true},
			Reason:           toPgText(trimPtr(input.Body.Reason)),
			Metadata:         meta,
			RequestID:        pgtype.Text{String: RequestIDFromContext(ctx), Valid: RequestIDFromContext(ctx) != ""},
			CreatedAtUtc:     pgtype.Timestamptz{Time: now, Valid: true},
		}); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return &CreatePlatformAdminResponse{
		Status: http.StatusCreated,
		Body:   toPlatformAdminDTO(created),
	}, nil
}

func (s *Server) handlePatchPlatformAdmin(ctx context.Context, input *PatchPlatformAdminRequest) (*PatchPlatformAdminResponse, error) {
	p, err := requirePlatform(ctx)
	if err != nil {
		return nil, err
	}
	if s.pool == nil {
		return nil, NewProblem(http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "La base de datos no está configurada.")
	}

	now := s.clock.Now().UTC()
	var updated sqlc.User

	err = db.WithPlatformTenantTx(ctx, s.pool, input.EmployerID, func(ctx context.Context, tx pgx.Tx) error {
		q := sqlc.New(tx)
		cur, err := q.GetEmployerAdminByID(ctx, sqlc.GetEmployerAdminByIDParams{
			EmployerID: uuid.NullUUID{UUID: input.EmployerID, Valid: true},
			ID:         input.UserID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errNotFound("Administrador del tenant no encontrado.")
			}
			return err
		}

		updated, err = q.UpdateEmployerAdminActive(ctx, sqlc.UpdateEmployerAdminActiveParams{
			EmployerID: uuid.NullUUID{UUID: input.EmployerID, Valid: true},
			ID:         input.UserID,
			Active:     input.Body.Active,
		})
		if err != nil {
			return err
		}

		action := "tenant_admin.activate"
		if !input.Body.Active {
			action = "tenant_admin.deactivate"
			if err := q.RevokeAllUserRefreshSessions(ctx, sqlc.RevokeAllUserRefreshSessionsParams{
				UserID:    cur.ID,
				RevokedAt: pgtype.Timestamptz{Time: now, Valid: true},
			}); err != nil {
				return err
			}
		}

		meta, _ := json.Marshal(map[string]any{"active": input.Body.Active})
		if _, err := q.InsertPlatformAuditLog(ctx, sqlc.InsertPlatformAuditLogParams{
			ID:               newUUIDv7(),
			ActorUserID:      uuid.NullUUID{UUID: p.UserID, Valid: true},
			ActorType:        "SUPER_ADMIN",
			Action:           action,
			TargetEmployerID: uuid.NullUUID{UUID: input.EmployerID, Valid: true},
			TargetUserID:     uuid.NullUUID{UUID: cur.ID, Valid: true},
			Reason:           toPgText(trimPtr(input.Body.Reason)),
			Metadata:         meta,
			RequestID:        pgtype.Text{String: RequestIDFromContext(ctx), Valid: RequestIDFromContext(ctx) != ""},
			CreatedAtUtc:     pgtype.Timestamptz{Time: now, Valid: true},
		}); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return &PatchPlatformAdminResponse{Body: toPlatformAdminDTO(updated)}, nil
}

func (s *Server) handleListPlatformAuditLog(ctx context.Context, input *ListPlatformAuditLogRequest) (*ListPlatformAuditLogResponse, error) {
	if _, err := requirePlatform(ctx); err != nil {
		return nil, err
	}
	if s.pool == nil {
		return nil, NewProblem(http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "La base de datos no está configurada.")
	}

	params := sqlc.FilterPlatformAuditLogsParams{
		Limit:  input.Limit,
		Offset: input.Offset,
		Action: toPgTextStr(input.Action),
	}
	if params.Limit <= 0 {
		params.Limit = 50
	}
	if s := strings.TrimSpace(input.ActorUserID); s != "" {
		id, err := uuid.Parse(s)
		if err != nil {
			return nil, errValidation("actor_user_id debe ser un UUID válido.")
		}
		params.ActorUserID = uuid.NullUUID{UUID: id, Valid: true}
	}
	if s := strings.TrimSpace(input.TargetEmployerID); s != "" {
		id, err := uuid.Parse(s)
		if err != nil {
			return nil, errValidation("target_employer_id debe ser un UUID válido.")
		}
		params.TargetEmployerID = uuid.NullUUID{UUID: id, Valid: true}
	}
	if s := strings.TrimSpace(input.DateFrom); s != "" {
		t, err := time.Parse(time.RFC3339, s)
		if err != nil {
			return nil, errValidation("date_from debe estar en formato RFC 3339.")
		}
		params.DateFrom = pgtype.Timestamptz{Time: t.UTC(), Valid: true}
	}
	if s := strings.TrimSpace(input.DateTo); s != "" {
		t, err := time.Parse(time.RFC3339, s)
		if err != nil {
			return nil, errValidation("date_to debe estar en formato RFC 3339.")
		}
		params.DateTo = pgtype.Timestamptz{Time: t.UTC(), Valid: true}
	}

	var rows []sqlc.PlatformAuditLog
	err := db.WithPlatformTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		rows, err = sqlc.New(tx).FilterPlatformAuditLogs(ctx, params)
		return err
	})
	if err != nil {
		return nil, err
	}

	items := make([]PlatformAuditEntryDTO, 0, len(rows))
	for _, r := range rows {
		entry := PlatformAuditEntryDTO{
			ID:           r.ID,
			ActorType:    r.ActorType,
			Action:       r.Action,
			Metadata:     r.Metadata,
			CreatedAtUTC: r.CreatedAtUtc.Time.UTC(),
		}
		if r.ActorUserID.Valid {
			id := r.ActorUserID.UUID
			entry.ActorUserID = &id
		}
		if r.TargetEmployerID.Valid {
			id := r.TargetEmployerID.UUID
			entry.TargetEmployerID = &id
		}
		if r.TargetUserID.Valid {
			id := r.TargetUserID.UUID
			entry.TargetUserID = &id
		}
		if r.Reason.Valid {
			s := r.Reason.String
			entry.Reason = &s
		}
		if r.RequestID.Valid {
			s := r.RequestID.String
			entry.RequestID = &s
		}
		items = append(items, entry)
	}

	resp := &ListPlatformAuditLogResponse{}
	resp.Body.Items = items
	return resp, nil
}

func (s *Server) handleCreateSupportSession(ctx context.Context, input *CreateSupportSessionRequest) (*CreateSupportSessionResponse, error) {
	p, err := requirePlatform(ctx)
	if err != nil {
		return nil, err
	}
	if s.pool == nil {
		return nil, NewProblem(http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "La base de datos no está configurada.")
	}

	reason := strings.TrimSpace(input.Body.Reason)
	if reason == "" {
		return nil, NewProblem(http.StatusUnprocessableEntity, CodeReasonRequired, "Se requiere un motivo (reason) para abrir la vista de soporte.")
	}

	now := s.clock.Now().UTC()
	reqID := RequestIDFromContext(ctx)

	err = db.WithPlatformTenantTx(ctx, s.pool, input.EmployerID, func(ctx context.Context, tx pgx.Tx) error {
		q := sqlc.New(tx)
		if _, err := q.GetEmployerByID(ctx, input.EmployerID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errNotFound("Empleador no encontrado.")
			}
			return err
		}

		meta, _ := json.Marshal(map[string]any{"read_only": true})
		if _, err := q.InsertPlatformAuditLog(ctx, sqlc.InsertPlatformAuditLogParams{
			ID:               newUUIDv7(),
			ActorUserID:      uuid.NullUUID{UUID: p.UserID, Valid: true},
			ActorType:        "SUPER_ADMIN",
			Action:           "support.view",
			TargetEmployerID: uuid.NullUUID{UUID: input.EmployerID, Valid: true},
			Reason:           pgtype.Text{String: reason, Valid: true},
			Metadata:         meta,
			RequestID:        pgtype.Text{String: reqID, Valid: reqID != ""},
			CreatedAtUtc:     pgtype.Timestamptz{Time: now, Valid: true},
		}); err != nil {
			return err
		}

		afterVal, _ := json.Marshal(map[string]any{"reason": reason, "read_only": true})
		if _, err := q.InsertTenantAuditLog(ctx, sqlc.InsertTenantAuditLogParams{
			ID:            newUUIDv7(),
			EmployerID:    uuid.NullUUID{UUID: input.EmployerID, Valid: true},
			ActorType:     "PLATFORM",
			ActorID:       uuid.NullUUID{UUID: p.UserID, Valid: true},
			Action:        "support.view",
			EntityType:    pgtype.Text{String: "employer", Valid: true},
			EntityID:      uuid.NullUUID{UUID: input.EmployerID, Valid: true},
			AfterValue:    afterVal,
			RequestID:     pgtype.Text{String: reqID, Valid: reqID != ""},
			OccurredAtUtc: pgtype.Timestamptz{Time: now, Valid: true},
		}); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	tok, exp, err := s.tokens.SignSupportToken(p.UserID, input.EmployerID, reason)
	if err != nil {
		return nil, err
	}

	resp := &CreateSupportSessionResponse{Status: http.StatusCreated}
	resp.Body.SupportToken = tok
	resp.Body.EmployerID = input.EmployerID
	resp.Body.ExpiresAtUTC = exp
	resp.Body.ReadOnly = true
	return resp, nil
}

func (s *Server) verifySupportScope(ctx context.Context, employerID uuid.UUID, supportToken string) error {
	p, err := requirePlatform(ctx)
	if err != nil {
		return err
	}
	if strings.TrimSpace(supportToken) == "" {
		return errForbidden("Se requiere el encabezado X-Support-Token vigente para la vista de soporte.")
	}
	claims, err := s.tokens.VerifySupportToken(strings.TrimSpace(supportToken))
	if err != nil {
		return errForbidden("La sesión de soporte es inválida o expiró.")
	}
	if claims.Sub != p.UserID.String() || claims.Emp != employerID.String() {
		return errForbidden("La sesión de soporte no corresponde al super_admin o al empleador solicitado.")
	}
	return nil
}

func (s *Server) handleSupportAuditLog(ctx context.Context, input *SupportAuditLogRequest) (*SupportAuditLogResponse, error) {
	if err := s.verifySupportScope(ctx, input.EmployerID, input.SupportToken); err != nil {
		return nil, err
	}
	if s.pool == nil {
		return nil, NewProblem(http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "La base de datos no está configurada.")
	}

	limit := input.Limit
	if limit <= 0 {
		limit = 50
	}
	var rows []sqlc.AuditLog
	err := db.WithSupportReadOnlyTx(ctx, s.pool, input.EmployerID, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		rows, err = sqlc.New(tx).ListTenantAuditLogs(ctx, sqlc.ListTenantAuditLogsParams{
			EmployerID: uuid.NullUUID{UUID: input.EmployerID, Valid: true},
			Limit:      limit,
			Offset:     input.Offset,
		})
		return err
	})
	if err != nil {
		return nil, err
	}

	items := make([]TenantAuditEntryDTO, 0, len(rows))
	for _, r := range rows {
		items = append(items, toTenantAuditEntryDTO(r))
	}
	resp := &SupportAuditLogResponse{}
	resp.Body.Items = items
	return resp, nil
}

func (s *Server) handleSupportAttendanceEvents(ctx context.Context, input *SupportAttendanceEventsRequest) (*SupportAttendanceEventsResponse, error) {
	if err := s.verifySupportScope(ctx, input.EmployerID, input.SupportToken); err != nil {
		return nil, err
	}
	if s.pool == nil {
		return nil, NewProblem(http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "La base de datos no está configurada.")
	}

	limit := input.Limit
	if limit <= 0 {
		limit = 50
	}
	var rows []sqlc.ListSupportAttendanceEventsRow
	err := db.WithSupportReadOnlyTx(ctx, s.pool, input.EmployerID, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		rows, err = sqlc.New(tx).ListSupportAttendanceEvents(ctx, sqlc.ListSupportAttendanceEventsParams{
			EmployerID: input.EmployerID,
			Limit:      limit,
			Offset:     input.Offset,
		})
		return err
	})
	if err != nil {
		return nil, err
	}

	items := make([]SupportAttendanceEventDTO, 0, len(rows))
	for _, r := range rows {
		reasons := r.ReviewReasons
		if reasons == nil {
			reasons = []string{}
		}
		items = append(items, SupportAttendanceEventDTO{
			ID:             r.ID,
			SeqNo:          r.SeqNo,
			EmployeeID:     r.EmployeeID,
			WorkplaceID:    r.WorkplaceID,
			EventType:      r.EventType,
			Modality:       r.Modality,
			Source:         r.Source,
			OccurredAtUTC:  r.OccurredAtUtc.Time.UTC(),
			RecordedAtUTC:  r.RecordedAtUtc.Time.UTC(),
			RequiresReview: r.RequiresReview,
			ReviewReasons:  reasons,
		})
	}
	resp := &SupportAttendanceEventsResponse{}
	resp.Body.Items = items
	return resp, nil
}

func toEmployerDTO(e sqlc.Employer) EmployerDTO {
	dto := EmployerDTO{
		ID:                              e.ID,
		LegalName:                       e.LegalName,
		RetentionActiveMonths:           e.RetentionActiveMonths,
		RetentionAfterTerminationMonths: e.RetentionAfterTerminationMonths,
		GeolocationEnabled:              e.GeolocationEnabled,
		Status:                          e.Status,
		CreatedAt:                       e.CreatedAt.Time.UTC(),
		UpdatedAt:                       e.UpdatedAt.Time.UTC(),
	}
	if e.Rfc.Valid {
		s := e.Rfc.String
		dto.RFC = &s
	}
	if e.EmployerRegistration.Valid {
		s := e.EmployerRegistration.String
		dto.EmployerRegistration = &s
	}
	if e.SizeBand.Valid {
		s := e.SizeBand.String
		dto.SizeBand = &s
	}
	if e.StatusReason.Valid {
		s := e.StatusReason.String
		dto.StatusReason = &s
	}
	if e.StatusChangedAtUtc.Valid {
		t := e.StatusChangedAtUtc.Time.UTC()
		dto.StatusChangedAtUTC = &t
	}
	if e.CreatedByUserID.Valid {
		id := e.CreatedByUserID.UUID
		dto.CreatedByUserID = &id
	}
	return dto
}

func toPlatformAdminDTO(u sqlc.User) PlatformAdminDTO {
	status := "ACTIVE"
	if !u.Active {
		if !u.PasswordHash.Valid {
			status = "PENDING_INVITATION"
		} else {
			status = "INACTIVE"
		}
	}
	dto := PlatformAdminDTO{
		ID:               u.ID,
		EmployerID:       u.EmployerID.UUID,
		Email:            u.Email.String,
		Role:             u.Role,
		Active:           u.Active,
		InvitationStatus: status,
		CreatedAt:        u.CreatedAt.Time.UTC(),
	}
	if u.InvitedByUserID.Valid {
		id := u.InvitedByUserID.UUID
		dto.InvitedByUserID = &id
	}
	return dto
}

func toTenantAuditEntryDTO(r sqlc.AuditLog) TenantAuditEntryDTO {
	dto := TenantAuditEntryDTO{
		ID:            r.ID,
		ActorType:     r.ActorType,
		Action:        r.Action,
		BeforeValue:   r.BeforeValue,
		AfterValue:    r.AfterValue,
		OccurredAtUTC: r.OccurredAtUtc.Time.UTC(),
	}
	if r.EmployerID.Valid {
		id := r.EmployerID.UUID
		dto.EmployerID = &id
	}
	if r.ActorID.Valid {
		id := r.ActorID.UUID
		dto.ActorID = &id
	}
	if r.EntityType.Valid {
		s := r.EntityType.String
		dto.EntityType = &s
	}
	if r.EntityID.Valid {
		id := r.EntityID.UUID
		dto.EntityID = &id
	}
	if r.RequestID.Valid {
		s := r.RequestID.String
		dto.RequestID = &s
	}
	return dto
}

func trimPtr(s *string) *string {
	if s == nil {
		return nil
	}
	t := strings.TrimSpace(*s)
	if t == "" {
		return nil
	}
	return &t
}

func toPgText(s *string) pgtype.Text {
	if s == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *s, Valid: true}
}

func toPgTextStr(s string) pgtype.Text {
	t := strings.TrimSpace(s)
	if t == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: t, Valid: true}
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
