package routes

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/routeproof/server/internal/geo"
	"github.com/routeproof/server/internal/httpx"
	"github.com/routeproof/server/internal/model"
)

type routeImportRequest struct {
	ID            string               `json:"id"`
	Name          string               `json:"name"`
	Direction     string               `json:"direction"`
	Geometry      json.RawMessage      `json:"geometry"`
	Stops         []model.Stop         `json:"stops"`
	Schedule      []model.Schedule     `json:"schedule"`
	ControlPoints []model.ControlPoint `json:"control_points"`
}

// importRoute adds a route from the customer's formats: WKT LINESTRING,
// GeoJSON LineString or a [lon,lat] array. The same endpoint is used by the
// case-data converter, so a forward/reverse pair becomes two route records.
func (h *Handler) importRoute(w http.ResponseWriter, r *http.Request) {
	var request routeImportRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		httpx.Error(w, r, http.StatusBadRequest, "bad_request", "invalid route payload")
		return
	}
	route, err := buildRoute(request)
	if err != nil {
		httpx.Error(w, r, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if err := h.store.Upsert(r.Context(), route); err != nil {
		httpx.Error(w, r, http.StatusServiceUnavailable, "db_unavailable", "failed to save route")
		return
	}
	httpx.JSON(w, http.StatusCreated, route)
}

func buildRoute(request routeImportRequest) (model.Route, error) {
	id := strings.TrimSpace(request.ID)
	if id == "" {
		return model.Route{}, fmt.Errorf("route id is required")
	}
	name := strings.TrimSpace(request.Name)
	if name == "" {
		name = id
	}
	direction := strings.ToLower(strings.TrimSpace(request.Direction))
	switch direction {
	case "", "forward", "reverse", "loop":
	default:
		return model.Route{}, fmt.Errorf("direction must be forward, reverse or loop")
	}

	points, err := decodeGeometry(request.Geometry)
	if err != nil {
		return model.Route{}, err
	}
	geometry := make([][2]float64, 0, len(points))
	for _, point := range points {
		geometry = append(geometry, [2]float64{point.Lon, point.Lat})
	}

	stops, err := normalizeStops(request.Stops, points)
	if err != nil {
		return model.Route{}, err
	}
	controlPoints, err := normalizeControlPoints(request.ControlPoints, points)
	if err != nil {
		return model.Route{}, err
	}
	schedule := request.Schedule
	if schedule == nil {
		schedule = []model.Schedule{}
	}

	return model.Route{
		ID:            id,
		Name:          name,
		Direction:     direction,
		Geometry:      geometry,
		Stops:         stops,
		Schedule:      schedule,
		ControlPoints: controlPoints,
	}, nil
}

func decodeGeometry(raw json.RawMessage) ([]geo.Pt, error) {
	if len(raw) == 0 {
		return nil, fmt.Errorf("geometry is required")
	}
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		return geo.ParseLineString(text)
	}
	return geo.ParseLineString(string(raw))
}

func normalizeStops(stops []model.Stop, route []geo.Pt) ([]model.Stop, error) {
	if len(stops) > 5000 {
		return nil, fmt.Errorf("too many stops")
	}
	result := make([]model.Stop, 0, len(stops))
	ids := make(map[string]bool, len(stops))
	for i, stop := range stops {
		if stop.ID == "" {
			stop.ID = fmt.Sprintf("stop-%d", i+1)
		}
		if ids[stop.ID] {
			return nil, fmt.Errorf("duplicate stop id %q", stop.ID)
		}
		ids[stop.ID] = true
		if stop.Seq <= 0 {
			stop.Seq = i + 1
		}
		if stop.Name == "" {
			stop.Name = stop.ID
		}
		if stop.Lon < -180 || stop.Lon > 180 || stop.Lat < -90 || stop.Lat > 90 {
			return nil, fmt.Errorf("stop %q has invalid coordinates", stop.ID)
		}
		// A 2 km guard catches swapped latitude/longitude without rejecting
		// stops that are a few tens of metres off the line.
		if distance, _ := geo.DistanceToRouteMeters(route, geo.Pt{Lon: stop.Lon, Lat: stop.Lat}); distance > 2000 {
			return nil, fmt.Errorf("stop %q is %.0f m from the geometry", stop.ID, distance)
		}
		result = append(result, stop)
	}
	return result, nil
}

func normalizeControlPoints(points []model.ControlPoint, route []geo.Pt) ([]model.ControlPoint, error) {
	if len(points) > 100 {
		return nil, fmt.Errorf("too many control points")
	}
	result := make([]model.ControlPoint, 0, len(points))
	ids := make(map[string]bool, len(points))
	for i, point := range points {
		if point.ID == "" {
			point.ID = fmt.Sprintf("cp-%d", i+1)
		}
		if ids[point.ID] {
			return nil, fmt.Errorf("duplicate control point id %q", point.ID)
		}
		ids[point.ID] = true
		if point.Seq <= 0 {
			point.Seq = i + 1
		}
		if point.Name == "" {
			point.Name = point.ID
		}
		if point.Lon < -180 || point.Lon > 180 || point.Lat < -90 || point.Lat > 90 {
			return nil, fmt.Errorf("control point %q has invalid coordinates", point.ID)
		}
		if len(route) >= 2 {
			if distance, _ := geo.DistanceToRouteMeters(route, geo.Pt{Lon: point.Lon, Lat: point.Lat}); distance > 2000 {
				return nil, fmt.Errorf("control point %q is %.0f m from the route", point.ID, distance)
			}
		}
		result = append(result, point)
	}
	return result, nil
}

func toGeo(geometry [][2]float64) []geo.Pt {
	points := make([]geo.Pt, 0, len(geometry))
	for _, pair := range geometry {
		points = append(points, geo.Pt{Lon: pair[0], Lat: pair[1]})
	}
	return points
}

// updateControlPoints replaces the checkpoint list of an existing route.
func (h *Handler) updateControlPoints(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		httpx.Error(w, r, http.StatusBadRequest, "bad_request", "cannot read payload")
		return
	}
	var points []model.ControlPoint
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) > 0 && trimmed[0] == '[' {
		if err := json.Unmarshal(trimmed, &points); err != nil {
			httpx.Error(w, r, http.StatusBadRequest, "bad_request", "invalid control point payload")
			return
		}
	} else {
		var payload struct {
			ControlPoints []model.ControlPoint `json:"control_points"`
		}
		if err := json.Unmarshal(trimmed, &payload); err != nil {
			httpx.Error(w, r, http.StatusBadRequest, "bad_request", "invalid control point payload")
			return
		}
		points = payload.ControlPoints
	}
	id := r.PathValue("id")
	route, err := h.store.Get(r.Context(), id)
	if errors.Is(err, ErrNotFound) {
		httpx.Error(w, r, http.StatusNotFound, "not_found", "route not found")
		return
	}
	if err != nil {
		httpx.Error(w, r, http.StatusServiceUnavailable, "db_unavailable", "routes database is unavailable")
		return
	}
	normalized, err := normalizeControlPoints(points, toGeo(route.Geometry))
	if err != nil {
		httpx.Error(w, r, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if err := h.store.UpdateControlPoints(r.Context(), id, normalized); err != nil {
		if errors.Is(err, ErrNotFound) {
			httpx.Error(w, r, http.StatusNotFound, "not_found", "route not found")
			return
		}
		httpx.Error(w, r, http.StatusServiceUnavailable, "db_unavailable", "failed to save control points")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"route_id": id, "control_points": normalized})
}
