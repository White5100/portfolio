package simulator

import (
	"fmt"
	"math/rand"
	"time"

	"github.com/routeproof/server/internal/geo"
	"github.com/routeproof/server/internal/model"
)

const (
	defaultBusCount  = 30
	defaultDurationS = 900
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
	// Playback is relative to "now": the demo must show moving buses the
	// moment the scenario is created, not at some fixed wall-clock time.
	// A two-minute pre-roll lets every staggered bus publish its first point.
	base := time.Now().UTC().Add(-2 * time.Minute)
	points := make([]model.Point, 0, params.BusCount*720)
	events := make([]model.Event, 0, len(params.Events))

	eventIDs := make(map[string]bool, len(eventBusIDs))
	for _, id := range eventBusIDs {
		eventIDs[id] = true
	}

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
		// Regular bus numbers must not collide with the dedicated event buses
		// (bus-17, bus-42, bus-63, bus-88).
		if eventType == "" {
			for eventIDs[vehicleID] {
				vehicleID += "-r"
			}
		}

		// Buses leave the first stop in a short stream: all of them are
		// visible on the live map immediately, but they do not overlap.
		startTime := base.Add(time.Duration(i%30) * 2 * time.Second)
		busPoints, busEvents := simulateBus(
			vehicleID, route.ID, routePoints, total,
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
	total float64,
	start time.Time,
	duration int,
	eventType string,
	rng *rand.Rand,
) ([]model.Point, []model.Event) {
	const stepS = 5

	speed := 8.0 // m/s; matches the demo schedule offsets
	tripDuration := total / speed
	deviationStart := int(0.20 * tripDuration)
	deviationEnd := deviationStart + 120
	gpsStart := int(0.40 * tripDuration)
	gpsEnd := gpsStart + 360
	outlierStart := int(0.70 * tripDuration)
	outlierEnd := outlierStart + 30
	delayStart := int(0.35 * tripDuration)
	delayEnd := delayStart + 420

	distance := 0.0
	direction := 1.0
	loop := geo.RouteLengthMeters([]geo.Pt{route[0], route[len(route)-1]}) < 50
	points := make([]model.Point, 0, duration/stepS+1)
	events := make([]model.Event, 0, 1)

	// The bus shuttles between the terminals: it drives to the last stop, turns
	// around and drives back. This keeps the live map moving for the whole demo
	// window without teleporting the vehicle to the start of the route.
	advance := func() {
		distance += direction * speed * stepS
		if loop {
			if distance >= total {
				distance -= total
			}
			return
		}
		if distance >= total {
			distance = total - (distance - total)
			direction = -1
		}
		if distance <= 0 {
			distance = -distance
			direction = 1
		}
	}

	for second := 0; second < duration; second += stepS {
		ts := start.Add(time.Duration(second) * time.Second)

		paused := eventType == "delay" && second >= delayStart && second < delayEnd

		point, course, err := geo.PointAtDistance(route, distance)
		if err != nil {
			if !paused {
				advance()
			}
			continue
		}
		if direction < 0 {
			course += 180
			if course >= 360 {
				course -= 360
			}
		}
		// Realistic GPS noise, a few meters.
		point = geo.OffsetPoint(point, rng.Float64()*360, rng.Float64()*8)

		isOutlier := false
		if eventType == "deviation" && second >= deviationStart && second < deviationEnd {
			// Move off the route gradually: a teleport would look like a GPS
			// outlier and the checker would correctly filter it out.
			progress := 1.0
			if second-deviationStart < 30 {
				progress = float64(second-deviationStart) / 30
			}
			if deviationEnd-second < 30 {
				progress = float64(deviationEnd-second) / 30
			}
			if progress < 0 {
				progress = 0
			}
			point = geo.OffsetPoint(point, course+90, 300*progress)
		}
		if eventType == "outlier" && second >= outlierStart && second < outlierEnd {
			point = geo.OffsetPoint(point, rng.Float64()*360, 1000)
			isOutlier = true
		}
		if eventType == "gps_loss" && second >= gpsStart && second < gpsEnd {
			if !paused {
				advance()
			}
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
		if !paused {
			advance()
		}
	}

	switch eventType {
	case "deviation":
		events = append(events, model.Event{
			Type:         "deviation",
			VehicleID:    vehicleID,
			StartTS:      start.Add(time.Duration(deviationStart) * time.Second),
			EndTS:        start.Add(time.Duration(deviationEnd) * time.Second),
			DurationS:    deviationEnd - deviationStart,
			MaxDistanceM: 300,
			Severity:     "critical",
			GroundTruth:  true,
			Explanation:  "Заложенный сход с маршрута на 300 м в течение 2 минут",
			Evidence:     map[string]any{"source": "generator", "event": "deviation"},
		})
	case "gps_loss":
		events = append(events, model.Event{
			Type:        "gps_loss",
			VehicleID:   vehicleID,
			StartTS:     start.Add(time.Duration(gpsStart) * time.Second),
			EndTS:       start.Add(time.Duration(gpsEnd) * time.Second),
			DurationS:   gpsEnd - gpsStart,
			Severity:    "critical",
			GroundTruth: true,
			Explanation: "Заложенная потеря GPS на 6 минут",
			Evidence:    map[string]any{"source": "generator", "event": "gps_loss"},
		})
	case "outlier":
		events = append(events, model.Event{
			Type:        "outlier",
			VehicleID:   vehicleID,
			StartTS:     start.Add(time.Duration(outlierStart) * time.Second),
			EndTS:       start.Add(time.Duration(outlierEnd) * time.Second),
			DurationS:   outlierEnd - outlierStart,
			Severity:    "warning",
			GroundTruth: true,
			Explanation: "Заложенные выбросы координат",
			Evidence:    map[string]any{"source": "generator", "event": "outlier"},
		})
	case "delay":
		events = append(events, model.Event{
			Type:        "delay",
			VehicleID:   vehicleID,
			StartTS:     start.Add(time.Duration(delayStart) * time.Second),
			EndTS:       start.Add(time.Duration(delayEnd) * time.Second),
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
