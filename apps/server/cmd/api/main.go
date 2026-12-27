package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "github.com/Mirai3103/open-pos/apps/server/api/openapi"
	"github.com/Mirai3103/open-pos/apps/server/internal/audit"
	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/catalog"
	"github.com/Mirai3103/open-pos/apps/server/internal/guestorder"
	"github.com/Mirai3103/open-pos/apps/server/internal/guestui"
	"github.com/Mirai3103/open-pos/apps/server/internal/httpvalidator"
	"github.com/Mirai3103/open-pos/apps/server/internal/inventory"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/buildinfo"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/changes"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/config"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/features"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/hooks"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/system"
	"github.com/Mirai3103/open-pos/apps/server/internal/preparation"
	"github.com/Mirai3103/open-pos/apps/server/internal/promotions"
	"github.com/Mirai3103/open-pos/apps/server/internal/reports"
	"github.com/Mirai3103/open-pos/apps/server/internal/sales"
	"github.com/Mirai3103/open-pos/apps/server/internal/shift"
	"github.com/Mirai3103/open-pos/apps/server/internal/staff"
	"github.com/Mirai3103/open-pos/apps/server/internal/store"
	"github.com/Mirai3103/open-pos/apps/server/internal/tables"
	"github.com/Mirai3103/open-pos/apps/server/internal/webui"
	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
	echoSwagger "github.com/swaggo/echo-swagger"
)

// @title Open POS API
// @version 1.0
// @description Backend API for Cafe Point of Sale System built with Vertical Slice Architecture and Idiomatic Go.
// @host localhost:8080
// @BasePath /api/v1
// @securityDefinitions.apikey BearerAuth
// @in header
// @name Authorization
// @description Type "Bearer " followed by token
func main() {
	if handled, code := handleCLIFlags(os.Args[1:], os.Stdin, os.Stdout, os.Stderr); handled {
		os.Exit(code)
	}

	// 1. Structured Logging Setup (Idiomatic slog)
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)

	// 2. Intercept OS termination signals
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// 3. Run application with graceful lifecycle handling
	if err := run(ctx); err != nil {
		slog.Error("application terminated unexpectedly", "error", err)
		os.Exit(1)
	}
}

// handleCLIFlags processes one-shot flags before any server side effect
// (logger, .env, database). handled=true means the process must exit with code.
func handleCLIFlags(args []string, stdin io.Reader, stdout, stderr io.Writer) (handled bool, code int) {
	fs := flag.NewFlagSet("open-pos", flag.ContinueOnError)
	fs.SetOutput(stderr)
	showVersion := fs.Bool("version", false, "print build version and exit")
	showSchema := fs.Bool("schema-version", false,
		"print the newest embedded database migration (one line, e.g. 000028_use_uuidv7_defaults.sql) and exit")
	listManagers := fs.Bool("list-managers", false, "print the enabled Managers as JSON and exit")
	resetPIN := fs.Bool("reset-manager-pin", false,
		`reset a Manager's PIN from {"staff_id","pin"} on standard input and exit`)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return true, 0
		}
		return true, 2
	}
	switch {
	case *showVersion:
		fmt.Fprintln(stdout, buildinfo.Summary())
		return true, 0
	case *showSchema:
		v, err := database.LatestEmbeddedMigration()
		if err != nil {
			fmt.Fprintln(stderr, err)
			return true, 1
		}
		fmt.Fprintln(stdout, v)
		return true, 0
	case *listManagers:
		return true, listManagersCommand(context.Background(), stdout, stderr, listManagersFromDatabase)
	case *resetPIN:
		return true, resetManagerPINCommand(context.Background(), stdin, stderr, openCommandDatabase)
	}
	return false, 0
}

func run(ctx context.Context) error {
	// 1. Load and validate configuration
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	bindAddr := net.JoinHostPort(cfg.BindHost, cfg.Port)
	slog.Info("starting pos-cafe backend",
		"version", buildinfo.Version,
		"commit", buildinfo.Commit,
		"env", cfg.Environment,
		"bind_addr", bindAddr,
		"staff_lan_configured", cfg.StaffLANURL != "",
	)

	// 2. Database Initialization (PostgreSQL + Embedded Auto-Migrations)
	dbCtx, dbCancel := context.WithTimeout(ctx, 15*time.Second)
	defer dbCancel()

	db, err := database.Open(dbCtx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("connect database: %w", err)
	}
	defer func() {
		if closeErr := db.Close(); closeErr != nil {
			slog.Error("failed to close database pool", "error", closeErr)
		}
	}()

	if err := store.SyncDefaultProfile(dbCtx, db, buildinfo.DefaultStoreName, buildinfo.DefaultTransferPrefix); err != nil {
		return fmt.Errorf("sync default store profile: %w", err)
	}

	// 3. Initialize Data Access Layer (sqlc)
	queries := sqlc.New(db)
	stopRequestCleanup := command.StartRequestCleanup(queries)
	defer stopRequestCleanup()

	// 4. Setup Echo Web Server & HTTP Timeouts
	e := echo.New()
	e.HideBanner = true
	e.Validator = httpvalidator.New()
	configureClientIP(e, cfg.TrustedProxies)

	// Enforce HTTP connection timeouts on the underlying http.Server
	e.Server.ReadTimeout = cfg.ReadTimeout
	e.Server.WriteTimeout = cfg.WriteTimeout
	e.Server.IdleTimeout = cfg.IdleTimeout
	e.Server.ReadHeaderTimeout = cfg.ReadHeaderTimeout

	// Essential Middlewares
	e.Use(middleware.Recover())
	e.Use(middleware.RequestID())
	configureCORS(e, cfg.CORSAllowedOrigins)
	configureRequestLogger(e)
	configureGzip(e)

	// Health Check / Readiness Probe
	e.GET("/health", healthHandler(db.PingContext))

	// Swagger UI Documentation (disabled in production)
	registerSwagger(e, cfg.Environment)

	// Catalog images (ADR-057): content-addressed files served without auth.
	mediaStore, err := catalog.NewMediaStore(cfg.MediaDir)
	if err != nil {
		return fmt.Errorf("init media store: %w", err)
	}
	mediaStore.RegisterRoutes(e)

	// 5. Register Vertical Slices
	v1 := e.Group("/api/v1")
	authSlices := auth.NewSlices(db, queries)
	defer authSlices.Close()
	authSlices.RegisterRoutes(v1)

	// Change signals: commands publish after commit, terminals long-poll (ADR-079).
	hub := changes.NewHub()
	changes.RegisterRoutes(v1, authSlices.Middleware, hub, changes.HoldFor(cfg.WriteTimeout))

	staffSlices := staff.NewSlices(db, queries)
	staffSlices.RegisterRoutes(v1, authSlices.Middleware)

	catalogSlices := catalog.NewSlices(db, queries, mediaStore)
	catalogSlices.RegisterRoutes(v1, authSlices.Middleware)

	tablesSlices := tables.NewSlices(db, queries)
	tablesSlices.RegisterRoutes(v1, authSlices.Middleware)

	shiftSlices := shift.NewSlices(db, queries)
	shiftSlices.RegisterRoutes(v1, authSlices.Middleware)

	auditSlices := audit.NewSlices(db, queries)
	auditSlices.RegisterRoutes(v1, authSlices.Middleware)

	reportsSlices := reports.NewSlices(db, queries)
	reportsSlices.RegisterRoutes(v1, authSlices.Middleware.RequireAuth())

	salesSlices := sales.NewSlices(db, queries)
	salesSlices.RegisterRoutes(v1, authSlices.Middleware)

	preparationSlices := preparation.NewSlices(db, queries)
	preparationSlices.RegisterRoutes(v1, authSlices.Middleware)

	// Core hook bus: Core modules publish, extensions subscribe.
	bus := hooks.New()
	salesSlices.Runner.SetHooks(bus)
	preparationSlices.Runner.SetHooks(bus)

	featuresSlices := features.NewSlices(db, queries)
	featuresSlices.RegisterRoutes(v1, authSlices.Middleware)
	storeSlices := store.NewSlices(db, queries)
	storeSlices.RegisterRoutes(v1, authSlices.Middleware)
	promotions.NewSlices(db, queries).RegisterRoutes(v1, authSlices.Middleware)
	system.RegisterRoutes(v1, authSlices.Middleware, cfg.StaffLANURL)

	// Inventory Extension (outside the Core POS; gated by its Store Feature).
	inventorySlices := inventory.NewSlices(db, queries)
	inventorySlices.RegisterRoutes(v1, authSlices.Middleware)
	inventory.Subscribe(bus)

	// Guest QR Table Ordering Extension (ADR-074 / ADR-075; gated by guest_qr_order).
	guestOrderSlices := guestorder.NewSlices(db, queries, salesRoundAdapter{s: salesSlices},
		func(bin string) string {
			if b, ok := storeSlices.Banks.Lookup(bin); ok {
				return b.ShortName
			}
			return ""
		},
	)
	defer guestOrderSlices.Close()
	guestOrderSlices.RegisterRoutes(v1, authSlices.Middleware)
	guestorder.Subscribe(bus)

	wireChanges(hub, salesSlices, preparationSlices, shiftSlices, tablesSlices, guestOrderSlices, catalogSlices)

	// 6. Register Embedded Guest & Web SPAs & Static Assets
	// guestui must be registered before webui's catch-all /* fallback.
	if err := guestui.RegisterHandlers(e); err != nil {
		return fmt.Errorf("register guest static handlers: %w", err)
	}
	if err := webui.RegisterHandlers(e); err != nil {
		return fmt.Errorf("register web static handlers: %w", err)
	}

	// 7. Start Server with Graceful Shutdown error propagation
	serverErrChan := make(chan error, 1)
	go func() {
		addr := net.JoinHostPort(cfg.BindHost, cfg.Port)
		slog.Info("server listening", "address", addr)
		if err := e.Start(addr); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErrChan <- err
		}
	}()

	// Wait for termination signal or server error
	select {
	case startErr := <-serverErrChan:
		return fmt.Errorf("server startup failed: %w", startErr)
	case <-ctx.Done():
		slog.Info("shutting down server gracefully...")
	}

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()

	// Release waiting /changes requests so they do not use up the grace period.
	hub.Close()

	if err := e.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("server graceful shutdown failed: %w", err)
	}

	slog.Info("server exited cleanly")
	return nil
}

// wireChanges makes each slice's committed commands signal the terminals that
// show their data. Distinct slice types keep a swapped argument from compiling.
func wireChanges(
	hub *changes.Hub,
	salesSlices *sales.Slices,
	preparationSlices *preparation.Slices,
	shiftSlices *shift.Slices,
	tablesSlices *tables.Slices,
	guestOrderSlices *guestorder.Slices,
	catalogSlices *catalog.Slices,
) {
	salesSlices.Runner.SetChanges(hub, changes.TopicSales, changes.TopicPreparation)
	preparationSlices.Runner.SetChanges(hub, changes.TopicPreparation, changes.TopicSales)
	shiftSlices.Runner.SetChanges(hub, changes.TopicShift)
	tablesSlices.Runner.SetChanges(hub, changes.TopicTables)
	guestOrderSlices.SetChanges(hub)
	catalogSlices.Runner.SetChanges(hub, changes.TopicCatalog)
}

func configureCORS(e *echo.Echo, allowedOrigins []string) {
	if len(allowedOrigins) == 0 {
		return
	}
	e.Use(middleware.CORSWithConfig(middleware.CORSConfig{
		AllowOrigins: allowedOrigins,
		AllowMethods: []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions},
		AllowHeaders: []string{echo.HeaderOrigin, echo.HeaderContentType, echo.HeaderAccept, echo.HeaderAuthorization},
	}))
}

func registerSwagger(e *echo.Echo, env string) {
	if env == "production" {
		return
	}
	e.GET("/swagger/*", echoSwagger.WrapHandler)
}

func healthHandler(ping func(context.Context) error) echo.HandlerFunc {
	return func(c echo.Context) error {
		pingCtx, pingCancel := context.WithTimeout(c.Request().Context(), 2*time.Second)
		defer pingCancel()

		if pingErr := ping(pingCtx); pingErr != nil {
			// The ping error can name the database host, user, and driver
			// internals, so it is logged rather than returned on this
			// unauthenticated endpoint.
			slog.Error("health check database ping failed", "error", pingErr)
			return c.JSON(http.StatusServiceUnavailable, map[string]any{
				"status":   "unhealthy",
				"database": "down",
				"version":  buildinfo.Version,
				"time":     time.Now().UTC().Format(time.RFC3339),
			})
		}

		return c.JSON(http.StatusOK, map[string]any{
			"status":   "healthy",
			"database": "up",
			"version":  buildinfo.Version,
			"time":     time.Now().UTC().Format(time.RFC3339),
		})
	}
}

// salesRoundAdapter bridges internal/guestorder's RoundAcceptor port to
// internal/sales without creating a cross-slice package dependency (ADR-074).
type salesRoundAdapter struct {
	s *sales.Slices
}

func (a salesRoundAdapter) AcceptGuestOrderRound(
	ctx context.Context,
	q *sqlc.Queries,
	actor guestorder.Actor,
	in guestorder.AcceptRoundInput,
) (guestorder.AcceptRoundResult, error) {
	items := make([]sales.GuestRoundItemInput, len(in.Items))
	for i, it := range in.Items {
		items[i] = sales.GuestRoundItemInput{
			MenuItemID:        it.MenuItemID,
			SizeID:            it.SizeID,
			ModifierOptionIDs: it.ModifierOptionIDs,
			Quantity:          it.Quantity,
			PreparationNote:   it.PreparationNote,
		}
	}
	res, err := a.s.AcceptGuestOrderRound(ctx, q, actor, sales.AcceptGuestRoundInput{
		TableID:                in.TableID,
		TargetServiceSessionID: in.TargetServiceSessionID,
		CreateNewSession:       in.CreateNewSession,
		Items:                  items,
		SubmittedAt:            in.SubmittedAt,
	})
	if err != nil {
		switch {
		case errors.Is(err, sales.ErrAmbiguousTableSession):
			return guestorder.AcceptRoundResult{}, guestorder.ErrAmbiguousTableSession
		case errors.Is(err, sales.ErrOpenShiftRequired):
			return guestorder.AcceptRoundResult{}, guestorder.ErrShiftClosed
		case errors.Is(err, sales.ErrTableUnavailable):
			return guestorder.AcceptRoundResult{}, guestorder.ErrTableUnavailable
		case errors.Is(err, sales.ErrTableNotFound):
			return guestorder.AcceptRoundResult{}, guestorder.ErrTableNotFound
		default:
			return guestorder.AcceptRoundResult{}, sales.MapHTTPError(err)
		}
	}
	return guestorder.AcceptRoundResult{
		ServiceSessionID: res.ServiceSessionID,
		OrderID:          res.OrderID,
		CheckID:          res.CheckID,
		CreatedSession:   res.CreatedSession,
	}, nil
}
