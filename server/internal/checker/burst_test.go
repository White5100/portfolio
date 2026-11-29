package checker

import (
	"testing"
	"time"

	"github.com/routeproof/server/internal/geo"
	"github.com/routeproof/server/internal/model"
)

func TestOutlierBurstIsFiltered(t *testing.T) {
	route := []geo.Pt{{Lon: 73.38, Lat: 61.25}, {Lon: 73.40, Lat: 61.25}}
	base := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	points := make([]model.Point, 0, 15)
	add := func(second int, lat float64) {
		points = append(points, model.Point{
			VehicleID: "bus-1",
			TS:        base.Add(time.Duration(second) * time.Second),
			Lon:       73.38 + 0.000933*float64(second/5),
			Lat:       lat,
			SpeedKMH:  36,
		})
	}
	for i := 0; i < 5; i++ {
		add(i*5, 61.25)
	}
	for i := 5; i < 10; i++ {
		add(i*5, 61.45) // ~22 km north, a teleport burst
	}
	for i := 10; i < 15; i++ {
		add(i*5, 61.25)
	}

	clean, outliers := filterOutliers(points, bboxForRoute(route, 0.1))
	if len(outliers) != 5 {
		t.Fatalf("outliers = %d, want 5", len(outliers))
	}
	for _, point := range clean {
		if point.Lat > 61.3 {
			t.Fatalf("far point survived filtering: %+v", point)
		}
	}
	events, _ := detectDeviations("bus-1", route, clean, DefaultConfig())
	if len(events) != 0 {
		t.Fatalf("outlier burst became a deviation: %#v", events)
	}
}

func TestSparseTrackInterpolatesStop(t *testing.T) {
	route := []geo.Pt{{Lon: 73.38, Lat: 61.25}, {Lon: 73.40, Lat: 61.25}}
	projector := geo.NewProjector(route)
	total := projector.Total()
	base := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	points := []model.Point{
		{VehicleID: "bus-1", TS: base, Lon: 73.38, Lat: 61.25},
		{VehicleID: "bus-1", TS: base.Add(45 * time.Second), Lon: 73.40, Lat: 61.25},
	}
	projections := projectTrack(projector, points, route, false)
	actual, _, _, found := firstPassByProgress(points, projections, total*0.3, 0, 200, 0)
	if !found {
		t.Fatal("a 45 s step over the stop must still count")
	}
	if !actual.After(base) || !actual.Before(base.Add(45*time.Second)) {
		t.Fatalf("interpolated time %s is outside the step", actual)
	}
}
