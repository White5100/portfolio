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
	cfg       config.Config
	client    *http.Client
	routes    *httputil.ReverseProxy
	sim       *httputil.ReverseProxy
	checker   *httputil.ReverseProxy
	reports   *httputil.ReverseProxy
	apiRoutes []apiRoute
}

type apiRoute struct {
	prefix string
	suffix string
	proxy  *httputil.ReverseProxy
}

func New(cfg config.Config) *Handler {
	handler := &Handler{
		cfg:     cfg,
		client:  &http.Client{Timeout: 900 * time.Millisecond},
		routes:  newProxy(cfg.RoutesURL, cfg.InternalToken),
		sim:     newProxy(cfg.SimulatorURL, cfg.InternalToken),
		checker: newProxy(cfg.CheckerURL, cfg.InternalToken),
		reports: newProxy(cfg.ReportsURL, cfg.InternalToken),
	}
	// Order matters: the checker owns two scenario sub-paths, so they must be
	// matched before the generic /api/scenarios simulator route.
	handler.apiRoutes = []apiRoute{
		{prefix: "/api/import", proxy: handler.sim},
		{prefix: "/api/routes", proxy: handler.routes},
		{prefix: "/api/scenarios/", suffix: "/quality", proxy: handler.checker},
		{prefix: "/api/scenarios/", suffix: "/recheck", proxy: handler.checker},
		{prefix: "/api/scenarios/", suffix: "/hotspots", proxy: handler.checker},
		{prefix: "/api/scenarios/", suffix: "/stream", proxy: handler.sim},
		{prefix: "/api/scenarios/", suffix: "/incidents", proxy: handler.sim},
		{prefix: "/api/scenarios", proxy: handler.sim},
		{prefix: "/api/trips", proxy: handler.checker},
		{prefix: "/api/reports", proxy: handler.reports},
	}
	return handler
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/health", h.health)
	mux.Handle("/api/", http.HandlerFunc(h.api))
}

func (h *Handler) api(w http.ResponseWriter, r *http.Request) {
	for _, route := range h.apiRoutes {
		if !strings.HasPrefix(r.URL.Path, route.prefix) {
			continue
		}
		if route.suffix != "" && !strings.HasSuffix(r.URL.Path, route.suffix) {
			continue
		}
		route.proxy.ServeHTTP(w, r)
		return
	}
	httpx.Error(w, r, http.StatusNotFound, "not_found", "unknown api path")
}

type serviceHealth struct {
	Status string `json:"status"`
	Commit string `json:"commit,omitempty"`
	DB     string `json:"db,omitempty"`
	Error  string `json:"error,omitempty"`
}

func (h *Handler) health(w http.ResponseWriter, r *http.Request) {
	// One shared deadline, all downstream probes in parallel: four sequential
	// 900 ms timeouts used to make a degraded health check take 3.6 s.
	ctx, cancel := context.WithTimeout(r.Context(), 1200*time.Millisecond)
	defer cancel()

	services := []struct {
		name string
		url  string
	}{
		{"routes", h.cfg.RoutesURL},
		{"simulator", h.cfg.SimulatorURL},
		{"checker", h.cfg.CheckerURL},
		{"reports", h.cfg.ReportsURL},
	}
	type result struct {
		name   string
		health serviceHealth
	}
	results := make(chan result, len(services))
	for _, service := range services {
		go func(name, url string) {
			results <- result{name: name, health: h.check(ctx, url)}
		}(service.name, service.url)
	}

	downstream := make(map[string]serviceHealth, len(services))
	for range services {
		item := <-results
		downstream[item.name] = item.health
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
		slog.WarnContext(ctx, "build downstream health request failed", "url", baseURL, "error", err)
		return serviceHealth{Status: "error", Error: "unavailable"}
	}
	response, err := h.client.Do(request)
	if err != nil {
		slog.WarnContext(ctx, "downstream health request failed", "url", baseURL, "error", err)
		return serviceHealth{Status: "error", Error: "unavailable"}
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		slog.WarnContext(ctx, "downstream health returned non-200", "url", baseURL, "status", response.StatusCode)
		return serviceHealth{Status: "error", Error: "unavailable"}
	}
	var payload struct {
		Status string `json:"status"`
		Commit string `json:"commit"`
		DB     string `json:"db"`
	}
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		slog.WarnContext(ctx, "decode downstream health failed", "url", baseURL, "error", err)
		return serviceHealth{Status: "error", Error: "unavailable"}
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
