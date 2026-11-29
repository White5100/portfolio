package simulator

import (
	"testing"
	"time"
)

const caseCSV = `"DeviceCode","Longitude","Latitude","Speed","Course","DeviceTime"
"1403MK1",68.9906717934382,60.99837656675581,21,179,2026-11-24 04:00:00
"1403MK1",68.9906856478294,60.99811435101186,21,179,2026-11-24 04:00:05
"1403MK1",68.99069950222058,60.99785213526791,22,180,2026-11-24 04:00:10
`

func TestParseTelemetryCSVCaseFormat(t *testing.T) {
	points, err := ParseTelemetryCSV(caseCSV, "", 300)
	if err != nil {
		t.Fatal(err)
	}
	if len(points) != 3 {
		t.Fatalf("points = %d, want 3", len(points))
	}
	first := points[0]
	if first.VehicleID != "1403MK1" {
		t.Fatalf("vehicle = %q", first.VehicleID)
	}
	if first.Lat < 60.9983 || first.Lat > 60.9985 {
		t.Fatalf("latitude = %f, looks swapped", first.Lat)
	}
	if first.Lon < 68.9905 || first.Lon > 68.9908 {
		t.Fatalf("longitude = %f, looks swapped", first.Lon)
	}
	want := time.Date(2026, 11, 23, 23, 0, 0, 0, time.UTC)
	if !first.TS.Equal(want) {
		t.Fatalf("timestamp = %s, want %s", first.TS, want)
	}
	if first.SpeedKMH != 21 || first.Course != 179 {
		t.Fatalf("speed/course = %f/%f", first.SpeedKMH, first.Course)
	}
}

func TestParseTelemetryCSVPublishedFormat(t *testing.T) {
	text := "vehicle_id,timestamp,latitude,longitude,speed_kmh,course\n" +
		"V01,2025-09-19T06:53:08+05:00,61.036896,76.09333,2,112\n" +
		"V01,2025-09-19T06:53:14+05:00,61.036902,76.093412,9,113\n"
	points, err := ParseTelemetryCSV(text, "", 300)
	if err != nil {
		t.Fatal(err)
	}
	if len(points) != 2 || points[0].VehicleID != "V01" {
		t.Fatalf("unexpected points: %+v", points)
	}
}

func TestParseTelemetryCSVWithTripsAndSemicolons(t *testing.T) {
	text := "vehicle_id;trip_id;timestamp;latitude;longitude\n" +
		"V01;t1;2025-09-19 06:53:08;61.036896;76.09333\n" +
		"V01;t1;2025-09-19 06:53:14;61.036902;76.093412\n" +
		"V01;t2;2025-09-19 08:00:00;61.037000;76.094000\n" +
		"V01;t2;2025-09-19 08:00:05;61.037010;76.094010\n"
	points, err := ParseTelemetryCSV(text, "", 300)
	if err != nil {
		t.Fatal(err)
	}
	if len(points) != 4 || points[0].TripID != "t1" || points[3].TripID != "t2" {
		t.Fatalf("unexpected points: %+v", points)
	}
}

func TestParseTelemetryCSVHeaderless(t *testing.T) {
	text := "2025-09-19 06:53:08,61.036896,76.09333\n" +
		"2025-09-19 06:53:14,61.036902,76.093412\n"
	points, err := ParseTelemetryCSV(text, "V01", 300)
	if err != nil {
		t.Fatal(err)
	}
	if len(points) != 2 || points[0].VehicleID != "V01" {
		t.Fatalf("unexpected points: %+v", points)
	}
}

func TestParseTelemetryCSVDeduplicates(t *testing.T) {
	text := "vehicle_id,timestamp,latitude,longitude\n" +
		"V01,2025-09-19 06:53:08,61.036896,76.09333\n" +
		"V01,2025-09-19 06:53:08,61.036896,76.09333\n" +
		"V01,2025-09-19 06:53:14,61.036902,76.093412\n"
	points, err := ParseTelemetryCSV(text, "", 300)
	if err != nil {
		t.Fatal(err)
	}
	if len(points) != 2 {
		t.Fatalf("points = %d, want 2", len(points))
	}
}

func TestParseTelemetryCSVRejectsBadCoordinates(t *testing.T) {
	text := "vehicle_id,timestamp,latitude,longitude\n" +
		"V01,2025-09-19 06:53:08,161.036896,76.09333\n" +
		"V01,2025-09-19 06:53:14,61.036902,76.093412\n"
	if _, err := ParseTelemetryCSV(text, "", 300); err == nil {
		t.Fatal("latitude 161 must be rejected")
	}
}
