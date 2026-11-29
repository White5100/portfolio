package routes

import (
	"encoding/json"
	"testing"
)

func TestBuildRouteFromWKT(t *testing.T) {
	body := []byte(`{
		"id":"case-2-forward",
		"name":"Маршрут №2, прямое",
		"direction":"forward",
		"geometry":"LINESTRING (73.3800 61.2500, 73.3900 61.2500, 73.4000 61.2500)",
		"stops":[
			{"id":"s1","name":"Первая","lon":73.3810,"lat":61.2501,"seq":1,"scheduled_offset_s":0},
			{"id":"s2","name":"Вторая","lon":73.3950,"lat":61.2499,"seq":2,"scheduled_offset_s":240}
		],
		"control_points":[{"id":"cp1","name":"КП","lon":73.3900,"lat":61.2500,"seq":1,"scheduled_offset_s":120}]
	}`)
	var request routeImportRequest
	if err := json.Unmarshal(body, &request); err != nil {
		t.Fatal(err)
	}
	route, err := buildRoute(request)
	if err != nil {
		t.Fatal(err)
	}
	if len(route.Geometry) != 3 || route.Direction != "forward" || len(route.Stops) != 2 || len(route.ControlPoints) != 1 {
		t.Fatalf("unexpected route: %+v", route)
	}
}

func TestBuildRouteAcceptsGeoJSON(t *testing.T) {
	body := []byte(`{"id":"geo","geometry":{"type":"LineString","coordinates":[[73.38,61.25],[73.40,61.25]]}}`)
	var request routeImportRequest
	if err := json.Unmarshal(body, &request); err != nil {
		t.Fatal(err)
	}
	route, err := buildRoute(request)
	if err != nil {
		t.Fatal(err)
	}
	if len(route.Geometry) != 2 {
		t.Fatalf("geometry points = %d, want 2", len(route.Geometry))
	}
}

func TestBuildRouteRejectsSwappedCoordinates(t *testing.T) {
	body := []byte(`{"id":"bad","geometry":"LINESTRING (73.38 61.25, 73.40 61.25)","stops":[{"id":"s1","lon":61.25,"lat":73.38}]}`)
	var request routeImportRequest
	if err := json.Unmarshal(body, &request); err != nil {
		t.Fatal(err)
	}
	if _, err := buildRoute(request); err == nil {
		t.Fatal("a stop with latitude 73.38 must be rejected")
	}
}

func TestBuildRouteRejectsDuplicateStops(t *testing.T) {
	body := []byte(`{"id":"dup","geometry":"LINESTRING (73.38 61.25, 73.40 61.25)","stops":[
		{"id":"s1","lon":73.38,"lat":61.25},
		{"id":"s1","lon":73.39,"lat":61.25}
	]}`)
	var request routeImportRequest
	if err := json.Unmarshal(body, &request); err != nil {
		t.Fatal(err)
	}
	if _, err := buildRoute(request); err == nil {
		t.Fatal("duplicate stop ids must be rejected")
	}
}
