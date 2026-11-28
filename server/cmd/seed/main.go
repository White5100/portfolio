package main

import (
	"context"
	"log/slog"
	"os"
	"time"

	"github.com/routeproof/server/internal/config"
	"github.com/routeproof/server/internal/db"
	"github.com/routeproof/server/internal/routes"
)

func main() {
	cfg := config.Load("routes")
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("database connect failed", "error", err)
		os.Exit(1)
	}
	if pool == nil {
		slog.Error("ROUTES_DATABASE_URL is required")
		os.Exit(1)
	}
	defer pool.Close()

	if err := db.Migrate(ctx, pool, cfg.MigrationsDir); err != nil {
		slog.Error("migration failed", "error", err)
		os.Exit(1)
	}

	store := routes.NewStore(pool)
	count, err := store.SeedFromDir(ctx, cfg.DemoRoutesDir)
	if err != nil {
		slog.Error("seed failed", "error", err)
		os.Exit(1)
	}
	slog.Info("routes seeded", "count", count)
}
