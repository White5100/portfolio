package reports

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/routeproof/server/internal/httpx"
	"github.com/routeproof/server/internal/model"
)

type Handler struct {
	checkerURL    string
	internalToken string
	client        *http.Client
}

func NewHandler(checkerURL, internalToken string) *Handler {
	return &Handler{
		checkerURL:    checkerURL,
		internalToken: internalToken,
		client:        &http.Client{Timeout: 10 * time.Second},
	}
}

func (h *Handler) Register(mux *http.ServeMux, internal func(http.Handler) http.Handler) {
	mux.Handle("GET /internal/reports/trips", internal(http.HandlerFunc(h.tripsJSON)))
	mux.Handle("GET /internal/reports/trips.csv", internal(http.HandlerFunc(h.tripsCSV)))
	mux.Handle("GET /internal/reports/quality", internal(http.HandlerFunc(h.quality)))
}

func (h *Handler) tripsJSON(w http.ResponseWriter, r *http.Request) {
	var trips []model.Trip
	query := url.Values{}
	query.Set("scenario_id", r.URL.Query().Get("scenario_id"))
	if err := h.fetch(r.Context(), "/internal/trips?"+query.Encode(), &trips); err != nil {
		httpx.Error(w, r, http.StatusServiceUnavailable, "checker_unavailable", "checker service is unavailable")
		return
	}
	httpx.JSON(w, http.StatusOK, trips)
}

func (h *Handler) quality(w http.ResponseWriter, r *http.Request) {
	var quality model.Quality
	scenarioID := r.URL.Query().Get("scenario_id")
	if scenarioID == "" {
		httpx.Error(w, r, http.StatusBadRequest, "bad_request", "scenario_id is required")
		return
	}
	if err := h.fetch(r.Context(), "/internal/quality/"+scenarioID, &quality); err != nil {
		httpx.Error(w, r, http.StatusServiceUnavailable, "checker_unavailable", "checker service is unavailable")
		return
	}
	httpx.JSON(w, http.StatusOK, quality)
}

func (h *Handler) tripsCSV(w http.ResponseWriter, r *http.Request) {
	var trips []model.Trip
	scenarioID := r.URL.Query().Get("scenario_id")
	query := url.Values{}
	query.Set("scenario_id", scenarioID)
	if err := h.fetch(r.Context(), "/internal/trips?"+query.Encode(), &trips); err != nil {
		httpx.Error(w, r, http.StatusServiceUnavailable, "checker_unavailable", "checker service is unavailable")
		return
	}

	var buffer bytes.Buffer
	_, _ = buffer.WriteString("\ufeff")
	writer := csv.NewWriter(&buffer)
	writer.Comma = ';'
	_ = writer.Write([]string{
		"trip_id", "scenario_id", "route_id", "vehicle_id", "verdict",
		"stops_passed_pct", "avg_delay_s", "max_deviation_m", "events_count", "reasons",
	})
	for _, trip := range trips {
		_ = writer.Write([]string{
			csvSafe(trip.ID),
			csvSafe(trip.ScenarioID),
			csvSafe(trip.RouteID),
			csvSafe(trip.VehicleID),
			csvSafe(trip.Verdict),
			strconv.FormatFloat(trip.Metrics.StopsPassedPct, 'f', 1, 64),
			strconv.FormatFloat(trip.Metrics.AvgDelayS, 'f', 0, 64),
			strconv.FormatFloat(trip.Metrics.MaxDeviationM, 'f', 0, 64),
			strconv.Itoa(trip.Metrics.EventsCount),
			csvSafe(strings.Join(trip.Reasons, " | ")),
		})
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		slog.ErrorContext(r.Context(), "build trips csv failed", "error", err)
		httpx.Error(w, r, http.StatusInternalServerError, "csv_failed", "failed to build report")
		return
	}

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="routeproof-trips.csv"`)
	if _, err := w.Write(buffer.Bytes()); err != nil {
		slog.WarnContext(r.Context(), "write trips csv failed", "error", err)
	}
}

// csvSafe prevents spreadsheet formula injection without changing normal IDs.
func csvSafe(value string) string {
	if value == "" {
		return value
	}
	switch value[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + value
	default:
		return value
	}
}

func (h *Handler) fetch(ctx context.Context, path string, target any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, h.checkerURL+path, nil)
	if err != nil {
		slog.ErrorContext(ctx, "build reports upstream request failed", "path", path, "error", err)
		return fmt.Errorf("build request: %w", err)
	}
	request.Header.Set("X-Internal-Token", h.internalToken)
	response, err := h.client.Do(request)
	if err != nil {
		slog.ErrorContext(ctx, "reports upstream request failed", "path", path, "error", err)
		return fmt.Errorf("request checker: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		slog.WarnContext(ctx, "reports upstream returned non-200", "path", path, "status", response.StatusCode)
		return fmt.Errorf("checker returned %d", response.StatusCode)
	}
	if err := json.NewDecoder(response.Body).Decode(target); err != nil {
		slog.ErrorContext(ctx, "decode reports upstream response failed", "path", path, "error", err)
		return fmt.Errorf("decode checker response: %w", err)
	}
	return nil
}
