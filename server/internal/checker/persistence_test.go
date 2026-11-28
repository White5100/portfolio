package checker

import (
	"context"
	"testing"
	"time"

	"github.com/routeproof/server/internal/model"
	"github.com/routeproof/server/internal/testdb"
)

func TestStoreLoadsTripsEventsAndQualityAfterRestart(t *testing.T) {
	pool := testdb.Open(t, "../../migrations/checker")
	ctx := context.Background()
	store := NewStore(pool)

	ts := time.Now().UTC().Truncate(time.Second)
	scenarioID := "scn_persist"
	trip := model.Trip{
		ID:             "trip_scn_persist_bus-1",
		ScenarioID:     scenarioID,
		RouteID:        "route-1",
		VehicleID:      "bus-1",
		ScheduledStart: ts,
		ActualStart:    ts,
		ActualEnd:      ts.Add(time.Hour),
		Verdict:        "fail",
		Reasons:        []string{"test reason"},
		Metrics:        model.TripMetrics{StopsPassedPct: 80, AvgDelayS: 120, EventsCount: 1, OnTimePct: 75},
	}
	event := model.Event{
		Type:         "deviation",
		VehicleID:    "bus-1",
		StartTS:      ts.Add(10 * time.Minute),
		EndTS:        ts.Add(11 * time.Minute),
		DurationS:    60,
		MaxDistanceM: 300,
		Severity:     "critical",
		Detected:     true,
		Explanation:  "test deviation",
		Evidence:     map[string]any{"source": "test"},
	}
	quality := model.Quality{
		ScenarioID:     scenarioID,
		Precision:      1,
		Recall:         1,
		F1:             1,
		Matched:        1,
		GroundTruth:    1,
		Detected:       1,
		FalsePositives: 0,
	}

	if err := store.Save(ctx, scenarioID, []model.Trip{trip}, []model.Event{event}, quality); err != nil {
		t.Fatalf("save: %v", err)
	}

	reloaded := NewStore(pool)
	if err := reloaded.Load(ctx); err != nil {
		t.Fatalf("load store: %v", err)
	}

	got, ok := reloaded.Get(trip.ID)
	if !ok {
		t.Fatal("trip not loaded")
	}
	if got.Verdict != "fail" {
		t.Fatalf("verdict = %q, want fail", got.Verdict)
	}
	if len(got.Reasons) != 1 || got.Reasons[0] != "test reason" {
		t.Fatalf("reasons = %#v", got.Reasons)
	}
	if got.Metrics.StopsPassedPct != 80 {
		t.Fatalf("stops passed = %v, want 80", got.Metrics.StopsPassedPct)
	}
	if len(got.Events) != 1 {
		t.Fatalf("trip events = %d, want 1", len(got.Events))
	}

	events, ok := reloaded.Events(trip.ID)
	if !ok {
		t.Fatal("events not found")
	}
	if len(events) != 1 || events[0].VehicleID != "bus-1" {
		t.Fatalf("events = %#v", events)
	}

	loadedQuality, ok := reloaded.Quality(scenarioID)
	if !ok {
		t.Fatal("quality not loaded")
	}
	if loadedQuality.GroundTruth != 1 || loadedQuality.Detected != 1 {
		t.Fatalf("quality counts = %#v", loadedQuality)
	}
}
