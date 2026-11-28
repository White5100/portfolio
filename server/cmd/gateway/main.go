package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/routeproof/server/internal/config"
	"github.com/routeproof/server/internal/gateway"
	"github.com/routeproof/server/internal/httpx"
)

func main() {
	cfg := config.Load("gateway")
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", httpx.HealthHandler(cfg.Service, cfg.Version, cfg.Commit, nil))
	gateway.New(cfg).Register(mux)

	handler := httpx.Chain(mux,
		httpx.RequestID,
		httpx.Logger,
		httpx.Recover,
		httpx.CORS("http://localhost:5173"),
	)

	slog.Info("gateway starting", "addr", cfg.Addr())
	if err := httpx.Run(ctx, cfg.Addr(), handler); err != nil {
		slog.Error("gateway failed", "error", err)
		os.Exit(1)
	}
}
