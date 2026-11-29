package geo

import "testing"

func TestParseLineStringWKT(t *testing.T) {
	points, err := ParseLineString("LINESTRING (68.99043 60.9982823, 68.990688 60.998291, 69.011364 61.004543)")
	if err != nil {
		t.Fatal(err)
	}
	if len(points) != 3 {
		t.Fatalf("points = %d, want 3", len(points))
	}
	if points[0].Lon != 68.99043 || points[0].Lat != 60.9982823 {
		t.Fatalf("unexpected first point: %+v", points[0])
	}
	if points[2].Lon != 69.011364 || points[2].Lat != 61.004543 {
		t.Fatalf("unexpected last point: %+v", points[2])
	}
}

func TestParseLineStringGeoJSON(t *testing.T) {
	raw := `{"type":"LineString","coordinates":[[73.38,61.25],[73.40,61.26]]}`
	points, err := ParseLineString(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(points) != 2 || points[1].Lon != 73.40 || points[1].Lat != 61.26 {
		t.Fatalf("unexpected points: %+v", points)
	}
}

func TestParseLineStringFeature(t *testing.T) {
	raw := `{"type":"Feature","geometry":{"type":"LineString","coordinates":[[73.38,61.25],[73.39,61.25]]}}`
	points, err := ParseLineString(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(points) != 2 {
		t.Fatalf("points = %d, want 2", len(points))
	}
}

func TestParseLineStringArray(t *testing.T) {
	points, err := ParseLineString(`[[73.38,61.25],[73.39,61.25]]`)
	if err != nil {
		t.Fatal(err)
	}
	if len(points) != 2 {
		t.Fatalf("points = %d, want 2", len(points))
	}
}

func TestParseLineStringRejectsBadInput(t *testing.T) {
	for _, raw := range []string{
		"",
		"LINESTRING (73.38 61.25)",
		"LINESTRING (200 61.25, 73.39 61.25)",
		`{"type":"Point","coordinates":[73.38,61.25]}`,
		"POINT (73.38 61.25)",
	} {
		if _, err := ParseLineString(raw); err == nil {
			t.Fatalf("expected an error for %q", raw)
		}
	}
}
