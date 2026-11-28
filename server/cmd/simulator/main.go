package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/routeproof/server/internal/config"
	"github.com/routeproof/server/internal/db"
	"github.com/routeproof/server/internal/httpx"
	"github.com/routeproof/server/internal/simulator"
)

func main() {
	cfg := config.Load("simulator")
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("database connect failed", "error", err)
		os.Exit(1)
	}
	if pool != nil {
		defer pool.Close()
		if err := db.Migrate(ctx, pool, cfg.MigrationsDir); err != nil {
			slog.Error("migration failed", "error", err)
			os.Exit(1)
		}
	}

	store := simulator.NewStore(pool)
	if err := store.Load(ctx); err != nil {
		slog.Error("load simulator state failed", "error", err)
		os.Exit(1)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", httpx.HealthHandler(cfg.Service, cfg.Version, cfg.Commit, func(ctx context.Context) error {
		return db.Ping(ctx, pool)
	}))
	simulator.NewHandler(store, cfg.RoutesURL, cfg.CheckerURL, cfg.InternalToken, cfg.DemoRoutesDir).Register(mux, httpx.InternalToken(cfg.InternalToken))

	handler := httpx.Chain(mux,
		httpx.RequestID,
		httpx.Logger,
		httpx.Recover,
		httpx.CORS("http://localhost:5173"),
	)

	slog.Info("simulator service starting", "addr", cfg.Addr())
	if err := httpx.Run(ctx, cfg.Addr(), handler); err != nil {
		slog.Error("simulator service failed", "error", err)
		os.Exit(1)
	}
}
