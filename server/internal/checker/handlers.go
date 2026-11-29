package checker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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
	mux.Handle("POST /internal/scenarios/{id}/recheck", internal(http.HandlerFunc(h.recheck)))
	mux.Handle("GET /internal/scenarios/{id}/hotspots", internal(http.HandlerFunc(h.hotspots)))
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
		httpx.Error(w, r, http.StatusServiceUnavailable, "simulator_unavailable", "simulator service is unavailable")
		return
	}
	var points []model.Point
	if err := h.fetchJSON(r.Context(), h.simulatorURL+"/internal/scenarios/"+request.ScenarioID+"/points", &points); err != nil {
		httpx.Error(w, r, http.StatusServiceUnavailable, "simulator_unavailable", "simulator service is unavailable")
		return
	}
	var routes []model.Route
	if err := h.fetchJSON(r.Context(), h.routesURL+"/internal/routes", &routes); err != nil {
		httpx.Error(w, r, http.StatusServiceUnavailable, "routes_unavailable", "routes service is unavailable")
		return
	}

	trips, events, quality := Check(request.ScenarioID, routes, points, scenario.GroundTruth, DefaultConfig())
	if err := h.store.Save(r.Context(), request.ScenarioID, trips, events, quality); err != nil {
		slog.ErrorContext(r.Context(), "persist checker result failed", "error", err, "scenario_id", request.ScenarioID)
		httpx.Error(w, r, http.StatusInternalServerError, "store_failed", "failed to persist checker result")
		return
	}

	httpx.JSON(w, http.StatusOK, map[string]any{
		"scenario_id": request.ScenarioID,
		"trips":       trips,
		"quality":     quality,
	})
}

// checkOverrides carries optional rule thresholds for a what-if recompute.
type checkOverrides struct {
	DeviationM           *float64 `json:"deviation_threshold_m"`
	MinDurationS         *int     `json:"min_duration_s"`
	GPSGapS              *int     `json:"gps_gap_s"`
	StopRadiusM          *float64 `json:"stop_radius_m"`
	ControlPointRadiusM  *float64 `json:"control_point_radius_m"`
	ScheduleToleranceS   *int     `json:"schedule_tolerance_s"`
	ScheduleEarlyS       *int     `json:"schedule_early_s"`
	StopsThresholdPct    *float64 `json:"stops_threshold_pct"`
	ControlPointsEnabled *bool    `json:"control_points_enabled"`
	StopsEnabled         *bool    `json:"stops_enabled"`
	CombineMode          *string  `json:"combine_mode"`
	CriticalStopS        *int     `json:"critical_stop_s"`
}

func (o checkOverrides) validate() error {
	if o.DeviationM != nil && *o.DeviationM <= 0 {
		return fmt.Errorf("deviation_threshold_m must be positive")
	}
	if o.StopRadiusM != nil && *o.StopRadiusM <= 0 {
		return fmt.Errorf("stop_radius_m must be positive")
	}
	if o.ControlPointRadiusM != nil && *o.ControlPointRadiusM <= 0 {
		return fmt.Errorf("control_point_radius_m must be positive")
	}
	if o.ScheduleToleranceS != nil && *o.ScheduleToleranceS < 0 {
		return fmt.Errorf("schedule_tolerance_s must be non-negative")
	}
	if o.ScheduleEarlyS != nil && *o.ScheduleEarlyS < 0 {
		return fmt.Errorf("schedule_early_s must be non-negative")
	}
	if o.StopsThresholdPct != nil && (*o.StopsThresholdPct < 0 || *o.StopsThresholdPct > 100) {
		return fmt.Errorf("stops_threshold_pct must be between 0 and 100")
	}
	if o.CombineMode != nil && *o.CombineMode != "or" && *o.CombineMode != "and" {
		return fmt.Errorf(`combine_mode must be "or" or "and"`)
	}
	if o.CriticalStopS != nil && *o.CriticalStopS <= 0 {
		return fmt.Errorf("critical_stop_s must be positive")
	}
	return nil
}

func (o checkOverrides) config() Config {
	cfg := DefaultConfig()
	if o.DeviationM != nil && *o.DeviationM > 0 {
		cfg.DeviationThresholdM = *o.DeviationM
	}
	if o.MinDurationS != nil && *o.MinDurationS > 0 {
		cfg.DeviationMinDurationS = *o.MinDurationS
	}
	if o.GPSGapS != nil && *o.GPSGapS > 0 {
		cfg.GPSGapS = *o.GPSGapS
	}
	if o.StopRadiusM != nil && *o.StopRadiusM > 0 {
		cfg.StopRadiusM = *o.StopRadiusM
	}
	if o.ControlPointRadiusM != nil && *o.ControlPointRadiusM > 0 {
		cfg.ControlPointRadiusM = *o.ControlPointRadiusM
	}
	if o.ScheduleToleranceS != nil && *o.ScheduleToleranceS >= 0 {
		cfg.ScheduleToleranceS = *o.ScheduleToleranceS
	}
	if o.ScheduleEarlyS != nil && *o.ScheduleEarlyS >= 0 {
		cfg.ScheduleEarlyS = *o.ScheduleEarlyS
	}
	if o.StopsThresholdPct != nil {
		cfg.StopsThresholdPct = *o.StopsThresholdPct
	}
	if o.ControlPointsEnabled != nil {
		cfg.ControlPointsEnabled = *o.ControlPointsEnabled
	}
	if o.StopsEnabled != nil {
		cfg.StopsEnabled = *o.StopsEnabled
	}
	if o.CombineMode != nil {
		cfg.CombineMode = *o.CombineMode
	}
	if o.CriticalStopS != nil {
		cfg.CriticalStopS = *o.CriticalStopS
	}
	return cfg
}

// recheck recomputes trips, verdicts and quality with different rule thresholds
// without regenerating the scenario: the "what-if" step for the jury.
func (h *Handler) recheck(w http.ResponseWriter, r *http.Request) {
	scenarioID := r.PathValue("id")

	var overrides checkOverrides
	if err := json.NewDecoder(r.Body).Decode(&overrides); err != nil && !errors.Is(err, io.EOF) {
		httpx.Error(w, r, http.StatusBadRequest, "bad_request", "invalid threshold overrides")
		return
	}
	if err := overrides.validate(); err != nil {
		httpx.Error(w, r, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	cfg := overrides.config()

	var scenario model.Scenario
	if err := h.fetchJSON(r.Context(), h.simulatorURL+"/internal/scenarios/"+scenarioID, &scenario); err != nil {
		httpx.Error(w, r, http.StatusServiceUnavailable, "simulator_unavailable", "simulator service is unavailable")
		return
	}
	var points []model.Point
	if err := h.fetchJSON(r.Context(), h.simulatorURL+"/internal/scenarios/"+scenarioID+"/points", &points); err != nil {
		httpx.Error(w, r, http.StatusServiceUnavailable, "simulator_unavailable", "simulator service is unavailable")
		return
	}
	var routes []model.Route
	if err := h.fetchJSON(r.Context(), h.routesURL+"/internal/routes", &routes); err != nil {
		httpx.Error(w, r, http.StatusServiceUnavailable, "routes_unavailable", "routes service is unavailable")
		return
	}

	trips, events, quality := Check(scenarioID, routes, points, scenario.GroundTruth, cfg)
	if err := h.store.Save(r.Context(), scenarioID, trips, events, quality); err != nil {
		slog.ErrorContext(r.Context(), "persist recomputed result failed", "error", err, "scenario_id", scenarioID)
		httpx.Error(w, r, http.StatusInternalServerError, "store_failed", "failed to persist checker result")
		return
	}

	pass, fail := 0, 0
	for _, trip := range trips {
		if trip.Verdict == "pass" {
			pass++
		} else {
			fail++
		}
	}

	httpx.JSON(w, http.StatusOK, map[string]any{
		"scenario_id": scenarioID,
		"quality":     quality,
		"trips_pass":  pass,
		"trips_fail":  fail,
		"events":      len(events),
		"config": map[string]any{
			"deviation_threshold_m":  cfg.DeviationThresholdM,
			"min_duration_s":         cfg.DeviationMinDurationS,
			"gps_gap_s":              cfg.GPSGapS,
			"stop_radius_m":          cfg.StopRadiusM,
			"control_point_radius_m": cfg.ControlPointRadiusM,
			"schedule_tolerance_s":   cfg.ScheduleToleranceS,
			"schedule_early_s":       cfg.ScheduleEarlyS,
			"stops_threshold_pct":    cfg.StopsThresholdPct,
			"control_points_enabled": cfg.ControlPointsEnabled,
			"stops_enabled":          cfg.StopsEnabled,
			"combine_mode":           cfg.CombineMode,
		},
	})
}

// hotspots отдаёт агрегацию событий по участкам между остановками: из неё
// строится тепловая карта проблемных мест.
func (h *Handler) hotspots(w http.ResponseWriter, r *http.Request) {
	httpx.JSON(w, http.StatusOK, h.store.Hotspots(r.PathValue("id")))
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
		httpx.Error(w, r, http.StatusServiceUnavailable, "simulator_unavailable", "simulator service is unavailable")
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
		slog.ErrorContext(ctx, "build checker upstream request failed", "url", url, "error", err)
		return fmt.Errorf("build request: %w", err)
	}
	request.Header.Set("X-Internal-Token", h.internalToken)
	response, err := h.client.Do(request)
	if err != nil {
		slog.ErrorContext(ctx, "checker upstream request failed", "url", url, "error", err)
		return fmt.Errorf("request upstream: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		slog.WarnContext(ctx, "checker upstream returned non-200", "url", url, "status", response.StatusCode)
		return fmt.Errorf("upstream returned %d", response.StatusCode)
	}
	if err := json.NewDecoder(response.Body).Decode(target); err != nil {
		slog.ErrorContext(ctx, "decode checker upstream response failed", "url", url, "error", err)
		return fmt.Errorf("decode upstream response: %w", err)
	}
	return nil
}
