package simulator

import (
	"fmt"
	"math"
	"math/rand"
	"time"

	"github.com/routeproof/server/internal/geo"
	"github.com/routeproof/server/internal/model"
)

const (
	defaultBusCount  = 30
	defaultDurationS = 3600
	defaultSeed      = 42
)

var eventBusIDs = []string{"bus-17", "bus-42", "bus-63", "bus-88"}

// Generate creates deterministic points and ground-truth events for a scenario.
func Generate(routes []model.Route, params model.ScenarioParams) ([]model.Point, []model.Event, error) {
	if len(routes) == 0 {
		return nil, nil, fmt.Errorf("no routes supplied")
	}
	if params.BusCount <= 0 {
		params.BusCount = defaultBusCount
	}
	if params.DurationS <= 0 {
		params.DurationS = defaultDurationS
	}
	if params.Seed == 0 {
		params.Seed = defaultSeed
	}
	if len(params.Events) == 0 {
		params.Events = []string{"deviation", "gps_loss", "outlier", "delay"}
	}

	rng := rand.New(rand.NewSource(params.Seed))
	base := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	points := make([]model.Point, 0, params.BusCount*720)
	events := make([]model.Event, 0, len(params.Events))

	for i := 0; i < params.BusCount; i++ {
		route := routes[i%len(routes)]
		routePoints := toGeo(route.Geometry)
		if len(routePoints) < 2 {
			continue
		}
		total := geo.RouteLengthMeters(routePoints)
		if total <= 0 {
			continue
		}

		vehicleID := fmt.Sprintf("bus-%d", i+1)
		eventType := ""
		if i < len(params.Events) {
			eventType = params.Events[i]
			if i < len(eventBusIDs) {
				vehicleID = eventBusIDs[i]
			}
		}

		startOffset := rng.Float64() * math.Min(total*0.1, 300)
		startTime := base.Add(time.Duration(i) * 15 * time.Second)
		busPoints, busEvents := simulateBus(
			vehicleID, route.ID, routePoints, total, startOffset,
			startTime, params.DurationS, eventType, rng,
		)
		points = append(points, busPoints...)
		events = append(events, busEvents...)
	}
	return points, events, nil
}

func simulateBus(
	vehicleID, routeID string,
	route []geo.Pt,
	total, startOffset float64,
	start time.Time,
	duration int,
	eventType string,
	rng *rand.Rand,
) ([]model.Point, []model.Event) {
	const stepS = 5
	const deviationStart, deviationEnd = 300, 480
	const gpsStart, gpsEnd = 600, 780
	const outlierStart, outlierEnd = 900, 930
	const delayStart, delayEnd = 1200, 1620

	speed := 8 + rng.Float64()*6 // m/s, roughly 29-50 km/h
	distance := startOffset
	points := make([]model.Point, 0, duration/stepS+1)
	events := make([]model.Event, 0, 1)

	for second := 0; second < duration; second += stepS {
		ts := start.Add(time.Duration(second) * time.Second)

		paused := eventType == "delay" && second >= delayStart && second < delayEnd
		if !paused {
			distance += speed * stepS
		}
		if distance > total {
			distance = math.Mod(distance, total)
		}

		point, course, err := geo.PointAtDistance(route, distance)
		if err != nil {
			continue
		}
		// Realistic GPS noise, a few meters.
		point = geo.OffsetPoint(point, rng.Float64()*360, rng.Float64()*8)

		isOutlier := false
		if eventType == "deviation" && second >= deviationStart && second < deviationEnd {
			point = geo.OffsetPoint(point, course+90, 300)
		}
		if eventType == "outlier" && second >= outlierStart && second < outlierEnd {
			point = geo.OffsetPoint(point, rng.Float64()*360, 1000)
			isOutlier = true
		}
		if eventType == "gps_loss" && second >= gpsStart && second < gpsEnd {
			continue
		}

		points = append(points, model.Point{
			VehicleID: vehicleID,
			RouteID:   routeID,
			TS:        ts,
			Lat:       point.Lat,
			Lon:       point.Lon,
			SpeedKMH:  speed * 3.6,
			Course:    course,
			Outlier:   isOutlier,
		})
	}

	switch eventType {
	case "deviation":
		events = append(events, model.Event{
			Type:         "deviation",
			VehicleID:    vehicleID,
			StartTS:      start.Add(deviationStart * time.Second),
			EndTS:        start.Add(deviationEnd * time.Second),
			DurationS:    deviationEnd - deviationStart,
			MaxDistanceM: 300,
			Severity:     "critical",
			GroundTruth:  true,
			Explanation:  "Заложенный сход с маршрута на 300 м в течение 3 минут",
			Evidence:     map[string]any{"source": "generator", "event": "deviation"},
		})
	case "gps_loss":
		events = append(events, model.Event{
			Type:        "gps_loss",
			VehicleID:   vehicleID,
			StartTS:     start.Add(gpsStart * time.Second),
			EndTS:       start.Add(gpsEnd * time.Second),
			DurationS:   gpsEnd - gpsStart,
			Severity:    "critical",
			GroundTruth: true,
			Explanation: "Заложенная потеря GPS на 3 минуты",
			Evidence:    map[string]any{"source": "generator", "event": "gps_loss"},
		})
	case "outlier":
		events = append(events, model.Event{
			Type:        "outlier",
			VehicleID:   vehicleID,
			StartTS:     start.Add(outlierStart * time.Second),
			EndTS:       start.Add(outlierEnd * time.Second),
			DurationS:   outlierEnd - outlierStart,
			Severity:    "warning",
			GroundTruth: true,
			Explanation: "Заложенные выбросы координат (4 точки)",
			Evidence:    map[string]any{"source": "generator", "event": "outlier"},
		})
	case "delay":
		events = append(events, model.Event{
			Type:        "delay",
			VehicleID:   vehicleID,
			StartTS:     start.Add(delayStart * time.Second),
			EndTS:       start.Add(delayEnd * time.Second),
			DurationS:   delayEnd - delayStart,
			Severity:    "critical",
			GroundTruth: true,
			Explanation: "Заложенное опоздание 7 минут на остановке",
			Evidence:    map[string]any{"source": "generator", "event": "delay"},
		})
	}

	return points, events
}

func toGeo(pairs [][2]float64) []geo.Pt {
	result := make([]geo.Pt, 0, len(pairs))
	for _, pair := range pairs {
		result = append(result, geo.Pt{Lon: pair[0], Lat: pair[1]})
	}
	return result
}
