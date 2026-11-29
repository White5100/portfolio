package geo

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// ParseLineString accepts the geometry formats the customer sends:
//   - WKT:      LINESTRING (lon lat, lon lat, ...)
//   - GeoJSON:  {"type":"LineString","coordinates":[[lon,lat],...]}
//   - a bare array of [lon,lat] pairs
//
// Coordinates are always lon,lat (WGS84), matching the rest of the service.
func ParseLineString(raw string) ([]Pt, error) {
	raw = strings.TrimSpace(strings.TrimPrefix(raw, "\ufeff"))
	if raw == "" {
		return nil, fmt.Errorf("empty geometry")
	}
	switch raw[0] {
	case '{':
		return parseGeoJSON(raw)
	case '[':
		return parseCoordinateArray(raw)
	}
	upper := strings.ToUpper(raw)
	if strings.HasPrefix(upper, "LINESTRING") {
		return parseWKT(raw)
	}
	return nil, fmt.Errorf("unsupported geometry format")
}

func parseWKT(raw string) ([]Pt, error) {
	start := strings.Index(raw, "(")
	end := strings.LastIndex(raw, ")")
	if start < 0 || end <= start {
		return nil, fmt.Errorf("invalid WKT LINESTRING")
	}
	body := raw[start+1 : end]
	parts := strings.Split(body, ",")
	points := make([]Pt, 0, len(parts))
	for _, part := range parts {
		fields := strings.Fields(part)
		if len(fields) < 2 {
			return nil, fmt.Errorf("invalid WKT point %q", part)
		}
		lon, err := strconv.ParseFloat(fields[0], 64)
		if err != nil {
			return nil, fmt.Errorf("invalid WKT longitude %q: %w", fields[0], err)
		}
		lat, err := strconv.ParseFloat(fields[1], 64)
		if err != nil {
			return nil, fmt.Errorf("invalid WKT latitude %q: %w", fields[1], err)
		}
		points = append(points, Pt{Lon: lon, Lat: lat})
	}
	return validateLine(points)
}

func parseCoordinateArray(raw string) ([]Pt, error) {
	var pairs [][]float64
	if err := json.Unmarshal([]byte(raw), &pairs); err != nil {
		return nil, fmt.Errorf("invalid coordinate array: %w", err)
	}
	points := make([]Pt, 0, len(pairs))
	for i, pair := range pairs {
		if len(pair) < 2 {
			return nil, fmt.Errorf("coordinate %d has fewer than two values", i)
		}
		points = append(points, Pt{Lon: pair[0], Lat: pair[1]})
	}
	return validateLine(points)
}

func parseGeoJSON(raw string) ([]Pt, error) {
	var object struct {
		Type        string `json:"type"`
		Coordinates [][]float64
		Geometry    *struct {
			Type        string `json:"type"`
			Coordinates [][]float64
		} `json:"geometry"`
		Features []struct {
			Geometry struct {
				Type        string `json:"type"`
				Coordinates [][]float64
			} `json:"geometry"`
		} `json:"features"`
	}
	if err := json.Unmarshal([]byte(raw), &object); err != nil {
		return nil, fmt.Errorf("invalid GeoJSON: %w", err)
	}
	var coordinates [][]float64
	switch {
	case strings.EqualFold(object.Type, "LineString"):
		coordinates = object.Coordinates
	case object.Geometry != nil && strings.EqualFold(object.Geometry.Type, "LineString"):
		coordinates = object.Geometry.Coordinates
	case strings.EqualFold(object.Type, "Feature") && object.Geometry != nil:
		coordinates = object.Geometry.Coordinates
	case strings.EqualFold(object.Type, "FeatureCollection"):
		for _, feature := range object.Features {
			if strings.EqualFold(feature.Geometry.Type, "LineString") {
				coordinates = feature.Geometry.Coordinates
				break
			}
		}
	}
	if len(coordinates) == 0 {
		return nil, fmt.Errorf("GeoJSON has no LineString")
	}
	points := make([]Pt, 0, len(coordinates))
	for i, pair := range coordinates {
		if len(pair) < 2 {
			return nil, fmt.Errorf("coordinate %d has fewer than two values", i)
		}
		points = append(points, Pt{Lon: pair[0], Lat: pair[1]})
	}
	return validateLine(points)
}

func validateLine(points []Pt) ([]Pt, error) {
	if len(points) < 2 {
		return nil, fmt.Errorf("geometry needs at least two points")
	}
	for i, point := range points {
		if point.Lon < -180 || point.Lon > 180 || point.Lat < -90 || point.Lat > 90 {
			return nil, fmt.Errorf("point %d is outside WGS84: lon=%f lat=%f", i, point.Lon, point.Lat)
		}
	}
	return points, nil
}
