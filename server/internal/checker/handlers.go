package checker

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/routeproof/server/internal/httpx"
	"github.com/routeproof/server/internal/model"
)

type Handler struct {
	store         *Store
	simulatorURL  string
	routesURL     string
	internalToken string
	client        *http.Client
}

func NewHandler(store *Store, simulatorURL, routesURL, internalToken string) *Handler {
	return &Handler{
		store:         store,
		simulatorURL:  simulatorURL,
		routesURL:     routesURL,
		internalToken: internalToken,
		client:        &http.Client{Timeout: 20 * time.Second},
	}
}

func (h *Handler) Register(mux *http.ServeMux, internal func(http.Handler) http.Handler) {
	mux.Handle("POST /internal/check", internal(http.HandlerFunc(h.check)))
	mux.Handle("GET /internal/trips", internal(http.HandlerFunc(h.list)))
	mux.Handle("GET /internal/trips/{id}", internal(http.HandlerFunc(h.get)))
	mux.Handle("GET /internal/trips/{id}/events", internal(http.HandlerFunc(h.events)))
	mux.Handle("GET /internal/trips/{id}/points", internal(http.HandlerFunc(h.points)))
	mux.Handle("GET /internal/quality/{scenario_id}", internal(http.HandlerFunc(h.quality)))
	mux.Handle("GET /internal/scenarios/{id}/quality", internal(http.HandlerFunc(h.qualityByScenario)))
}

func (h *Handler) check(w http.ResponseWriter, r *http.Request) {
	var request struct {
		ScenarioID string `json:"scenario_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request.ScenarioID == "" {
		httpx.Error(w, r, http.StatusBadRequest, "bad_request", "scenario_id is required")
		return
	}

	var scenario model.Scenario
	if err := h.fetchJSON(r.Context(), h.simulatorURL+"/internal/scenarios/"+request.ScenarioID, &scenario); err != nil {
		httpx.Error(w, r, http.StatusServiceUnavailable, "simulator_unavailable", err.Error())
		return
	}
	var points []model.Point
	if err := h.fetchJSON(r.Context(), h.simulatorURL+"/internal/scenarios/"+request.ScenarioID+"/points", &points); err != nil {
		httpx.Error(w, r, http.StatusServiceUnavailable, "simulator_unavailable", err.Error())
		return
	}
	var routes []model.Route
	if err := h.fetchJSON(r.Context(), h.routesURL+"/internal/routes", &routes); err != nil {
		httpx.Error(w, r, http.StatusServiceUnavailable, "routes_unavailable", err.Error())
		return
	}

	trips, events, quality := Check(request.ScenarioID, routes, points, scenario.GroundTruth, DefaultConfig())
	if err := h.store.Save(r.Context(), request.ScenarioID, trips, events, quality); err != nil {
		slog.WarnContext(r.Context(), "persist checker result failed", "error", err)
	}

	httpx.JSON(w, http.StatusOK, map[string]any{
		"scenario_id": request.ScenarioID,
		"trips":       trips,
		"quality":     quality,
	})
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	httpx.JSON(w, http.StatusOK, h.store.List(r.URL.Query().Get("scenario_id")))
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	trip, ok := h.store.Get(r.PathValue("id"))
	if !ok {
		httpx.Error(w, r, http.StatusNotFound, "not_found", "trip not found")
		return
	}
	httpx.JSON(w, http.StatusOK, trip)
}

func (h *Handler) events(w http.ResponseWriter, r *http.Request) {
	events, ok := h.store.Events(r.PathValue("id"))
	if !ok {
		httpx.Error(w, r, http.StatusNotFound, "not_found", "trip not found")
		return
	}
	httpx.JSON(w, http.StatusOK, events)
}

// points returns the actual GPS track of a single trip. The points live in the
// simulator service; the checker only knows the vehicle and scenario ids.
func (h *Handler) points(w http.ResponseWriter, r *http.Request) {
	trip, ok := h.store.Get(r.PathValue("id"))
	if !ok {
		httpx.Error(w, r, http.StatusNotFound, "not_found", "trip not found")
		return
	}
	query := url.Values{"vehicle_id": {trip.VehicleID}}
	target := h.simulatorURL + "/internal/scenarios/" + url.PathEscape(trip.ScenarioID) + "/points?" + query.Encode()
	var points []model.Point
	if err := h.fetchJSON(r.Context(), target, &points); err != nil {
		httpx.Error(w, r, http.StatusServiceUnavailable, "simulator_unavailable", err.Error())
		return
	}
	httpx.JSON(w, http.StatusOK, points)
}

func (h *Handler) quality(w http.ResponseWriter, r *http.Request) {
	h.qualityFor(w, r, r.PathValue("scenario_id"))
}

func (h *Handler) qualityByScenario(w http.ResponseWriter, r *http.Request) {
	h.qualityFor(w, r, r.PathValue("id"))
}

func (h *Handler) qualityFor(w http.ResponseWriter, r *http.Request, scenarioID string) {
	quality, ok := h.store.Quality(scenarioID)
	if !ok {
		httpx.Error(w, r, http.StatusNotFound, "not_found", "quality run not found")
		return
	}
	httpx.JSON(w, http.StatusOK, quality)
}

func (h *Handler) fetchJSON(ctx context.Context, url string, target any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	request.Header.Set("X-Internal-Token", h.internalToken)
	response, err := h.client.Do(request)
	if err != nil {
		return fmt.Errorf("request %s: %w", url, err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("%s returned %d", url, response.StatusCode)
	}
	if err := json.NewDecoder(response.Body).Decode(target); err != nil {
		return fmt.Errorf("decode %s: %w", url, err)
	}
	return nil
}
