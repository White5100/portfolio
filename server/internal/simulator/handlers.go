package simulator

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/routeproof/server/internal/httpx"
	"github.com/routeproof/server/internal/model"
)

type Handler struct {
	store         *Store
	routesURL     string
	checkerURL    string
	internalToken string
	demoRoutesDir string
	client        *http.Client
}

func NewHandler(store *Store, routesURL, checkerURL, internalToken, demoRoutesDir string) *Handler {
	return &Handler{
		store:         store,
		routesURL:     routesURL,
		checkerURL:    checkerURL,
		internalToken: internalToken,
		demoRoutesDir: demoRoutesDir,
		client:        &http.Client{Timeout: 30 * time.Second},
	}
}

func (h *Handler) Register(mux *http.ServeMux, internal func(http.Handler) http.Handler) {
	mux.Handle("GET /internal/scenarios", internal(http.HandlerFunc(h.list)))
	mux.Handle("POST /internal/scenarios", internal(http.HandlerFunc(h.create)))
	mux.Handle("GET /internal/scenarios/{id}", internal(http.HandlerFunc(h.get)))
	mux.Handle("POST /internal/scenarios/{id}/start", internal(http.HandlerFunc(h.start)))
	mux.Handle("POST /internal/scenarios/{id}/reset", internal(http.HandlerFunc(h.reset)))
	mux.Handle("GET /internal/scenarios/{id}/state", internal(http.HandlerFunc(h.state)))
	mux.Handle("GET /internal/scenarios/{id}/stream", internal(http.HandlerFunc(h.stream)))
	mux.Handle("POST /internal/scenarios/{id}/incidents", internal(http.HandlerFunc(h.addIncident)))
	mux.Handle("GET /internal/scenarios/{id}/points", internal(http.HandlerFunc(h.points)))
	mux.Handle("POST /internal/import", internal(http.HandlerFunc(h.importTrack)))
	mux.Handle("POST /internal/import/csv", internal(http.HandlerFunc(h.importCSV)))
}

type importPoint struct {
	TS        string   `json:"ts"`
	Lat       float64  `json:"lat"`
	Lon       float64  `json:"lon"`
	SpeedKMH  *float64 `json:"speed_kmh"`
	Course    *float64 `json:"course"`
	TripID    string   `json:"trip_id"`
	VehicleID string   `json:"vehicle_id"`
}

// importTrack creates a scenario from an uploaded GPS track instead of a
// generated one. The checker then judges real data with exactly the same
// rules, which is the answer to "is this only a simulator?".
func (h *Handler) importTrack(w http.ResponseWriter, r *http.Request) {
	// Восемь мегабайт — это трек на десятки тысяч точек; больше не нужно и
	// потенциально опасно для памяти процесса.
	r.Body = http.MaxBytesReader(w, r.Body, 8<<20)
	var request struct {
		Name      string        `json:"name"`
		RouteID   string        `json:"route_id"`
		VehicleID string        `json:"vehicle_id"`
		Points    []importPoint `json:"points"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		httpx.Error(w, r, http.StatusBadRequest, "bad_request", "invalid import payload")
		return
	}
	if len(request.Points) < 2 {
		httpx.Error(w, r, http.StatusBadRequest, "bad_request", "at least two points are required")
		return
	}
	if len(request.Points) > 200000 {
		httpx.Error(w, r, http.StatusBadRequest, "bad_request", "too many points (max 200000)")
		return
	}
	if len(request.Name) > 120 || len(request.VehicleID) > 64 {
		httpx.Error(w, r, http.StatusBadRequest, "bad_request", "name or vehicle_id is too long")
		return
	}
	if request.Name == "" {
		request.Name = "import"
	}
	if request.VehicleID == "" {
		request.VehicleID = "external-1"
	}

	routes, err := h.loadRoutes(r.Context())
	if err != nil {
		slog.ErrorContext(r.Context(), "load routes for import failed", "error", err)
		httpx.Error(w, r, http.StatusServiceUnavailable, "routes_unavailable", "routes service is unavailable")
		return
	}
	routeID := request.RouteID
	if routeID == "" && len(routes) > 0 {
		routeID = routes[0].ID
	}
	found := false
	for _, route := range routes {
		if route.ID == routeID {
			found = true
			break
		}
	}
	if !found {
		httpx.Error(w, r, http.StatusBadRequest, "bad_request", "unknown route_id")
		return
	}

	points := make([]model.Point, 0, len(request.Points))
	vehicles := make(map[string]bool)
	trips := make(map[string]bool)
	for i, raw := range request.Points {
		ts, err := time.Parse(time.RFC3339, raw.TS)
		if err != nil {
			httpx.Error(w, r, http.StatusBadRequest, "bad_request", fmt.Sprintf("point %d: ts must be RFC3339", i))
			return
		}
		if raw.Lat < -90 || raw.Lat > 90 || raw.Lon < -180 || raw.Lon > 180 {
			httpx.Error(w, r, http.StatusBadRequest, "bad_request", fmt.Sprintf("point %d: coordinates out of range", i))
			return
		}
		vehicleID := raw.VehicleID
		if vehicleID == "" {
			vehicleID = request.VehicleID
		}
		point := model.Point{
			VehicleID: vehicleID,
			TripID:    raw.TripID,
			RouteID:   routeID,
			TS:        ts,
			Lat:       raw.Lat,
			Lon:       raw.Lon,
		}
		if raw.SpeedKMH != nil {
			point.SpeedKMH = *raw.SpeedKMH
		}
		if raw.Course != nil {
			point.Course = *raw.Course
		}
		vehicles[vehicleID] = true
		trips[vehicleID+"\x00"+raw.TripID] = true
		points = append(points, point)
	}
	sort.SliceStable(points, func(i, j int) bool { return points[i].TS.Before(points[j].TS) })

	duration := int(points[len(points)-1].TS.Sub(points[0].TS).Seconds())
	scenario := model.Scenario{
		ID:     "scn_" + randomHex(6),
		Name:   request.Name,
		Params: model.ScenarioParams{Name: request.Name, BusCount: len(vehicles), RouteIDs: []string{routeID}, DurationS: duration},
		Status: "imported",
		// No ground truth: real tracks come without an answer key.
		CreatedAt: time.Now().UTC(),
	}
	if err := h.store.Create(r.Context(), scenario, points); err != nil {
		slog.ErrorContext(r.Context(), "persist imported scenario failed", "error", err, "scenario_id", scenario.ID)
		httpx.Error(w, r, http.StatusInternalServerError, "store_failed", "failed to persist scenario")
		return
	}

	h.runCheck(r.Context(), scenario.ID)

	httpx.JSON(w, http.StatusCreated, map[string]any{
		"id":                 scenario.ID,
		"name":               scenario.Name,
		"status":             scenario.Status,
		"route_id":           routeID,
		"vehicle_id":         request.VehicleID,
		"vehicles":           len(vehicles),
		"trips":              len(trips),
		"points":             len(points),
		"duration_s":         duration,
		"ground_truth_count": 0,
	})
}

// importCSV creates a scenario from a telemetry CSV. It accepts the
// customer's export format and the published point format, multiple vehicles
// and optional trip_id values, so one file can hold several routes or laps.
func (h *Handler) importCSV(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Name              string `json:"name"`
		RouteID           string `json:"route_id"`
		VehicleID         string `json:"vehicle_id"`
		CSV               string `json:"csv"`
		TimezoneOffsetMin *int   `json:"timezone_offset_min"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		httpx.Error(w, r, http.StatusBadRequest, "bad_request", "invalid csv payload")
		return
	}
	if strings.TrimSpace(request.CSV) == "" {
		httpx.Error(w, r, http.StatusBadRequest, "bad_request", "csv is required")
		return
	}
	tzOffset := 300
	if request.TimezoneOffsetMin != nil {
		tzOffset = *request.TimezoneOffsetMin
	}
	points, err := ParseTelemetryCSV(request.CSV, request.VehicleID, tzOffset)
	if err != nil {
		httpx.Error(w, r, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	routes, err := h.loadRoutes(r.Context())
	if err != nil {
		slog.ErrorContext(r.Context(), "load routes for csv import failed", "error", err)
		httpx.Error(w, r, http.StatusServiceUnavailable, "routes_unavailable", "routes service is unavailable")
		return
	}
	routeID := request.RouteID
	if routeID == "" && len(routes) > 0 {
		routeID = routes[0].ID
	}
	found := false
	for _, route := range routes {
		if route.ID == routeID {
			found = true
			break
		}
	}
	if !found {
		httpx.Error(w, r, http.StatusBadRequest, "bad_request", "unknown route_id")
		return
	}

	vehicles := make(map[string]bool)
	trips := make(map[string]bool)
	for i := range points {
		points[i].RouteID = routeID
		vehicles[points[i].VehicleID] = true
		trips[points[i].VehicleID+"\x00"+points[i].TripID] = true
	}
	duration := int(points[len(points)-1].TS.Sub(points[0].TS).Seconds())
	name := strings.TrimSpace(request.Name)
	if name == "" {
		name = "import-csv"
	}
	scenario := model.Scenario{
		ID:   "scn_" + randomHex(6),
		Name: name,
		Params: model.ScenarioParams{
			Name:      name,
			BusCount:  len(vehicles),
			RouteIDs:  []string{routeID},
			DurationS: duration,
			Seed:      0,
		},
		Status: "imported",
		// Real tracks come without an answer key.
		CreatedAt: time.Now().UTC(),
	}
	if err := h.store.Create(r.Context(), scenario, points); err != nil {
		slog.ErrorContext(r.Context(), "persist imported csv failed", "error", err, "scenario_id", scenario.ID)
		httpx.Error(w, r, http.StatusInternalServerError, "store_failed", "failed to persist scenario")
		return
	}
	h.runCheck(r.Context(), scenario.ID)

	httpx.JSON(w, http.StatusCreated, map[string]any{
		"id":                 scenario.ID,
		"name":               scenario.Name,
		"status":             scenario.Status,
		"route_id":           routeID,
		"points":             len(points),
		"vehicles":           len(vehicles),
		"trips":              len(trips),
		"duration_s":         duration,
		"ground_truth_count": 0,
	})
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	httpx.JSON(w, http.StatusOK, h.store.List())
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	// Сценарий на 100 автобусов занимает несколько килобайт; мегабайта хватает
	// с запасом и он не даёт залить в память произвольный объём.
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var params model.ScenarioParams
	if err := json.NewDecoder(r.Body).Decode(&params); err != nil {
		httpx.Error(w, r, http.StatusBadRequest, "bad_request", "invalid scenario payload")
		return
	}
	if params.Name == "" {
		params.Name = "demo"
	}
	if params.BusCount == 0 {
		params.BusCount = 100
	}
	if params.DurationS == 0 {
		params.DurationS = 3600
	}
	if params.Seed == 0 {
		params.Seed = 42
	}
	if err := ValidateParams(params); err != nil {
		httpx.Error(w, r, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	routes, err := h.loadRoutes(r.Context())
	if err != nil {
		slog.ErrorContext(r.Context(), "load routes for scenario failed", "error", err)
		httpx.Error(w, r, http.StatusServiceUnavailable, "routes_unavailable", "routes service is unavailable")
		return
	}
	selected := selectRoutes(routes, params.RouteIDs)
	if len(selected) == 0 {
		httpx.Error(w, r, http.StatusBadRequest, "bad_request", "no matching routes")
		return
	}
	if len(params.BusCounts) > 0 {
		total := 0
		for _, route := range selected {
			count := params.BusCounts[route.ID]
			if count < 0 {
				count = 0
			}
			if count > 500 {
				count = 500
			}
			params.BusCounts[route.ID] = count
			total += count
		}
		if total == 0 {
			httpx.Error(w, r, http.StatusBadRequest, "bad_request", "bus_counts must request at least one bus")
			return
		}
		if total > 500 {
			httpx.Error(w, r, http.StatusBadRequest, "bad_request", "bus_counts total must be <= 500")
			return
		}
		params.BusCount = total
	}

	points, groundTruth, err := Generate(selected, params)
	if err != nil {
		slog.ErrorContext(r.Context(), "generate scenario failed", "error", err)
		httpx.Error(w, r, http.StatusInternalServerError, "generation_failed", "failed to generate scenario")
		return
	}

	scenario := model.Scenario{
		ID:          "scn_" + randomHex(6),
		Name:        params.Name,
		Params:      params,
		Seed:        params.Seed,
		Status:      "generated",
		GroundTruth: groundTruth,
		CreatedAt:   time.Now().UTC(),
	}
	if err := h.store.Create(r.Context(), scenario, points); err != nil {
		slog.ErrorContext(r.Context(), "persist scenario failed", "error", err, "scenario_id", scenario.ID)
		httpx.Error(w, r, http.StatusInternalServerError, "store_failed", "failed to persist scenario")
		return
	}

	h.runCheck(r.Context(), scenario.ID)

	httpx.JSON(w, http.StatusCreated, map[string]any{
		"id":                 scenario.ID,
		"name":               scenario.Name,
		"status":             scenario.Status,
		"bus_count":          params.BusCount,
		"points":             len(points),
		"ground_truth_count": len(groundTruth),
	})
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	scenario, ok := h.store.Get(r.PathValue("id"))
	if !ok {
		httpx.Error(w, r, http.StatusNotFound, "not_found", "scenario not found")
		return
	}
	httpx.JSON(w, http.StatusOK, scenario)
}

func (h *Handler) start(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ok, err := h.store.SetStatus(r.Context(), id, "running")
	if err != nil {
		slog.ErrorContext(r.Context(), "set scenario status failed", "error", err, "scenario_id", id)
		httpx.Error(w, r, http.StatusInternalServerError, "store_failed", "failed to update scenario")
		return
	}
	if !ok {
		httpx.Error(w, r, http.StatusNotFound, "not_found", "scenario not found")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"id": id, "status": "running"})
}

func (h *Handler) reset(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ok, err := h.store.SetStatus(r.Context(), id, "generated")
	if err != nil {
		slog.ErrorContext(r.Context(), "set scenario status failed", "error", err, "scenario_id", id)
		httpx.Error(w, r, http.StatusInternalServerError, "store_failed", "failed to update scenario")
		return
	}
	if !ok {
		httpx.Error(w, r, http.StatusNotFound, "not_found", "scenario not found")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"id": id, "status": "generated"})
}

// addIncident добавляет ещё один заложенный инцидент в существующий сценарий:
// жюри выбирает тип, симулятор пересобирает движение и запускает проверку.
func (h *Handler) addIncident(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	var request struct {
		Type      string `json:"type"`
		DurationS int    `json:"duration_s"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request.Type == "" {
		httpx.Error(w, r, http.StatusBadRequest, "bad_request", "type is required")
		return
	}
	scenario, ok := h.store.Get(r.PathValue("id"))
	if !ok {
		httpx.Error(w, r, http.StatusNotFound, "not_found", "scenario not found")
		return
	}
	routes, err := h.loadRoutes(r.Context())
	if err != nil {
		httpx.Error(w, r, http.StatusServiceUnavailable, "routes_unavailable", err.Error())
		return
	}
	selected := selectRoutes(routes, scenario.Params.RouteIDs)
	if len(selected) == 0 {
		httpx.Error(w, r, http.StatusBadRequest, "bad_request", "scenario has no routes")
		return
	}

	params := scenario.Params
	params.Events = append(append([]string{}, params.Events...), request.Type)
	// По одному инциденту на тип: последняя шина получает добавленный тип.
	params.IncidentCount = len(params.Events)

	points, groundTruth, err := Generate(selected, params)
	if err != nil {
		httpx.Error(w, r, http.StatusInternalServerError, "generation_failed", err.Error())
		return
	}

	scenario.Params = params
	scenario.GroundTruth = groundTruth
	if err := h.store.Create(r.Context(), scenario, points); err != nil {
		httpx.Error(w, r, http.StatusInternalServerError, "store_failed", err.Error())
		return
	}
	h.runCheck(r.Context(), scenario.ID)

	httpx.JSON(w, http.StatusCreated, map[string]any{
		"id":                 scenario.ID,
		"status":             scenario.Status,
		"points":             len(points),
		"ground_truth_count": len(groundTruth),
		"added":              request.Type,
	})
}

// stream отдаёт состояние сценария потоком (Server-Sent Events) раз в секунду.
// Клиент использует его вместо опроса, а при обрыве возвращается к polling.
func (h *Handler) stream(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, ok := h.store.Get(id); !ok {
		httpx.Error(w, r, http.StatusNotFound, "not_found", "scenario not found")
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		httpx.Error(w, r, http.StatusInternalServerError, "internal", "streaming unsupported")
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	send := func() bool {
		state, ok := h.store.State(id, time.Now().UTC())
		if !ok {
			return false
		}
		payload, err := json.Marshal(state)
		if err != nil {
			return false
		}
		if _, err := fmt.Fprintf(w, "event: state\ndata: %s\n\n", payload); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}

	if !send() {
		return
	}
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			if !send() {
				return
			}
		}
	}
}

func (h *Handler) state(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	at := time.Now().UTC()
	if value := r.URL.Query().Get("t"); value != "" {
		parsed, err := time.Parse(time.RFC3339, value)
		if err != nil {
			httpx.Error(w, r, http.StatusBadRequest, "bad_request", "t must be RFC3339")
			return
		}
		at = parsed
	}
	state, ok := h.store.State(id, at)
	if !ok {
		httpx.Error(w, r, http.StatusNotFound, "not_found", "scenario not found")
		return
	}
	httpx.JSON(w, http.StatusOK, state)
}

func (h *Handler) points(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, ok := h.store.Get(id); !ok {
		httpx.Error(w, r, http.StatusNotFound, "not_found", "scenario not found")
		return
	}
	points := h.store.Points(id)
	if vehicleID := r.URL.Query().Get("vehicle_id"); vehicleID != "" {
		filtered := make([]model.Point, 0, len(points)/4)
		for _, point := range points {
			if point.VehicleID == vehicleID {
				filtered = append(filtered, point)
			}
		}
		points = filtered
	}
	httpx.JSON(w, http.StatusOK, points)
}

func (h *Handler) runCheck(ctx context.Context, scenarioID string) {
	payload, err := json.Marshal(map[string]string{"scenario_id": scenarioID})
	if err != nil {
		slog.WarnContext(ctx, "marshal checker request failed", "error", err)
		return
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, h.checkerURL+"/internal/check", bytes.NewReader(payload))
	if err != nil {
		slog.WarnContext(ctx, "build checker request failed", "error", err)
		return
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Internal-Token", h.internalToken)
	response, err := h.client.Do(request)
	if err != nil {
		slog.WarnContext(ctx, "checker request failed", "error", err)
		return
	}
	defer response.Body.Close()
	if response.StatusCode >= http.StatusMultipleChoices {
		slog.WarnContext(ctx, "checker returned an error", "status", response.StatusCode)
	}
}

func (h *Handler) loadRoutes(ctx context.Context) ([]model.Route, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, h.routesURL+"/internal/routes", nil)
	if err == nil {
		request.Header.Set("X-Internal-Token", h.internalToken)
		response, requestErr := h.client.Do(request)
		if requestErr == nil {
			defer response.Body.Close()
			if response.StatusCode == http.StatusOK {
				var routes []model.Route
				if decodeErr := json.NewDecoder(response.Body).Decode(&routes); decodeErr == nil && len(routes) > 0 {
					return routes, nil
				}
			}
		}
	}
	// Fallback for local demos when the routes service is not running.
	return readRoutesDir(h.demoRoutesDir)
}

func readRoutesDir(dir string) ([]model.Route, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil || len(files) == 0 {
		return nil, fmt.Errorf("routes service unavailable and no demo routes in %s", dir)
	}
	routes := make([]model.Route, 0, len(files))
	for _, file := range files {
		content, err := os.ReadFile(file)
		if err != nil {
			return nil, fmt.Errorf("read route %s: %w", file, err)
		}
		var route model.Route
		if err := json.Unmarshal(content, &route); err != nil {
			return nil, fmt.Errorf("parse route %s: %w", file, err)
		}
		routes = append(routes, route)
	}
	return routes, nil
}

func selectRoutes(routes []model.Route, ids []string) []model.Route {
	if len(ids) == 0 {
		return routes
	}
	allowed := make(map[string]bool, len(ids))
	for _, id := range ids {
		allowed[id] = true
	}
	result := make([]model.Route, 0, len(ids))
	for _, route := range routes {
		if allowed[route.ID] {
			result = append(result, route)
		}
	}
	return result
}

func randomHex(bytes int) string {
	buffer := make([]byte, bytes)
	if _, err := rand.Read(buffer); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(buffer)
}
