package checker

import (
	"context"
	"testing"

	"github.com/routeproof/server/internal/model"
)

func TestHotspotsAggregateBySegment(t *testing.T) {
	store := NewStore(nil)
	segment := map[string]any{
		"from_seq":  float64(1),
		"to_seq":    float64(2),
		"from_stop": "А",
		"to_stop":   "Б",
	}
	trips := []model.Trip{{ID: "trip_s1_bus-1", ScenarioID: "s1", RouteID: "r1", VehicleID: "bus-1"}}
	events := []model.Event{
		{Type: "deviation", VehicleID: "bus-1", Severity: "critical", Segment: segment},
		{Type: "delay", VehicleID: "bus-1", Severity: "warning", Segment: segment},
	}
	if err := store.Save(context.Background(), "s1", trips, events, model.Quality{}); err != nil {
		t.Fatalf("save: %v", err)
	}

	spots := store.Hotspots("s1")
	if len(spots) != 1 {
		t.Fatalf("expected one hotspot, got %d", len(spots))
	}
	if spots[0].Count != 2 || spots[0].Critical != 1 {
		t.Fatalf("unexpected aggregation: %+v", spots[0])
	}
	if spots[0].FromStop != "А" || spots[0].ToStop != "Б" {
		t.Fatalf("unexpected segment names: %+v", spots[0])
	}
	if len(spots[0].Types) != 2 {
		t.Fatalf("expected two event types, got %v", spots[0].Types)
	}
}
