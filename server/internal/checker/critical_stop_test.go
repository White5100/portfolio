package checker

import (
	"testing"
	"time"

	"github.com/routeproof/server/internal/model"
)

func stationary(lat, lon float64, seconds int) []model.Point {
	start := time.Date(2026, 11, 24, 9, 0, 0, 0, time.UTC)
	points := make([]model.Point, 0, seconds/10+1)
	for second := 0; second <= seconds; second += 10 {
		points = append(points, model.Point{
			VehicleID: "bus-1",
			TS:        start.Add(time.Duration(second) * time.Second),
			Lat:       lat,
			Lon:       lon,
			SpeedKMH:  0,
		})
	}
	return points
}

func TestCriticalStopDetectedAwayFromStop(t *testing.T) {
	stops := []model.Stop{{ID: "s1", Name: "Остановка", Lat: 61.0, Lon: 73.0, Seq: 1}}
	events := detectCriticalStops("bus-1", stops, stationary(61.01, 73.0, 720), DefaultConfig())
	if len(events) != 1 || events[0].Type != "critical_stop" || events[0].DurationS < 600 {
		t.Fatalf("expected critical stop, got %+v", events)
	}
}

func TestCriticalStopIgnoredAtStop(t *testing.T) {
	stops := []model.Stop{{ID: "s1", Name: "Остановка", Lat: 61.0, Lon: 73.0, Seq: 1}}
	if events := detectCriticalStops("bus-1", stops, stationary(61.0001, 73.0001, 720), DefaultConfig()); len(events) != 0 {
		t.Fatalf("standing at a stop must not be critical, got %+v", events)
	}
}

func TestCriticalStopIgnoredWhenMoving(t *testing.T) {
	stops := []model.Stop{{ID: "s1", Name: "Остановка", Lat: 61.0, Lon: 73.0, Seq: 1}}
	points := stationary(61.02, 73.0, 720)
	for index := range points {
		points[index].SpeedKMH = 30
		points[index].Lon = 73.0 + float64(index)*0.0001
	}
	if events := detectCriticalStops("bus-1", stops, points, DefaultConfig()); len(events) != 0 {
		t.Fatalf("moving vehicle must not be critical, got %+v", events)
	}
}

func TestCriticalStopRespectsThreshold(t *testing.T) {
	stops := []model.Stop{{ID: "s1", Name: "Остановка", Lat: 61.0, Lon: 73.0, Seq: 1}}
	if events := detectCriticalStops("bus-1", stops, stationary(61.01, 73.0, 500), DefaultConfig()); len(events) != 0 {
		t.Fatalf("500s must be below 600s, got %+v", events)
	}
}
