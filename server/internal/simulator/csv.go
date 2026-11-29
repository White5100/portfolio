package simulator

import (
	"encoding/csv"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/routeproof/server/internal/model"
)

// ParseTelemetryCSV accepts both the customer's export
// (DeviceCode, Longitude, Latitude, Speed, Course, DeviceTime) and the
// published point format (vehicle_id, timestamp, latitude, longitude,
// speed_kmh, course). Header names are matched case-insensitively, so the
// column order does not matter.
//
// Timestamps without a timezone are interpreted in the given offset. The case
// files are Khanty-Mansiysk local time, +05:00.
func ParseTelemetryCSV(text, defaultVehicle string, tzOffsetMin int) ([]model.Point, error) {
	text = strings.TrimPrefix(text, "\ufeff")
	reader := csv.NewReader(strings.NewReader(text))
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true
	reader.LazyQuotes = true
	if firstLine, _, _ := strings.Cut(text, "\n"); strings.Count(firstLine, ";") > strings.Count(firstLine, ",") {
		reader.Comma = ';'
	}

	rows, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("read csv: %w", err)
	}
	if len(rows) < 2 {
		return nil, fmt.Errorf("csv needs a header and at least two points")
	}

	location := time.FixedZone("", tzOffsetMin*60)
	columns := mapColumns(rows[0])
	dataRows := rows[1:]
	lineOffset := 2
	if columns.lat < 0 || columns.lon < 0 || columns.ts < 0 {
		// Headerless fallback for the old "time, lat, lon" exports.
		if len(rows[0]) >= 3 {
			if _, err := parseTelemetryTime(strings.TrimSpace(rows[0][0]), location); err == nil {
				columns = csvColumns{vehicle: -1, trip: -1, ts: 0, lat: 1, lon: 2, speed: -1, course: -1}
				dataRows = rows
				lineOffset = 1
			}
		}
	}
	if columns.lat < 0 || columns.lon < 0 || columns.ts < 0 {
		return nil, fmt.Errorf("csv must contain latitude, longitude and timestamp columns")
	}

	points := make([]model.Point, 0, len(dataRows))
	seen := make(map[string]bool, len(dataRows))
	for line, row := range dataRows {
		if len(row) == 0 || strings.TrimSpace(strings.Join(row, "")) == "" {
			continue
		}
		point, err := parseCSVRow(row, columns, defaultVehicle, location)
		if err != nil {
			return nil, fmt.Errorf("row %d: %w", line+lineOffset, err)
		}
		key := point.VehicleID + "\x00" + point.TripID + "\x00" + point.TS.Format(time.RFC3339Nano)
		if seen[key] {
			continue
		}
		seen[key] = true
		points = append(points, point)
	}
	if len(points) < 2 {
		return nil, fmt.Errorf("csv needs at least two valid points")
	}
	sort.SliceStable(points, func(i, j int) bool {
		if points[i].VehicleID != points[j].VehicleID {
			return points[i].VehicleID < points[j].VehicleID
		}
		if points[i].TripID != points[j].TripID {
			return points[i].TripID < points[j].TripID
		}
		return points[i].TS.Before(points[j].TS)
	})
	return points, nil
}

type csvColumns struct {
	vehicle int
	trip    int
	ts      int
	lat     int
	lon     int
	speed   int
	course  int
}

func mapColumns(header []string) csvColumns {
	columns := csvColumns{vehicle: -1, trip: -1, ts: -1, lat: -1, lon: -1, speed: -1, course: -1}
	for i, cell := range header {
		switch normalizeHeader(cell) {
		case "vehicle_id", "devicecode", "device_code", "device", "vehicle":
			columns.vehicle = i
		case "trip_id", "trip", "route_trip":
			columns.trip = i
		case "timestamp", "devicetime", "device_time", "time", "datetime":
			columns.ts = i
		case "latitude", "lat":
			columns.lat = i
		case "longitude", "lon", "lng", "long":
			columns.lon = i
		case "speed_kmh", "speed":
			columns.speed = i
		case "course", "heading":
			columns.course = i
		}
	}
	return columns
}

func normalizeHeader(value string) string {
	value = strings.TrimSpace(strings.TrimPrefix(value, "\ufeff"))
	value = strings.Trim(value, `"`)
	value = strings.ToLower(value)
	value = strings.ReplaceAll(value, " ", "_")
	value = strings.ReplaceAll(value, "-", "_")
	return value
}

func parseCSVRow(row []string, columns csvColumns, defaultVehicle string, location *time.Location) (model.Point, error) {
	vehicle := defaultVehicle
	if columns.vehicle >= 0 && columns.vehicle < len(row) {
		if value := strings.TrimSpace(row[columns.vehicle]); value != "" {
			vehicle = value
		}
	}
	if vehicle == "" {
		vehicle = "external-1"
	}
	tripID := ""
	if columns.trip >= 0 && columns.trip < len(row) {
		tripID = strings.TrimSpace(row[columns.trip])
	}
	ts, err := parseTelemetryTime(strings.TrimSpace(cell(row, columns.ts)), location)
	if err != nil {
		return model.Point{}, err
	}
	lat, err := parseFloatCell(row, columns.lat)
	if err != nil {
		return model.Point{}, fmt.Errorf("latitude: %w", err)
	}
	lon, err := parseFloatCell(row, columns.lon)
	if err != nil {
		return model.Point{}, fmt.Errorf("longitude: %w", err)
	}
	if lat < -90 || lat > 90 || lon < -180 || lon > 180 {
		return model.Point{}, fmt.Errorf("coordinates outside WGS84: lat=%f lon=%f", lat, lon)
	}
	point := model.Point{VehicleID: vehicle, TripID: tripID, TS: ts, Lat: lat, Lon: lon}
	if value, err := optionalFloatCell(row, columns.speed); err == nil {
		point.SpeedKMH = value
	} else {
		return model.Point{}, fmt.Errorf("speed: %w", err)
	}
	if value, err := optionalFloatCell(row, columns.course); err == nil {
		point.Course = value
	} else {
		return model.Point{}, fmt.Errorf("course: %w", err)
	}
	return point, nil
}

func cell(row []string, index int) string {
	if index < 0 || index >= len(row) {
		return ""
	}
	return row[index]
}

func parseFloatCell(row []string, index int) (float64, error) {
	value := strings.TrimSpace(cell(row, index))
	if value == "" {
		return 0, fmt.Errorf("empty value")
	}
	return strconv.ParseFloat(strings.ReplaceAll(value, ",", "."), 64)
}

func optionalFloatCell(row []string, index int) (float64, error) {
	if index < 0 || index >= len(row) || strings.TrimSpace(row[index]) == "" {
		return 0, nil
	}
	return parseFloatCell(row, index)
}

// parseTelemetryTime accepts RFC3339 and the space-separated local times used
// by the customer's exports. A timezone-less value is attached to location.
func parseTelemetryTime(value string, location *time.Location) (time.Time, error) {
	if value == "" {
		return time.Time{}, fmt.Errorf("empty timestamp")
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed, nil
		}
	}
	for _, layout := range []string{
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05",
		"2006-01-02 15:04",
		"02.01.2006 15:04:05",
	} {
		if parsed, err := time.ParseInLocation(layout, value, location); err == nil {
			return parsed, nil
		}
	}
	return time.Time{}, fmt.Errorf("unsupported timestamp %q", value)
}
