package simulator

import (
	"context"
	"sort"
	"testing"
	"time"

	"github.com/routeproof/server/internal/geo"
	"github.com/routeproof/server/internal/model"
)

func demoRoutes(t *testing.T) []model.Route {
	t.Helper()
	routes, err := readRoutesDir("../../../demo/routes")
	if err != nil {
		t.Fatalf("read demo routes: %v", err)
	}
	return routes
}

func TestGPSIntervalIsRandomWithinCustomerRange(t *testing.T) {
	routes := demoRoutes(t)
	points, _, err := Generate(pickRoutes(routes, 1), model.ScenarioParams{
		Name:            "jitter",
		BusCount:        1,
		RouteIDs:        demoRouteIDs(routes, 1),
		Events:          []string{"none"},
		Seed:            7,
		DurationS:       1800,
		GPSIntervalMinS: 5,
		GPSIntervalMaxS: 45,
		GPSDropPct:      0.0001,
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	byVehicle := map[string][]model.Point{}
	for _, point := range points {
		byVehicle[point.VehicleID] = append(byVehicle[point.VehicleID], point)
	}
	var intervals []int
	for _, list := range byVehicle {
		for i := 1; i < len(list); i++ {
			intervals = append(intervals, int(list[i].TS.Sub(list[i-1].TS).Seconds()))
		}
	}
	if len(intervals) < 20 {
		t.Fatalf("too few intervals: %d", len(intervals))
	}
	distinct := map[int]bool{}
	for _, interval := range intervals {
		distinct[interval] = true
		if interval < 5 || interval > 45 {
			t.Fatalf("interval %d is outside 5..45", interval)
		}
	}
	if len(distinct) < 5 {
		t.Fatalf("expected a random step, got only %d distinct values", len(distinct))
	}
}

func TestGeneratedBusesAreVisibleImmediately(t *testing.T) {
	routes := demoRoutes(t)
	params := model.ScenarioParams{
		Name:      "live",
		BusCount:  100,
		RouteIDs:  demoRouteIDs(routes, 3),
		Events:    []string{"deviation", "gps_loss", "outlier", "delay"},
		Seed:      6,
		DurationS: 7200,
	}
	points, groundTruth, err := Generate(routes, params)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(groundTruth) != 4 {
		t.Fatalf("expected 4 ground truth events, got %d", len(groundTruth))
	}

	store := NewStore(nil)
	scenario := model.Scenario{ID: "scn_test", Params: params, Seed: params.Seed, Status: "running"}
	if err := store.Create(context.Background(), scenario, points); err != nil {
		t.Fatalf("store scenario: %v", err)
	}

	now := time.Now().UTC()
	state, ok := store.State(scenario.ID, now)
	if !ok {
		t.Fatal("state not found")
	}
	if len(state.Buses) != params.BusCount {
		t.Fatalf("live map must show all %d buses right after generation, got %d", params.BusCount, len(state.Buses))
	}

	// Buses must keep moving for the whole demo window instead of parking at
	// the terminal after the first short trip.
	later, _ := store.State(scenario.ID, now.Add(2*time.Minute))
	if len(later.Buses) != params.BusCount {
		t.Fatalf("expected %d buses two minutes later, got %d", params.BusCount, len(later.Buses))
	}
	moved := 0
	before := make(map[string]model.Point, len(state.Buses))
	for _, bus := range state.Buses {
		before[bus.VehicleID] = bus
	}
	for _, bus := range later.Buses {
		old, exists := before[bus.VehicleID]
		if !exists {
			continue
		}
		if old.Lat != bus.Lat || old.Lon != bus.Lon {
			moved++
		}
	}
	if moved < params.BusCount*8/10 {
		t.Fatalf("expected at least 80%% of buses to move in two minutes, got %d/%d", moved, params.BusCount)
	}

	// Twenty minutes in the bus must still be driving: it shuttles between the
	// terminals instead of parking at the last stop. Measure the real distance
	// covered in one minute, not raw coordinate equality — GPS noise alone
	// changes the last digits of a parked bus.
	lateA, _ := store.State(scenario.ID, now.Add(20*time.Minute))
	lateB, _ := store.State(scenario.ID, now.Add(21*time.Minute))
	positions := make(map[string]model.Point, len(lateA.Buses))
	for _, bus := range lateA.Buses {
		positions[bus.VehicleID] = bus
	}
	driving := 0
	for _, bus := range lateB.Buses {
		old, exists := positions[bus.VehicleID]
		if !exists {
			continue
		}
		from := geo.Pt{Lon: old.Lon, Lat: old.Lat}
		to := geo.Pt{Lon: bus.Lon, Lat: bus.Lat}
		if geo.HaversineMeters(from, to) > 100 {
			driving++
		}
	}
	if driving < params.BusCount*6/10 {
		t.Fatalf("expected at least 60%% of buses to still drive after 20 minutes, got %d/%d", driving, params.BusCount)
	}
}

func TestIncidentCountAndRoadMarkers(t *testing.T) {
	routes := demoRoutes(t)
	params := model.ScenarioParams{
		BusCount:      12,
		RouteIDs:      []string{"route-1", "route-5", "route-12"},
		Events:        []string{"deviation", "accident", "congestion"},
		IncidentCount: 6,
		Seed:          42,
		DurationS:     1200,
	}
	_, events, err := Generate(routes, params)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(events) != 6 {
		t.Fatalf("expected 6 incidents, got %d", len(events))
	}
	visual := 0
	for _, event := range events {
		if event.Segment == nil {
			t.Fatalf("%s event has no route segment", event.Type)
		}
		if _, ok := event.Segment["segment_index"]; !ok {
			t.Fatalf("%s event segment has no segment_index: %v", event.Type, event.Segment)
		}
		if event.Type == "accident" || event.Type == "congestion" {
			visual++
			if !event.VisualOnly {
				t.Fatalf("%s must be visual-only", event.Type)
			}
		}
	}
	if visual != 4 {
		t.Fatalf("expected 4 visual road markers in the cycle, got %d", visual)
	}
}

func TestEachBusStartsAtFirstStop(t *testing.T) {
	routes := demoRoutes(t)
	points, _, err := Generate(pickRoutes(routes, 3), model.ScenarioParams{
		BusCount:  3,
		RouteIDs:  demoRouteIDs(routes, 3),
		Events:    []string{"deviation", "gps_loss", "outlier"},
		Seed:      6,
		DurationS: 600,
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	routeByID := make(map[string]model.Route, len(routes))
	for _, route := range routes {
		routeByID[route.ID] = route
	}
	firstPoint := make(map[string]model.Point)
	for _, point := range points {
		if _, exists := firstPoint[point.VehicleID]; !exists {
			firstPoint[point.VehicleID] = point
		}
	}
	for vehicleID, point := range firstPoint {
		route := routeByID[point.RouteID]
		if len(route.Stops) == 0 {
			continue
		}
		start := route.Stops[0]
		distance := geo.HaversineMeters(
			geo.Pt{Lon: point.Lon, Lat: point.Lat},
			geo.Pt{Lon: start.Lon, Lat: start.Lat},
		)
		if distance > 60 {
			t.Fatalf("%s first point is %.0f m from the first stop", vehicleID, distance)
		}
	}
}

// demoRouteIDs picks the first n demo routes with a meaningful number of stops.
// The data set changes with every OSM import, so tests must not hard-code ids.
func demoRouteIDs(routes []model.Route, n int) []string {
	// The demo runs on the routes with the most stops, so tests do the same:
	// long routes take a full two-hour scenario and match the rehearsal data.
	sorted := append([]model.Route(nil), routes...)
	sort.Slice(sorted, func(i, j int) bool { return len(sorted[i].Stops) > len(sorted[j].Stops) })
	ids := make([]string, 0, n)
	for _, r := range sorted {
		if len(ids) == n {
			break
		}
		ids = append(ids, r.ID)
	}
	return ids
}

func contains(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

func pickRoutes(routes []model.Route, n int) []model.Route {
	ids := demoRouteIDs(routes, n)
	picked := make([]model.Route, 0, n)
	for _, id := range ids {
		for _, r := range routes {
			if r.ID == id {
				picked = append(picked, r)
			}
		}
	}
	return picked
}
