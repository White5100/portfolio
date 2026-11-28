package geo

import (
	"math"
	"testing"
)

func TestHaversineMeters(t *testing.T) {
	a := Pt{Lon: 73.39, Lat: 61.25}
	b := Pt{Lon: 73.39, Lat: 61.26}
	distance := HaversineMeters(a, b)
	// 0.01 degrees of latitude is about 1111 meters.
	if distance < 1100 || distance > 1120 {
		t.Fatalf("unexpected distance: %f", distance)
	}
}

func TestDistancePointToSegment(t *testing.T) {
	a := Pt{Lon: 73.39, Lat: 61.25}
	b := Pt{Lon: 73.40, Lat: 61.25}
	onSegment := Pt{Lon: 73.395, Lat: 61.25}
	if distance := DistancePointToSegmentMeters(onSegment, a, b); distance > 1 {
		t.Fatalf("expected point on segment, got %f", distance)
	}
	offSegment := OffsetPoint(onSegment, 0, 100)
	if distance := DistancePointToSegmentMeters(offSegment, a, b); math.Abs(distance-100) > 5 {
		t.Fatalf("expected ~100m, got %f", distance)
	}
}

func TestPointAtDistance(t *testing.T) {
	route := []Pt{
		{Lon: 73.39, Lat: 61.25},
		{Lon: 73.40, Lat: 61.25},
	}
	total := RouteLengthMeters(route)
	point, course, err := PointAtDistance(route, total/2)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(point.Lon-73.395) > 0.0001 || math.Abs(point.Lat-61.25) > 0.0001 {
		t.Fatalf("unexpected midpoint: %+v", point)
	}
	if course < 80 || course > 100 {
		t.Fatalf("unexpected course: %f", course)
	}
}

func TestBBox(t *testing.T) {
	route := []Pt{
		{Lon: 73.39, Lat: 61.25},
		{Lon: 73.42, Lat: 61.27},
		{Lon: 73.40, Lat: 61.26},
	}
	minLon, minLat, maxLon, maxLat := BBox(route)
	if minLon != 73.39 || minLat != 61.25 || maxLon != 73.42 || maxLat != 61.27 {
		t.Fatalf("unexpected bbox: %f %f %f %f", minLon, minLat, maxLon, maxLat)
	}
}

func TestProjectorProjectsAlongAndLateral(t *testing.T) {
	route := []Pt{{Lon: 73.38, Lat: 61.25}, {Lon: 73.40, Lat: 61.25}}
	projector := NewProjector(route)
	total := projector.Total()
	along, lateral := projector.Project(Pt{Lon: 73.39, Lat: 61.25})
	if math.Abs(along-total/2) > 5 || lateral > 1 {
		t.Fatalf("midpoint: along=%.1f total=%.1f lateral=%.1f", along, total, lateral)
	}
	_, lateral = projector.Project(OffsetPoint(Pt{Lon: 73.39, Lat: 61.25}, 0, 100))
	if math.Abs(lateral-100) > 5 {
		t.Fatalf("expected ~100 m lateral, got %.1f", lateral)
	}
}

// Ordered stops on a hairpin must resolve to the first pass, not to the
// return leg that runs 100 m away in the opposite direction.
func TestProjectorPrefersFirstPassOnHairpin(t *testing.T) {
	route := []Pt{
		{Lon: 73.38, Lat: 61.25},
		{Lon: 73.40, Lat: 61.25},
		{Lon: 73.40, Lat: 61.251},
		{Lon: 73.38, Lat: 61.251},
	}
	projector := NewProjector(route)
	stop := Pt{Lon: 73.39, Lat: 61.2502}
	first, ok := projector.AlongFirstWithin(stop, 0, 200)
	if !ok {
		t.Fatal("first pass not found")
	}
	second, ok := projector.AlongFirstWithin(stop, first+100, 200)
	if !ok {
		t.Fatal("return pass not found")
	}
	if second <= first {
		t.Fatalf("return pass %.0f must be after the first pass %.0f", second, first)
	}
	if second < projector.Total()/2 {
		t.Fatalf("return pass %.0f looks like the outbound leg", second)
	}
}
