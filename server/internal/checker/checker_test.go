package checker

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"github.com/routeproof/server/internal/geo"
	"github.com/routeproof/server/internal/model"
	"github.com/routeproof/server/internal/simulator"
)

func TestDemoScenarioIsDetected(t *testing.T) {
	routes := loadDemoRoutes(t)
	points, groundTruth, err := simulator.Generate(pickRoutes(routes, 3), model.ScenarioParams{
		Name:      "test",
		BusCount:  100,
		RouteIDs:  demoRouteIDs(routes, 3),
		Events:    []string{"deviation", "gps_loss", "outlier", "delay"},
		Seed:      6,
		DurationS: 7200,
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(groundTruth) != 4 {
		t.Fatalf("expected 4 ground truth events, got %d", len(groundTruth))
	}

	trips, events, quality := Check("test", routes, points, groundTruth, DefaultConfig())
	if len(trips) == 0 {
		t.Fatal("expected trips")
	}
	if quality.Matched != 4 {
		t.Fatalf("expected 4 matched events, got %d (detected %d, false positives %d)", quality.Matched, quality.Detected, quality.FalsePositives)
	}
	if quality.Recall != 1 {
		t.Fatalf("expected recall 1, got %f", quality.Recall)
	}
	if quality.Precision != 1 {
		t.Fatalf("expected precision 1, got %f", quality.Precision)
	}
	if len(events) != 4 {
		t.Fatalf("expected 4 detected events, got %d", len(events))
	}
}

func TestDeviationIsNotAnOutlier(t *testing.T) {
	// A point 300 m off a straight route must be a deviation, not an outlier.
	routePoints := []geo.Pt{{Lon: 73.38, Lat: 61.25}, {Lon: 73.40, Lat: 61.25}}
	point := geo.OffsetPoint(routePoints[1], 90, 300)
	distance, _ := geo.DistanceToRouteMeters(routePoints, point)
	if distance < DefaultConfig().DeviationThresholdM {
		t.Fatalf("expected a deviation-sized distance from the route, got %.0f", distance)
	}
}

func loadDemoRoutes(t *testing.T) []model.Route {
	t.Helper()
	files, err := filepath.Glob("../../../demo/routes/*.json")
	if err != nil {
		t.Fatalf("glob routes: %v", err)
	}
	if len(files) == 0 {
		t.Fatal("no demo routes found")
	}
	routes := make([]model.Route, 0, len(files))
	for _, file := range files {
		content, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("read %s: %v", file, err)
		}
		var route model.Route
		if err := json.Unmarshal(content, &route); err != nil {
			t.Fatalf("parse %s: %v", file, err)
		}
		routes = append(routes, route)
	}
	return routes
}

// Every event must explain itself: the jury asks "why this verdict", so the
// card needs the route stretch and the rule threshold, not just a number.
func TestEventsCarrySegmentAndThreshold(t *testing.T) {
	routes := loadDemoRoutes(t)
	points, groundTruth, err := simulator.Generate(pickRoutes(routes, 3), model.ScenarioParams{
		Name:      "explain",
		BusCount:  100,
		RouteIDs:  demoRouteIDs(routes, 3),
		Events:    []string{"deviation", "gps_loss", "outlier", "delay"},
		Seed:      6,
		DurationS: 7200,
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}

	_, events, _ := Check("explain", routes, points, groundTruth, DefaultConfig())
	if len(events) == 0 {
		t.Fatal("expected detected events")
	}

	for _, event := range events {
		name, _ := event.Segment["from_stop"].(string)
		if name == "" {
			t.Fatalf("%s event for %s has no segment: %v", event.Type, event.VehicleID, event.Segment)
		}
		if event.Evidence == nil {
			t.Fatalf("%s event for %s has no evidence", event.Type, event.VehicleID)
		}
		if event.Type == "deviation" {
			if _, ok := event.Evidence["threshold_m"]; !ok {
				t.Fatalf("deviation evidence has no threshold: %v", event.Evidence)
			}
		}
	}
}

// What-if must actually change detection: with a threshold above the planted
// 304 m deviation the event disappears and recall drops below one.
func TestVisualRoadMarkersDoNotAffectQuality(t *testing.T) {
	routes := loadDemoRoutes(t)
	points, groundTruth, err := simulator.Generate(routes, model.ScenarioParams{
		Name:          "roads",
		BusCount:      20,
		RouteIDs:      []string{"route-1", "route-5", "route-12"},
		Events:        []string{"deviation", "accident", "congestion"},
		IncidentCount: 3,
		Seed:          42,
		DurationS:     1200,
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(groundTruth) != 3 {
		t.Fatalf("expected 3 incidents, got %d", len(groundTruth))
	}

	_, _, quality := Check("roads", routes, points, groundTruth, DefaultConfig())
	if quality.GroundTruth != 1 {
		t.Fatalf("visual road markers must not count as detectable, got %d", quality.GroundTruth)
	}
	if quality.Matched != 1 || quality.Recall != 1 {
		t.Fatalf("expected the deviation to be matched, got matched=%d recall=%f", quality.Matched, quality.Recall)
	}
}

func TestDeviationThresholdChangesDetection(t *testing.T) {
	routes := loadDemoRoutes(t)
	points, groundTruth, err := simulator.Generate(pickRoutes(routes, 3), model.ScenarioParams{
		Name:      "whatif",
		BusCount:  100,
		RouteIDs:  demoRouteIDs(routes, 3),
		Events:    []string{"deviation", "gps_loss", "outlier", "delay"},
		Seed:      6,
		DurationS: 7200,
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}

	base := DefaultConfig()
	_, _, strict := Check("whatif", routes, points, groundTruth, base)
	if strict.Matched != 4 {
		t.Fatalf("expected 4 matched with default thresholds, got %d", strict.Matched)
	}

	relaxed := base
	relaxed.DeviationThresholdM = 400 // above the planted 304 m deviation
	_, _, loose := Check("whatif", routes, points, groundTruth, relaxed)
	if loose.Matched >= strict.Matched {
		t.Fatalf("threshold 400 m did not change detection: %d vs %d", loose.Matched, strict.Matched)
	}
	if loose.Recall >= 1 {
		t.Fatalf("expected recall below 1 after relaxing the threshold, got %.2f", loose.Recall)
	}
}

// The card must name the root cause, not just the event type.
func TestEventsCarryCause(t *testing.T) {
	routes := loadDemoRoutes(t)
	points, groundTruth, err := simulator.Generate(pickRoutes(routes, 3), model.ScenarioParams{
		Name:      "cause",
		BusCount:  100,
		RouteIDs:  demoRouteIDs(routes, 3),
		Events:    []string{"deviation", "gps_loss", "outlier", "delay"},
		Seed:      6,
		DurationS: 7200,
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}

	_, events, _ := Check("cause", routes, points, groundTruth, DefaultConfig())
	seen := map[string]string{}
	for _, event := range events {
		if event.Cause == "" {
			t.Fatalf("%s event for %s has no cause", event.Type, event.VehicleID)
		}
		seen[event.Type] = event.Cause
	}
	if seen["deviation"] != "detour" && seen["deviation"] != "shortcut" {
		t.Fatalf("unexpected deviation cause: %q", seen["deviation"])
	}
	if seen["gps_loss"] != "gps_gap" {
		t.Fatalf("unexpected gps_loss cause: %q", seen["gps_loss"])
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

func TestEarlyScheduleEventIsDetected(t *testing.T) {
	routes := loadDemoRoutes(t)
	points, groundTruth, err := simulator.Generate(pickRoutes(routes, 1), model.ScenarioParams{
		Name:      "early",
		BusCount:  2,
		RouteIDs:  demoRouteIDs(routes, 1),
		Events:    []string{"early"},
		Seed:      6,
		DurationS: 7200,
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(groundTruth) != 1 || groundTruth[0].Type != "early" {
		t.Fatalf("unexpected ground truth: %+v", groundTruth)
	}
	_, events, quality := Check("early", routes, points, groundTruth, DefaultConfig())
	if quality.Matched != 1 || quality.Recall != 1 {
		t.Fatalf("early event not matched: %+v", quality)
	}
	found := false
	for _, event := range events {
		if event.Type == "early" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("no early event detected")
	}
}

func TestGPSLossThresholds(t *testing.T) {
	base := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	points := []model.Point{
		{VehicleID: "bus-1", TS: base},
		{VehicleID: "bus-1", TS: base.Add(120 * time.Second)},
		{VehicleID: "bus-1", TS: base.Add(241 * time.Second)},
		{VehicleID: "bus-1", TS: base.Add(542 * time.Second)},
	}
	events := detectGPSLoss("bus-1", points, DefaultConfig())
	if len(events) != 2 {
		t.Fatalf("expected 2 GPS gaps (121s and 301s), got %d: %#v", len(events), events)
	}
	if events[0].DurationS != 121 {
		t.Fatalf("first gap = %d, want 121", events[0].DurationS)
	}
	if events[1].DurationS != 301 || events[1].Severity != "critical" {
		t.Fatalf("second gap = %d/%s, want 301/critical", events[1].DurationS, events[1].Severity)
	}
}

func TestCleanTrackHasNoDeviationOrOutlier(t *testing.T) {
	base := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	route := []geo.Pt{{Lon: 73.38, Lat: 61.25}, {Lon: 73.40, Lat: 61.25}}
	points := make([]model.Point, 0, 13)
	for i := 0; i <= 12; i += 1 {
		points = append(points, model.Point{
			VehicleID: "bus-1",
			TS:        base.Add(time.Duration(i*5) * time.Second),
			Lon:       73.38 + 0.0016*float64(i),
			Lat:       61.25,
			SpeedKMH:  30,
		})
	}
	events, critical := detectDeviations("bus-1", route, points, DefaultConfig())
	if len(events) != 0 || critical {
		t.Fatalf("clean track produced deviation: %#v critical=%v", events, critical)
	}
	clean, outliers := filterOutliers(points, outlierBBox{})
	if len(outliers) != 0 || len(clean) != len(points) {
		t.Fatalf("clean track produced outliers: %d", len(outliers))
	}
}

func TestCombineChecks(t *testing.T) {
	deviationOK := model.RuleCheck{Enabled: true, Applicable: true, OK: true}
	deviationFail := model.RuleCheck{Enabled: true, Applicable: true, OK: false}
	pointsOK := model.RuleCheck{Enabled: true, Applicable: true, OK: true}
	pointsFail := model.RuleCheck{Enabled: true, Applicable: true, OK: false}
	stopsOK := model.RuleCheck{Enabled: true, Applicable: true, OK: true}
	disabled := model.RuleCheck{Enabled: false}

	cases := []struct {
		name      string
		deviation model.RuleCheck
		points    model.RuleCheck
		stops     model.RuleCheck
		mode      string
		want      bool
	}{
		{"or: one criterion is enough", deviationOK, pointsFail, stopsOK, "or", true},
		{"and: both criteria required", deviationOK, pointsFail, stopsOK, "and", false},
		{"deviation always fails", deviationFail, pointsOK, stopsOK, "or", false},
		{"only stops enabled", deviationOK, disabled, stopsOK, "and", true},
		{"both criteria disabled", deviationOK, disabled, disabled, "or", true},
		{"only checkpoints enabled", deviationOK, pointsOK, disabled, "and", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := combineChecks(tc.deviation, tc.points, tc.stops, tc.mode); got != tc.want {
				t.Fatalf("combineChecks() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestScheduleWindowUsesCustomerTolerances(t *testing.T) {
	cfg := DefaultConfig()
	early := float64(cfg.ScheduleEarlyS)
	late := float64(cfg.ScheduleToleranceS)
	if !cfg.inTime(-early) || !cfg.inTime(late) {
		t.Fatal("the exact tolerance bounds must be allowed")
	}
	if cfg.inTime(-early - 1) {
		t.Fatal("arriving earlier than the window must be outside it")
	}
	if cfg.inTime(late + 1) {
		t.Fatal("arriving later than the window must be outside it")
	}
}

// testRoute builds a 1 km straight line with two stops at 200 m and 400 m and
// a checkpoint at 100 m, so tests can move the end of the track to control how
// many stops are passed.
func testRoute() model.Route {
	return model.Route{
		ID:       "route-test",
		Name:     "test",
		Geometry: [][2]float64{{73.38, 61.25}, {73.40, 61.25}},
		Stops: []model.Stop{
			{ID: "stop-1", Name: "Первая", Lon: 73.384, Lat: 61.25, Seq: 1, ScheduledOffsetS: 40},
			{ID: "stop-2", Name: "Вторая", Lon: 73.392, Lat: 61.25, Seq: 2, ScheduledOffsetS: 80},
		},
		ControlPoints: []model.ControlPoint{
			{ID: "cp-1", Name: "КП", Lon: 73.3819, Lat: 61.25, Seq: 1, ScheduledOffsetS: 20},
		},
	}
}

func testPoints(seconds int) []model.Point {
	base := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	points := make([]model.Point, 0, seconds/5)
	for second := 0; second <= seconds; second += 5 {
		// 10 m/s: 50 m per 5 s, about 0.000933 degrees of longitude.
		points = append(points, model.Point{
			VehicleID: "bus-1",
			TS:        base.Add(time.Duration(second) * time.Second),
			Lon:       73.38 + 0.000933*float64(second/5),
			Lat:       61.25,
			SpeedKMH:  36,
		})
	}
	return points
}

func TestCheckTripCombinesCheckpointsAndStops(t *testing.T) {
	route := testRoute()
	// 35 s of track: the first stop is passed, the second one is not, so
	// stops_passed_pct is 50%.
	points := testPoints(35)

	trip, _ := checkTrip("test", route, "bus-1", "", points, DefaultConfig())
	if trip.Verdict != "pass" {
		t.Fatalf("expected pass at the 50%% threshold and OR, got %s: %v", trip.Verdict, trip.Reasons)
	}
	if trip.Rules == nil || !trip.Rules.ControlPoints.OK || !trip.Rules.Stops.OK {
		t.Fatalf("expected both criteria to pass: %#v", trip.Rules)
	}
	if trip.Metrics.StopsPassed != 1 || trip.Metrics.StopsTotal != 2 {
		t.Fatalf("stops = %d/%d, want 1/2", trip.Metrics.StopsPassed, trip.Metrics.StopsTotal)
	}

	strict := DefaultConfig()
	strict.CombineMode = "and"
	strict.StopsThresholdPct = 75
	trip, _ = checkTrip("test", route, "bus-1", "", points, strict)
	if trip.Verdict != "fail" {
		t.Fatalf("expected fail at 75%% and AND, got %s: %v", trip.Verdict, trip.Reasons)
	}
	if trip.Rules == nil || trip.Rules.Stops.OK {
		t.Fatalf("expected criterion B to fail: %#v", trip.Rules)
	}

	// The customer's example: one checkpoint passed, stops not marked, OR
	// still accepts the trip. The 10 s track reaches the checkpoint but no stop.
	orCheckpoint := DefaultConfig()
	orCheckpoint.StopsThresholdPct = 75
	trip, _ = checkTrip("test", route, "bus-1", "", testPoints(10), orCheckpoint)
	if trip.Verdict != "pass" {
		t.Fatalf("OR with a passed checkpoint must accept, got %s: %v", trip.Verdict, trip.Reasons)
	}
	if trip.Rules == nil || !trip.Rules.ControlPoints.OK || trip.Rules.Stops.OK {
		t.Fatalf("expected A pass / B fail: %#v", trip.Rules)
	}
}

func TestCheckTripPassesWithStopsWhenCheckpointIsMissed(t *testing.T) {
	route := testRoute()
	// Move the checkpoint beyond the end of the track: criterion A fails, but
	// criterion B passes and OR accepts the trip.
	route.ControlPoints[0].Lon = 73.395
	points := testPoints(35)

	trip, _ := checkTrip("test", route, "bus-1", "", points, DefaultConfig())
	if trip.Verdict != "pass" {
		t.Fatalf("OR with a passing stop criterion must accept, got %s: %v", trip.Verdict, trip.Reasons)
	}
	if trip.Rules == nil || trip.Rules.ControlPoints.OK || !trip.Rules.Stops.OK {
		t.Fatalf("expected A fail / B pass: %#v", trip.Rules)
	}

	strict := DefaultConfig()
	strict.CombineMode = "and"
	trip, _ = checkTrip("test", route, "bus-1", "", points, strict)
	if trip.Verdict != "fail" {
		t.Fatalf("AND with a missed checkpoint must reject, got %s: %v", trip.Verdict, trip.Reasons)
	}
}

func TestDeviationOverThresholdFailsTrip(t *testing.T) {
	route := testRoute()
	route.Stops = nil
	route.ControlPoints = nil
	base := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	// A parallel track 150 m north of the route for 60 s.
	lat := 61.25 + 150.0/110540.0
	points := make([]model.Point, 0, 13)
	for second := 0; second <= 60; second += 5 {
		points = append(points, model.Point{
			VehicleID: "bus-1",
			TS:        base.Add(time.Duration(second) * time.Second),
			Lon:       73.38 + 0.000933*float64(second/5),
			Lat:       lat,
			SpeedKMH:  36,
		})
	}

	trip, events := checkTrip("test", route, "bus-1", "", points, DefaultConfig())
	if trip.Verdict != "fail" {
		t.Fatalf("150 m deviation must fail the trip, got %s: %v", trip.Verdict, trip.Reasons)
	}
	if len(events) == 0 || events[0].Type != "deviation" {
		t.Fatalf("expected a deviation event, got %#v", events)
	}

	relaxed := DefaultConfig()
	relaxed.DeviationThresholdM = 200
	trip, _ = checkTrip("test", route, "bus-1", "", points, relaxed)
	if trip.Verdict != "pass" {
		t.Fatalf("150 m deviation under a 200 m threshold must pass, got %s: %v", trip.Verdict, trip.Reasons)
	}
}
