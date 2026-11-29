package simulator

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
	"time"

	"github.com/routeproof/server/internal/geo"
	"github.com/routeproof/server/internal/model"
)

const (
	defaultBusCount  = 30
	defaultDurationS = 900
	defaultSeed      = 42
)

const (
	maxBusCount   = 500
	maxDurationS  = 21600
	maxEventTypes = 20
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
	if params.IncidentCount <= 0 {
		params.IncidentCount = len(params.Events)
	}
	if params.IncidentCount > 20 {
		params.IncidentCount = 20
	}
	if params.GPSIntervalMinS <= 0 && params.GPSIntervalMaxS <= 0 {
		if params.GPSIntervalS > 0 {
			params.GPSIntervalMinS = clampInt(params.GPSIntervalS, 1, 45, 5)
			params.GPSIntervalMaxS = params.GPSIntervalMinS
		} else {
			params.GPSIntervalMinS = 5
			params.GPSIntervalMaxS = 45
		}
	}
	if params.GPSIntervalMinS <= 0 {
		params.GPSIntervalMinS = 5
	}
	if params.GPSIntervalMaxS <= 0 {
		params.GPSIntervalMaxS = 45
	}
	params.GPSIntervalMinS = clampInt(params.GPSIntervalMinS, 1, 45, 5)
	params.GPSIntervalMaxS = clampInt(params.GPSIntervalMaxS, params.GPSIntervalMinS, 45, 45)
	params.DeviationM = clampFloat(params.DeviationM, 50, 1000, 300)
	params.DeviationS = clampInt(params.DeviationS, 30, 600, 180)
	params.GPSLossS = clampInt(params.GPSLossS, 30, 1800, 360)
	params.OutlierM = clampFloat(params.OutlierM, 100, 5000, 1000)
	params.DelayS = clampInt(params.DelayS, 60, 1800, 1200)
	params.GPSDropPct = clampFloat(params.GPSDropPct, 0, 20, 2)

	// Event buses should run on routes with enough stops to make the
	// violation observable, so order the plan by stop count.
	ordered := append([]model.Route(nil), routes...)
	sort.SliceStable(ordered, func(i, j int) bool {
		return len(ordered[i].Stops) > len(ordered[j].Stops)
	})

	// Per-route counts take priority over the flat bus_count. This is the
	// setting the operator uses to model a realistic fleet per route.
	plan := make([]model.Route, 0, params.BusCount)
	if len(params.BusCounts) > 0 {
		for _, route := range ordered {
			count := params.BusCounts[route.ID]
			for i := 0; i < count; i++ {
				plan = append(plan, route)
			}
		}
	}
	if len(plan) == 0 {
		for i := 0; i < params.BusCount; i++ {
			plan = append(plan, ordered[i%len(ordered)])
		}
	}
	if len(plan) == 0 {
		return nil, nil, fmt.Errorf("no buses requested")
	}
	params.BusCount = len(plan)
	if params.IncidentCount > len(plan) {
		params.IncidentCount = len(plan)
	}
	eventPlan := make([]string, 0, params.IncidentCount)
	for i := 0; i < params.IncidentCount; i++ {
		eventPlan = append(eventPlan, params.Events[i%len(params.Events)])
	}

	perRoute := make(map[string]int, len(routes))
	for _, route := range plan {
		perRoute[route.ID]++
	}
	seen := make(map[string]int, len(routes))

	rng := rand.New(rand.NewSource(params.Seed))
	// Playback is relative to "now": the demo must show moving buses the
	// moment the scenario is created, not at some fixed wall-clock time.
	// A two-minute pre-roll lets every staggered bus publish its first point.
	base := time.Now().UTC().Add(-2 * time.Minute)
	points := make([]model.Point, 0, params.BusCount*720)
	events := make([]model.Event, 0, len(eventPlan))

	eventIDs := make(map[string]bool, len(eventBusIDs))
	for _, id := range eventBusIDs {
		eventIDs[id] = true
	}

	for i, route := range plan {
		routePoints := toGeo(route.Geometry)
		if len(routePoints) < 2 {
			continue
		}
		total := geo.RouteLengthMeters(routePoints)
		if total <= 0 {
			continue
		}

		// Stops are positioned from the schedule offset (pace 8 m/s).
		stopDistances := make([]float64, 0, len(route.Stops))
		for _, stop := range route.Stops {
			d := float64(stop.ScheduledOffsetS) * 8
			if d >= 0 && d < total {
				stopDistances = append(stopDistances, d)
			}
		}
		sort.Float64s(stopDistances)

		vehicleID := fmt.Sprintf("bus-%d", i+1)
		eventType := ""
		if i < len(eventPlan) {
			eventType = eventPlan[i]
			if i < len(eventBusIDs) {
				vehicleID = eventBusIDs[i]
			} else {
				for eventIDs[vehicleID] {
					vehicleID += "-e"
				}
				eventIDs[vehicleID] = true
			}
		}
		// Regular bus numbers must not collide with the dedicated event buses
		// (bus-17, bus-42, bus-63, bus-88).
		if eventType == "" {
			for eventIDs[vehicleID] {
				vehicleID += "-r"
			}
		}

		// Spread the fleet over the whole route by staggering their departure
		// times backwards. Every bus keeps its own start-of-trip at distance 0,
		// so the schedule check stays consistent.
		index := seen[route.ID]
		seen[route.ID] = index + 1
		spacing := (params.DurationS * 3 / 4) / max(perRoute[route.ID], 1)
		startTime := base.Add(-time.Duration(index*spacing) * time.Second)

		busPoints, busEvents := simulateBus(
			vehicleID, route.ID, routePoints, total, route.Stops, stopDistances,
			startTime, params, eventType, rng,
		)
		points = append(points, busPoints...)
		events = append(events, busEvents...)
	}
	return points, events, nil
}

// ValidateParams rejects scenario parameters that would make the generator
// allocate an unreasonable amount of memory. The UI never sends these values,
// but the public API is open, so the server must enforce the limits itself.
func ValidateParams(params model.ScenarioParams) error {
	switch {
	case params.BusCount < 0 || params.BusCount > maxBusCount:
		return fmt.Errorf("bus_count must not exceed %d", maxBusCount)
	case params.DurationS < 0 || params.DurationS > maxDurationS:
		return fmt.Errorf("duration_s must not exceed %d", maxDurationS)
	case len(params.Events) > maxEventTypes:
		return fmt.Errorf("events must contain at most %d types", maxEventTypes)
	}
	return nil
}

func clampInt(value, min, max, fallback int) int {
	if value <= 0 {
		return fallback
	}
	if value < min {
		return min
	}
	if value > max {
		return max
	}
	return value
}

func clampFloat(value, min, max, fallback float64) float64 {
	if value <= 0 {
		return fallback
	}
	if value < min {
		return min
	}
	if value > max {
		return max
	}
	return value
}

func simulateBus(
	vehicleID, routeID string,
	route []geo.Pt,
	total float64,
	stops []model.Stop,
	stopDistances []float64,
	start time.Time,
	params model.ScenarioParams,
	eventType string,
	rng *rand.Rand,
) ([]model.Point, []model.Event) {
	pace := 8.0 // m/s, matches the schedule offsets
	switch eventType {
	case "delay":
		// A late bus runs the whole trip below the planned pace.
		pace = 6.5
	case "early":
		// An eager bus runs above the planned pace and arrives ahead of the
		// +10 minute early tolerance.
		pace = 9.5
	}
	speed := 0.0
	target := 0.0
	targetDir := 1.0
	tripDuration := total / pace
	deviationStart := int(0.20 * tripDuration)
	deviationEnd := deviationStart + params.DeviationS
	gpsStart := int(0.40 * tripDuration)
	gpsEnd := gpsStart + params.GPSLossS
	outlierStart := int(0.70 * tripDuration)
	outlierEnd := outlierStart + 180
	delayStart := int(0.35 * tripDuration)
	delayEnd := delayStart + params.DelayS
	incidentStart := int(0.55 * tripDuration)
	incidentDuration := 300
	if eventType == "congestion" {
		incidentDuration = 600
	}
	incidentEnd := incidentStart + incidentDuration

	// Keep every scripted incident inside the generated observation window.
	// Otherwise a long route can schedule its event after the last emitted point,
	// the checker has nothing to detect, and recall drops for no visible reason.
	clampWindow := func(start, duration int) int {
		limit := params.DurationS - duration - 60
		if limit < 0 {
			limit = 0
		}
		if start > limit {
			start = limit
		}
		if start < 0 {
			start = 0
		}
		return start
	}
	if eventType == "deviation" {
		deviationStart = clampWindow(deviationStart, params.DeviationS)
		deviationEnd = deviationStart + params.DeviationS
	}
	if eventType == "gps_loss" {
		gpsStart = clampWindow(gpsStart, params.GPSLossS)
		gpsEnd = gpsStart + params.GPSLossS
	}
	if eventType == "outlier" {
		outlierStart = clampWindow(outlierStart, 180)
		outlierEnd = outlierStart + 180
	}
	delayStart = clampWindow(delayStart, params.DelayS)
	delayEnd = delayStart + params.DelayS
	incidentStart = clampWindow(incidentStart, incidentDuration)
	incidentEnd = incidentStart + incidentDuration

	distance := 0.0
	target = 0.0
	if len(stopDistances) > 0 {
		distance = stopDistances[0]
		target = distance
	}
	direction := 1.0
	loop := geo.RouteLengthMeters([]geo.Pt{route[0], route[len(route)-1]}) < 50
	points := make([]model.Point, 0, params.DurationS/max(params.GPSIntervalMinS, 1)+1)
	events := make([]model.Event, 0, 1)

	// A BNSO device does not send at a fixed rate: the step is random within
	// the configured range, and the range comes from the customer (5–45 s).
	nextStep := func() int {
		minS := max(params.GPSIntervalMinS, 1)
		maxS := max(params.GPSIntervalMaxS, minS)
		if maxS == minS {
			return minS
		}
		return minS + rng.Intn(maxS-minS+1)
	}

	dwellUntil := -1
	stopCooldown := 0
	nextJam := 600 + int(rng.Float64()*300)
	jamUntil := -1

	// Keep the bus near the planned pace while letting its speed vary:
	// acceleration, braking, dwell time at stops and occasional slowdowns.
	// After a stop or a jam it catches up instead of drifting off schedule.
	advance := func(delta float64) {
		distance += direction * delta
		if loop {
			if distance >= total {
				distance -= total
			}
			if distance < 0 {
				distance += total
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

	advanceTarget := func(step int) {
		target += targetDir * pace * float64(step)
		if loop {
			if target >= total {
				target -= total
			}
			return
		}
		if target >= total {
			target = total - (target - total)
			targetDir = -1
		}
		if target <= 0 {
			target = -target
			targetDir = 1
		}
	}

	errorMeters := func() float64 {
		err := target - distance
		for err > total/2 {
			err -= total
		}
		for err < -total/2 {
			err += total
		}
		return err
	}

	// Physics runs at 1 s resolution. GPS points are sampled at the random
	// 5–45 s interval, so the bus dynamics stay stable while the device
	// behaves like a real BNSO unit.
	advanceSecond := func(second int) {
		paused := eventType == "delay" && second >= delayStart && second < delayEnd
		advanceTarget(1)
		if paused {
			speed = 0
			return
		}
		if second >= nextJam {
			jamUntil = second + 30 + int(rng.Float64()*30)
			nextJam = second + 600 + int(rng.Float64()*300)
		}
		desired := pace + errorMeters()*0.5
		if desired > 15 {
			desired = 15
		}
		if desired < 0 {
			desired = 0
		}
		if second < jamUntil && desired > 6 {
			desired = 6
		}
		if eventType == "delay" && second >= delayStart && desired > pace {
			desired = pace
		}
		if second < dwellUntil {
			desired = 0
		}
		change := desired - speed
		if change > 2.0 {
			change = 2.0
		}
		if change < -3.0 {
			change = -3.0
		}
		speed += change
		if speed < 0 {
			speed = 0
		}
		if second < dwellUntil && speed < 0.3 {
			speed = 0
		}
		advance(speed)
		if second >= stopCooldown && second >= dwellUntil && speed < 4 {
			for _, stopDistance := range stopDistances {
				d := math.Abs(distance - stopDistance)
				if d > total/2 {
					d = total - d
				}
				if d < 18 {
					dwellUntil = second + 6 + int(rng.Float64()*6)
					stopCooldown = second + 45
					speed = 0
					break
				}
			}
		}
	}

	lastDropped := false
	second := 0
	for second < params.DurationS {
		step := nextStep()
		ts := start.Add(time.Duration(second) * time.Second)

		// Record the position at the start of the step, then advance second by
		// second. Stamping the point with t but placing it at t+step would move
		// the first point hundreds of metres from the stop on a 45 s step.
		point, course, err := geo.PointAtDistance(route, distance)
		if err != nil {
			break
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
			point = geo.OffsetPoint(point, course+90, params.DeviationM*progress)
		}
		if eventType == "outlier" && second >= outlierStart && second < outlierEnd {
			point = geo.OffsetPoint(point, rng.Float64()*360, params.OutlierM)
			isOutlier = true
		}
		emit := true
		if eventType == "gps_loss" && second >= gpsStart && second < gpsEnd {
			emit = false
		}
		// A random dropout is a single lost fix, not a chain: two missing
		// samples at a 45 s interval would look like a real GPS loss.
		dropThisPoint := params.GPSDropPct > 0 && !lastDropped && rng.Float64()*100 < params.GPSDropPct
		lastDropped = dropThisPoint
		if dropThisPoint {
			emit = false
		}
		if emit {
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

		for advanced := 0; advanced < step && second < params.DurationS; advanced++ {
			advanceSecond(second)
			second++
		}
	}
	switch eventType {
	case "deviation":
		deviationTS := start.Add(time.Duration(deviationStart) * time.Second)
		events = append(events, model.Event{
			Type:         "deviation",
			VehicleID:    vehicleID,
			StartTS:      deviationTS,
			EndTS:        start.Add(time.Duration(deviationEnd) * time.Second),
			DurationS:    deviationEnd - deviationStart,
			MaxDistanceM: params.DeviationM,
			Segment:      eventSegment(routeID, route, stops, points, deviationTS),
			Severity:     "critical",
			GroundTruth:  true,
			Explanation:  fmt.Sprintf("Заложенный сход с маршрута на %.0f м в течение %d с", params.DeviationM, params.DeviationS),
			Evidence:     map[string]any{"source": "generator", "event": "deviation", "deviation_m": params.DeviationM, "deviation_s": params.DeviationS},
		})
	case "gps_loss":
		gpsTS := start.Add(time.Duration(gpsStart) * time.Second)
		events = append(events, model.Event{
			Type:        "gps_loss",
			VehicleID:   vehicleID,
			StartTS:     gpsTS,
			EndTS:       start.Add(time.Duration(gpsEnd) * time.Second),
			DurationS:   gpsEnd - gpsStart,
			Segment:     eventSegment(routeID, route, stops, points, gpsTS),
			Severity:    "critical",
			GroundTruth: true,
			Explanation: fmt.Sprintf("Заложенная потеря GPS на %d с", params.GPSLossS),
			Evidence:    map[string]any{"source": "generator", "event": "gps_loss", "gps_loss_s": params.GPSLossS},
		})
	case "outlier":
		outlierTS := start.Add(time.Duration(outlierStart) * time.Second)
		events = append(events, model.Event{
			Type:        "outlier",
			VehicleID:   vehicleID,
			StartTS:     outlierTS,
			EndTS:       start.Add(time.Duration(outlierEnd) * time.Second),
			DurationS:   outlierEnd - outlierStart,
			Segment:     eventSegment(routeID, route, stops, points, outlierTS),
			Severity:    "warning",
			GroundTruth: true,
			Explanation: fmt.Sprintf("Заложенные выбросы координат на %.0f м", params.OutlierM),
			Evidence:    map[string]any{"source": "generator", "event": "outlier", "outlier_m": params.OutlierM},
		})
	case "delay":
		delayTS := start.Add(time.Duration(delayStart) * time.Second)
		events = append(events, model.Event{
			Type:        "delay",
			VehicleID:   vehicleID,
			StartTS:     delayTS,
			EndTS:       start.Add(time.Duration(delayEnd+1800) * time.Second),
			DurationS:   params.DelayS + 1800,
			Segment:     eventSegment(routeID, route, stops, points, delayTS),
			Severity:    "critical",
			GroundTruth: true,
			Explanation: fmt.Sprintf("Заложенное опоздание %d с на остановке", params.DelayS),
			Evidence:    map[string]any{"source": "generator", "event": "delay", "delay_s": params.DelayS},
		})
	case "early":
		tripEnd := start.Add(time.Duration(int(tripDuration)) * time.Second)
		events = append(events, model.Event{
			Type:        "early",
			VehicleID:   vehicleID,
			StartTS:     start,
			EndTS:       tripEnd,
			DurationS:   int(tripDuration),
			Segment:     eventSegment(routeID, route, stops, points, start),
			Severity:    "critical",
			GroundTruth: true,
			Explanation: "Заложенное опережение расписания: автобус едет быстрее плана",
			Evidence:    map[string]any{"source": "generator", "event": "early", "pace_mps": pace},
		})
	case "accident", "congestion":
		incidentTS := start.Add(time.Duration(incidentStart) * time.Second)
		severity := "warning"
		explanation := fmt.Sprintf("Пробка на участке маршрута (%d с)", incidentDuration)
		if eventType == "accident" {
			severity = "critical"
			explanation = "Дорожный инцидент: авария на участке маршрута"
		}
		events = append(events, model.Event{
			Type:        eventType,
			VehicleID:   vehicleID,
			StartTS:     incidentTS,
			EndTS:       start.Add(time.Duration(incidentEnd) * time.Second),
			DurationS:   incidentDuration,
			Cause:       eventType,
			Segment:     eventSegment(routeID, route, stops, points, incidentTS),
			Severity:    severity,
			GroundTruth: true,
			VisualOnly:  true,
			Explanation: explanation,
			Evidence:    map[string]any{"source": "generator", "event": eventType, "visual_only": true},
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

// eventSegment pins an event to the planned route so the map can highlight the
// affected stretch instead of only the bus marker.
func eventSegment(routeID string, routePoints []geo.Pt, stops []model.Stop, points []model.Point, at time.Time) map[string]any {
	if len(routePoints) == 0 {
		return nil
	}
	reference := routePoints[len(routePoints)/2]
	bestDelta := time.Duration(math.MaxInt64)
	for _, point := range points {
		delta := point.TS.Sub(at)
		if delta < 0 {
			delta = -delta
		}
		if delta < bestDelta {
			bestDelta = delta
			reference = geo.Pt{Lon: point.Lon, Lat: point.Lat}
		}
	}

	distance, index := geo.DistanceToRouteMeters(routePoints, reference)
	// Snapping the marker to the route vertex keeps GPS outliers and GPS gaps
	// from putting the event icon kilometres away from the affected stretch.
	markerPoint := routePoints[index]
	if index+1 < len(routePoints) {
		next := routePoints[index+1]
		if geo.HaversineMeters(next, reference) < geo.HaversineMeters(markerPoint, reference) {
			markerPoint = next
		}
	}
	fromStop := nearestStopName(stops, markerPoint)
	ahead := index + 6
	if ahead >= len(routePoints) {
		ahead = len(routePoints) - 1
	}
	toStop := nearestStopName(stops, routePoints[ahead])
	if toStop == fromStop {
		toStop = ""
	}

	segment := map[string]any{
		"route_id":      routeID,
		"segment_index": index,
		"distance_m":    math.Round(distance),
		"lon":           markerPoint.Lon,
		"lat":           markerPoint.Lat,
	}
	if fromStop != "" {
		segment["from_stop"] = fromStop
	}
	if toStop != "" {
		segment["to_stop"] = toStop
	}
	return segment
}

func nearestStopName(stops []model.Stop, point geo.Pt) string {
	bestDistance := math.Inf(1)
	bestName := ""
	for _, stop := range stops {
		distance := geo.HaversineMeters(geo.Pt{Lon: stop.Lon, Lat: stop.Lat}, point)
		if distance < bestDistance {
			bestDistance = distance
			bestName = stop.Name
		}
	}
	return bestName
}
