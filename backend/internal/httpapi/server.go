package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"gitlab.80bits.com/grokbot/registro-jornada-laboral/backend/internal/auth"
	"gitlab.80bits.com/grokbot/registro-jornada-laboral/backend/internal/platform/clock"
)

const RequestIDHeader = "X-Request-Id"

type requestIDCtxKey struct{}

// ReadinessCheck verifica si las dependencias críticas (PostgreSQL y migraciones) están listas.
type ReadinessCheck func(ctx context.Context) error

// Options configura el servidor HTTP de Khronos.
type Options struct {
	Logger         *slog.Logger
	Pool           *pgxpool.Pool
	Tokens         *auth.TokenManager
	Clock          clock.Clock
	ReadinessCheck ReadinessCheck
}

// Server encapsula el router chi y la instancia Huma v2.
type Server struct {
	router chi.Router
	api    huma.API
	logger *slog.Logger
	pool   *pgxpool.Pool
	tokens *auth.TokenManager
	clock  clock.Clock
}

type HealthResponse struct {
	Body struct {
		Status string `json:"status" example:"ok" doc:"Estado general del proceso"`
	}
}

type ReadyResponse struct {
	Body struct {
		Status   string `json:"status" example:"ok" doc:"Estado de disponibilidad"`
		Database string `json:"database" example:"ok" doc:"Estado de la conexión a PostgreSQL"`
	}
}

// NewServer construye el servidor HTTP con chi/v5 y Huma v2.
func NewServer(opts Options) *Server {
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	clk := opts.Clock
	if clk == nil {
		clk = clock.RealClock{}
	}
	tokens := opts.Tokens
	if tokens == nil {
		var err error
		tokens, err = auth.NewTokenManager(nil, clk, auth.DefaultAccessTokenTTL, auth.DefaultRefreshTokenTTL)
		if err != nil {
			panic(err)
		}
	}

	router := chi.NewRouter()
	router.Use(requestIDMiddleware)
	router.Use(middleware.Recoverer)

	s := &Server{
		router: router,
		logger: logger,
		pool:   opts.Pool,
		tokens: tokens,
		clock:  clk,
	}

	router.Use(s.bearerAuthMiddleware)

	humaCfg := huma.DefaultConfig("Khronos API", "0.2.0")
	humaCfg.Info.Description = "Registro Electrónico de la Jornada Laboral (LFT / STPS)."
	humaCfg.OpenAPIPath = "/openapi"
	humaCfg.DocsPath = "/docs"

	api := humachi.New(router, humaCfg)
	s.api = api

	huma.Register(api, huma.Operation{
		OperationID: "get-healthz",
		Method:      http.MethodGet,
		Path:        "/healthz",
		Summary:     "Verificación de vida del proceso",
		Tags:        []string{"system"},
	}, func(ctx context.Context, _ *struct{}) (*HealthResponse, error) {
		resp := &HealthResponse{}
		resp.Body.Status = "ok"
		return resp, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "get-readyz",
		Method:      http.MethodGet,
		Path:        "/readyz",
		Summary:     "Verificación de disponibilidad de PostgreSQL y migraciones",
		Tags:        []string{"system"},
	}, func(ctx context.Context, _ *struct{}) (*ReadyResponse, error) {
		resp := &ReadyResponse{}
		if opts.ReadinessCheck == nil {
			resp.Body.Status = "ok"
			resp.Body.Database = "not_configured"
			return resp, nil
		}
		if err := opts.ReadinessCheck(ctx); err != nil {
			logger.WarnContext(ctx, "verificación de disponibilidad fallida", "error", err)
			return nil, huma.Error503ServiceUnavailable("la base de datos no está disponible", err)
		}
		resp.Body.Status = "ok"
		resp.Body.Database = "ok"
		return resp, nil
	})

	s.registerAuthRoutes()
	s.registerPlatformRoutes()
	s.registerOrgRoutes()

	return s
}

// Handler devuelve el http.Handler raíz del servidor.
func (s *Server) Handler() http.Handler {
	return s.router
}

// OpenAPIJSON serializa la especificación OpenAPI 3.1 generada por Huma v2.
func (s *Server) OpenAPIJSON() ([]byte, error) {
	return json.MarshalIndent(s.api.OpenAPI(), "", "  ")
}

// RequestIDFromContext devuelve el identificador de solicitud asociado al contexto.
func RequestIDFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(requestIDCtxKey{}).(string); ok {
		return v
	}
	return ""
}

func requestIDMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqID := strings.TrimSpace(r.Header.Get(RequestIDHeader))
		if reqID == "" {
			if id, err := uuid.NewV7(); err == nil {
				reqID = id.String()
			} else {
				reqID = uuid.NewString()
			}
		}
		w.Header().Set(RequestIDHeader, reqID)
		ctx := context.WithValue(r.Context(), requestIDCtxKey{}, reqID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
