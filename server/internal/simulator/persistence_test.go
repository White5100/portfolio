package simulator

import (
	"context"
	"testing"
	"time"

	"github.com/routeproof/server/internal/model"
	"github.com/routeproof/server/internal/testdb"
)

func TestStoreLoadsStateAfterRestart(t *testing.T) {
	pool := testdb.Open(t, "../../migrations/simulator")
	ctx := context.Background()
	store := NewStore(pool)

	ts := time.Now().UTC().Truncate(time.Second)
	scenario := model.Scenario{
		ID:     "scn_persist",
		Name:   "persistence",
		Params: model.ScenarioParams{BusCount: 1, DurationS: 60, Seed: 42},
		Seed:   42,
		Status: "generated",
		GroundTruth: []model.Event{{
			Type:        "deviation",
			VehicleID:   "bus-1",
			StartTS:     ts,
			EndTS:       ts.Add(time.Minute),
			DurationS:   60,
			Severity:    "critical",
			GroundTruth: true,
			Explanation: "test",
		}},
		CreatedAt: ts,
	}
	points := []model.Point{{
		VehicleID: "bus-1",
		RouteID:   "route-1",
		TS:        ts,
		Lat:       61.25,
		Lon:       73.38,
		SpeedKMH:  30,
		Course:    90,
		Outlier:   true,
	}}
	if err := store.Create(ctx, scenario, points); err != nil {
		t.Fatalf("create scenario: %v", err)
	}
	ok, err := store.SetStatus(ctx, scenario.ID, "running")
	if err != nil {
		t.Fatalf("set status: %v", err)
	}
	if !ok {
		t.Fatal("set status returned false")
	}

	reloaded := NewStore(pool)
	if err := reloaded.Load(ctx); err != nil {
		t.Fatalf("load store: %v", err)
	}

	got, ok := reloaded.Get(scenario.ID)
	if !ok {
		t.Fatal("scenario not loaded")
	}
	if got.Status != "running" {
		t.Fatalf("status = %q, want running", got.Status)
	}
	if len(got.GroundTruth) != 1 {
		t.Fatalf("ground truth = %d, want 1", len(got.GroundTruth))
	}

	loadedPoints := reloaded.Points(scenario.ID)
	if len(loadedPoints) != 1 {
		t.Fatalf("points = %d, want 1", len(loadedPoints))
	}
	if !loadedPoints[0].Outlier {
		t.Fatal("outlier flag was not persisted")
	}
	if loadedPoints[0].RouteID != "route-1" {
		t.Fatalf("route id = %q, want route-1", loadedPoints[0].RouteID)
	}

	state, ok := reloaded.State(scenario.ID, ts.Add(time.Second))
	if !ok {
		t.Fatal("state not found")
	}
	if len(state.Buses) != 1 {
		t.Fatalf("state buses = %d, want 1", len(state.Buses))
	}
}
