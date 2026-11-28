package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/routeproof/server/internal/config"
	"github.com/routeproof/server/internal/httpx"
	"github.com/routeproof/server/internal/reports"
)

func main() {
	cfg := config.Load("reports")
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", httpx.HealthHandler(cfg.Service, cfg.Version, cfg.Commit, nil))
	reports.NewHandler(cfg.CheckerURL, cfg.InternalToken).Register(mux, httpx.InternalToken(cfg.InternalToken))

	handler := httpx.Chain(mux,
		httpx.RequestID,
		httpx.Logger,
		httpx.Recover,
		httpx.CORS("http://localhost:5173"),
	)

	slog.Info("reports service starting", "addr", cfg.Addr())
	if err := httpx.Run(ctx, cfg.Addr(), handler); err != nil {
		slog.Error("reports service failed", "error", err)
		os.Exit(1)
	}
}
