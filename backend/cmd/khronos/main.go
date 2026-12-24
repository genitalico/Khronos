package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"gitlab.80bits.com/grokbot/registro-jornada-laboral/backend/internal/auth"
	"gitlab.80bits.com/grokbot/registro-jornada-laboral/backend/internal/config"
	"gitlab.80bits.com/grokbot/registro-jornada-laboral/backend/internal/db"
	"gitlab.80bits.com/grokbot/registro-jornada-laboral/backend/internal/httpapi"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "khronos: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		printUsage()
		return errors.New("se requiere un subcomando (serve, migrate, bootstrap-super-admin, openapi)")
	}

	switch args[0] {
	case "serve":
		return runServe(args[1:])
	case "migrate":
		return runMigrate(args[1:])
	case "bootstrap-super-admin":
		return runBootstrapSuperAdmin(args[1:])
	case "openapi":
		return runOpenAPI(args[1:])
	case "-h", "--help", "help":
		printUsage()
		return nil
	default:
		printUsage()
		return fmt.Errorf("subcomando desconocido: %q", args[0])
	}
}

func printUsage() {
	fmt.Fprintln(os.Stderr, "Uso: khronos <subcomando> [opciones]")
	fmt.Fprintln(os.Stderr, "")
	fmt.Fprintln(os.Stderr, "Subcomandos:")
	fmt.Fprintln(os.Stderr, "  serve                  Inicia el servidor HTTP de Khronos")
	fmt.Fprintln(os.Stderr, "  migrate                Aplica o consulta migraciones goose (up|down|status)")
	fmt.Fprintln(os.Stderr, "  bootstrap-super-admin  Crea el primer super_admin de plataforma (idempotente)")
	fmt.Fprintln(os.Stderr, "  openapi                Exporta la especificación OpenAPI 3.1 en JSON")
}

func runServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	if err := fs.Parse(args); err != nil {
		return err
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))

	var (
		pool      *pgxpool.Pool
		readiness httpapi.ReadinessCheck
	)
	if cfg.DatabaseURL != "" {
		pool, err = db.NewPool(context.Background(), cfg.DatabaseURL)
		if err != nil {
			return err
		}
		defer pool.Close()
		readiness = func(ctx context.Context) error {
			return db.HealthCheck(ctx, pool)
		}
	}

	tokens, err := auth.NewTokenManagerFromBase64Seed(cfg.JWTSigningKey, nil, cfg.AccessTokenTTL, cfg.RefreshTokenTTL)
	if err != nil {
		return err
	}
	if cfg.JWTSigningKey == "" {
		logger.Warn("KHRONOS_JWT_SIGNING_KEY no configurado; usando llave Ed25519 efímera en memoria")
	}

	srv := httpapi.NewServer(httpapi.Options{
		Logger:         logger,
		Pool:           pool,
		Tokens:         tokens,
		ReadinessCheck: readiness,
	})

	httpSrv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		logger.Info("iniciando servidor HTTP de Khronos", "addr", cfg.HTTPAddr)
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		logger.Info("apagando servidor HTTP de Khronos")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return httpSrv.Shutdown(shutdownCtx)
	}
}

func runMigrate(args []string) error {
	fs := flag.NewFlagSet("migrate", flag.ContinueOnError)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("uso: khronos migrate <up|down|status>")
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	return db.RunMigrations(ctx, cfg.MigrationDatabaseURL, db.MigrateAction(fs.Arg(0)))
}

func runBootstrapSuperAdmin(args []string) error {
	fs := flag.NewFlagSet("bootstrap-super-admin", flag.ContinueOnError)
	if err := fs.Parse(args); err != nil {
		return err
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if cfg.DatabaseURL == "" {
		return errors.New("se requiere KHRONOS_DATABASE_URL para ejecutar bootstrap-super-admin")
	}

	email := strings.TrimSpace(os.Getenv("KHRONOS_BOOTSTRAP_SUPERADMIN_EMAIL"))
	password := os.Getenv("KHRONOS_BOOTSTRAP_SUPERADMIN_PASSWORD")
	if password == "" {
		if pwFile := strings.TrimSpace(os.Getenv("KHRONOS_BOOTSTRAP_SUPERADMIN_PASSWORD_FILE")); pwFile != "" {
			raw, err := os.ReadFile(pwFile)
			if err != nil {
				return fmt.Errorf("error leyendo KHRONOS_BOOTSTRAP_SUPERADMIN_PASSWORD_FILE: %w", err)
			}
			password = strings.TrimRight(string(raw), "\r\n")
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := db.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	res, err := db.BootstrapSuperAdmin(ctx, pool, email, password)
	if err != nil {
		return err
	}
	if !res.Created {
		fmt.Println("bootstrap-super-admin: ya existe un super_admin; sin cambios.")
		return nil
	}
	fmt.Printf("bootstrap-super-admin: super_admin creado (id=%s email=%s).\n", res.UserID, res.Email)
	return nil
}

func runOpenAPI(args []string) error {
	fs := flag.NewFlagSet("openapi", flag.ContinueOnError)
	outPath := fs.String("out", "", "Ruta del archivo de salida (vacío = stdout)")
	if err := fs.Parse(args); err != nil {
		return err
	}

	srv := httpapi.NewServer(httpapi.Options{})
	raw, err := srv.OpenAPIJSON()
	if err != nil {
		return fmt.Errorf("error generando OpenAPI: %w", err)
	}
	raw = append(raw, '\n')

	if *outPath == "" {
		_, err = os.Stdout.Write(raw)
		return err
	}

	if err := os.MkdirAll(filepath.Dir(*outPath), 0o755); err != nil {
		return err
	}
	return os.WriteFile(*outPath, raw, 0o644)
}
