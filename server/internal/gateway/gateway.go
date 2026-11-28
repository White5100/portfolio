package gateway

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"

	"github.com/routeproof/server/internal/config"
	"github.com/routeproof/server/internal/httpx"
)

type Handler struct {
	cfg     config.Config
	client  *http.Client
	routes  *httputil.ReverseProxy
	sim     *httputil.ReverseProxy
	checker *httputil.ReverseProxy
	reports *httputil.ReverseProxy
}

func New(cfg config.Config) *Handler {
	return &Handler{
		cfg:     cfg,
		client:  &http.Client{Timeout: 900 * time.Millisecond},
		routes:  newProxy(cfg.RoutesURL, cfg.InternalToken),
		sim:     newProxy(cfg.SimulatorURL, cfg.InternalToken),
		checker: newProxy(cfg.CheckerURL, cfg.InternalToken),
		reports: newProxy(cfg.ReportsURL, cfg.InternalToken),
	}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/health", h.health)
	mux.Handle("/api/", http.HandlerFunc(h.api))
}

func (h *Handler) api(w http.ResponseWriter, r *http.Request) {
	switch {
	case strings.HasPrefix(r.URL.Path, "/api/import"):
		h.sim.ServeHTTP(w, r)
	case strings.HasPrefix(r.URL.Path, "/api/routes"):
		h.routes.ServeHTTP(w, r)
	case strings.HasPrefix(r.URL.Path, "/api/scenarios/") && strings.HasSuffix(r.URL.Path, "/quality"):
		h.checker.ServeHTTP(w, r)
	case strings.HasPrefix(r.URL.Path, "/api/scenarios/") && strings.HasSuffix(r.URL.Path, "/recheck"):
		// What-if recompute lives in the checker, not in the simulator.
		h.checker.ServeHTTP(w, r)
	case strings.HasPrefix(r.URL.Path, "/api/scenarios"):
		h.sim.ServeHTTP(w, r)
	case strings.HasPrefix(r.URL.Path, "/api/trips"):
		h.checker.ServeHTTP(w, r)
	case strings.HasPrefix(r.URL.Path, "/api/reports"):
		h.reports.ServeHTTP(w, r)
	default:
		httpx.Error(w, r, http.StatusNotFound, "not_found", "unknown api path")
	}
}

type serviceHealth struct {
	Status string `json:"status"`
	Commit string `json:"commit,omitempty"`
	DB     string `json:"db,omitempty"`
	Error  string `json:"error,omitempty"`
}

func (h *Handler) health(w http.ResponseWriter, r *http.Request) {
	downstream := map[string]serviceHealth{
		"routes":    h.check(r.Context(), h.cfg.RoutesURL),
		"simulator": h.check(r.Context(), h.cfg.SimulatorURL),
		"checker":   h.check(r.Context(), h.cfg.CheckerURL),
		"reports":   h.check(r.Context(), h.cfg.ReportsURL),
	}
	status := "ok"
	for _, item := range downstream {
		if item.Status != "ok" {
			status = "degraded"
			break
		}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{
		"service":    "gateway",
		"status":     status,
		"version":    h.cfg.Version,
		"commit":     h.cfg.Commit,
		"time":       time.Now().UTC().Format(time.RFC3339),
		"downstream": downstream,
	})
}

func (h *Handler) check(ctx context.Context, baseURL string) serviceHealth {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/health", nil)
	if err != nil {
		return serviceHealth{Status: "error", Error: err.Error()}
	}
	response, err := h.client.Do(request)
	if err != nil {
		return serviceHealth{Status: "error", Error: err.Error()}
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return serviceHealth{Status: "error", Error: response.Status}
	}
	var payload struct {
		Status string `json:"status"`
		Commit string `json:"commit"`
		DB     string `json:"db"`
	}
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		return serviceHealth{Status: "error", Error: err.Error()}
	}
	return serviceHealth{Status: payload.Status, Commit: payload.Commit, DB: payload.DB}
}

func newProxy(target, token string) *httputil.ReverseProxy {
	targetURL, err := url.Parse(target)
	if err != nil {
		panic("invalid downstream url: " + target)
	}
	proxy := httputil.NewSingleHostReverseProxy(targetURL)
	originalDirector := proxy.Director
	proxy.Director = func(request *http.Request) {
		originalDirector(request)
		request.URL.Path = strings.Replace(request.URL.Path, "/api", "/internal", 1)
		request.Host = targetURL.Host
		request.Header.Set("X-Internal-Token", token)
	}
	proxy.FlushInterval = -1
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		slog.WarnContext(r.Context(), "upstream request failed",
			"error", err,
			"path", r.URL.Path,
			"request_id", httpx.RequestIDFrom(r.Context()),
		)
		httpx.Error(w, r, http.StatusBadGateway, "upstream_unavailable", "upstream service is unavailable")
	}
	return proxy
}
