package checker

import (
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/routeproof/server/internal/geo"
	"github.com/routeproof/server/internal/model"
)

type Config struct {
	DeviationThresholdM   float64
	DeviationMinDurationS int
	GPSGapS               int
	StopRadiusM           float64
	ScheduleToleranceS    int
	ScheduleEarlyS        int
}

func DefaultConfig() Config {
	return Config{
		DeviationThresholdM:   50,
		DeviationMinDurationS: 30,
		GPSGapS:               60,
		StopRadiusM:           60,
		ScheduleToleranceS:    180,
		ScheduleEarlyS:        60,
	}
}

// Check runs the route checker over all vehicles in a scenario.
func Check(scenarioID string, routes []model.Route, points []model.Point, groundTruth []model.Event, cfg Config) ([]model.Trip, []model.Event, model.Quality) {
	routeByID := make(map[string]model.Route, len(routes))
	for _, route := range routes {
		routeByID[route.ID] = route
	}

	groups := make(map[string][]model.Point)
	for _, point := range points {
		groups[point.VehicleID] = append(groups[point.VehicleID], point)
	}

	vehicles := make([]string, 0, len(groups))
	for vehicleID := range groups {
		vehicles = append(vehicles, vehicleID)
	}
	sort.Strings(vehicles)

	trips := make([]model.Trip, 0, len(vehicles))
	allEvents := make([]model.Event, 0)

	for _, vehicleID := range vehicles {
		vehiclePoints := groups[vehicleID]
		sort.Slice(vehiclePoints, func(i, j int) bool {
			return vehiclePoints[i].TS.Before(vehiclePoints[j].TS)
		})
		if len(vehiclePoints) < 2 {
			continue
		}

		routeID := vehiclePoints[0].RouteID
		route, ok := routeByID[routeID]
		if !ok {
			route = nearestRoute(routes, vehiclePoints[0])
			routeID = route.ID
		}
		if route.ID == "" || len(route.Geometry) < 2 {
			continue
		}

		trip, events := checkTrip(scenarioID, route, vehicleID, vehiclePoints, cfg)
		trips = append(trips, trip)
		allEvents = append(allEvents, events...)
	}

	quality := matchQuality(scenarioID, groundTruth, allEvents)
	return trips, allEvents, quality
}

func checkTrip(scenarioID string, route model.Route, vehicleID string, points []model.Point, cfg Config) (model.Trip, []model.Event) {
	clean, outliers := filterOutliers(points)
	events := make([]model.Event, 0)
	reasons := make([]string, 0)
	critical := false

	trip := model.Trip{
		ID:         "trip_" + scenarioID + "_" + vehicleID,
		ScenarioID: scenarioID,
		RouteID:    route.ID,
		VehicleID:  vehicleID,
		Verdict:    "pass",
		Reasons:    reasons,
		Events:     events,
	}
	if len(clean) < 2 {
		trip.Verdict = "fail"
		trip.Reasons = []string{"Недостаточно данных для проверки рейса"}
		return trip, events
	}

	routePoints := toGeo(route.Geometry)
	trip.ActualStart = clean[0].TS
	trip.ActualEnd = clean[len(clean)-1].TS
	trip.ScheduledStart = clean[0].TS

	// 1. Deviation.
	deviationEvents, hasCriticalDeviation := detectDeviations(vehicleID, routePoints, clean, cfg)
	if len(deviationEvents) > 0 {
		events = append(events, deviationEvents...)
		if hasCriticalDeviation {
			critical = true
			maxDistance := deviationEvents[0].MaxDistanceM
			for _, event := range deviationEvents {
				if event.MaxDistanceM > maxDistance {
					maxDistance = event.MaxDistanceM
				}
			}
			reasons = append(reasons, fmt.Sprintf(
				"Сход с маршрута: %.0f м, %d эпизод(ов)",
				maxDistance, len(deviationEvents),
			))
		}
	}

	// 2. GPS loss.
	gpsEvents := detectGPSLoss(vehicleID, clean, cfg)
	for _, event := range gpsEvents {
		events = append(events, event)
		if event.Severity == "critical" {
			critical = true
			reasons = append(reasons, fmt.Sprintf("Потеря GPS: %d с", event.DurationS))
		}
	}

	// 3. Outliers: only a consecutive run of more than three points is an
	// event. A single bad fix must not become a route deviation.
	for _, run := range outlierRuns(outliers) {
		if len(run) <= 3 {
			continue
		}
		event := model.Event{
			Type:         "outlier",
			Cause:        "gps_outlier",
			VehicleID:    vehicleID,
			StartTS:      run[0].TS,
			EndTS:        run[len(run)-1].TS,
			DurationS:    int(run[len(run)-1].TS.Sub(run[0].TS).Seconds()),
			Severity:     "warning",
			Detected:     true,
			GroundTruth:  false,
			Explanation:  fmt.Sprintf("Выбросы координат: %d точек подряд, исключены из расчёта", len(run)),
			MaxDistanceM: 0,
		}
		events = append(events, event)
	}

	// 4. Stops and schedule.
	stops := append([]model.Stop(nil), route.Stops...)
	sort.Slice(stops, func(i, j int) bool { return stops[i].Seq < stops[j].Seq })
	// A bus may enter the route mid-way. Derive the schedule base from the
	// first stop it actually passes instead of assuming it started at stop #1.
	scheduleBase := trip.ScheduledStart
	for _, stop := range stops {
		if actual, found := firstPass(clean, stop, cfg.StopRadiusM); found {
			scheduleBase = actual.Add(-time.Duration(stop.ScheduledOffsetS) * time.Second)
			break
		}
	}
	trip.ScheduledStart = scheduleBase
	passes := make([]stopPass, 0, len(stops))
	cursor := 0
	passed := 0
	missed := 0
	onTime := 0
	var delaySum float64
	firstDelay := time.Time{}
	lastDelay := time.Time{}

	for _, stop := range stops {
		actual, next, found := firstPassFrom(clean, stop, cfg.StopRadiusM, cursor)
		if !found {
			missed++
			continue
		}
		cursor = next
		passed++
		passes = append(passes, stopPass{stop: stop, at: actual})
		planned := scheduleBase.Add(time.Duration(stop.ScheduledOffsetS) * time.Second)
		delay := actual.Sub(planned).Seconds()
		delaySum += delay
		if delay >= -float64(cfg.ScheduleEarlyS) && delay <= float64(cfg.ScheduleToleranceS) {
			onTime++
		}
		if delay > float64(cfg.ScheduleToleranceS) {
			if firstDelay.IsZero() {
				firstDelay = actual
			}
			lastDelay = actual
		}
	}

	totalStops := passed + missed
	metrics := model.TripMetrics{
		StopsPassedPct: 0,
		AvgDelayS:      0,
		EventsCount:    len(events),
	}
	if totalStops > 0 {
		metrics.StopsPassedPct = float64(passed) / float64(totalStops) * 100
		metrics.OnTimePct = float64(onTime) / float64(totalStops) * 100
	}
	if passed > 0 {
		metrics.AvgDelayS = delaySum / float64(passed)
	}
	if len(deviationEvents) > 0 {
		metrics.MaxDeviationM = deviationEvents[0].MaxDistanceM
		for _, event := range deviationEvents {
			if event.MaxDistanceM > metrics.MaxDeviationM {
				metrics.MaxDeviationM = event.MaxDistanceM
			}
		}
	}

	if missed > 0 && float64(missed)/float64(totalStops) > 0.10 {
		critical = true
		reasons = append(reasons, fmt.Sprintf("Пропущено остановок: %d из %d", missed, totalStops))
	}

	// A delay caused by a deviation or a GPS gap is a consequence, not a
	// separate violation: keep one root-cause event per trip.
	if !critical && (metrics.AvgDelayS > 300 || (totalStops > 0 && metrics.OnTimePct < 70)) {
		critical = true
		offSchedule := 100 - metrics.OnTimePct
		// Name the rule that actually fired. "Среднее опоздание 3.6 мин" alone
		// looks inconsistent with the 5-minute threshold, while the real trigger
		// was the share of stops outside the tolerance.
		if metrics.AvgDelayS > 300 {
			reasons = append(reasons, fmt.Sprintf(
				"Нарушение графика: среднее опоздание %.1f мин (порог 5 мин), %.0f%% остановок вне допуска",
				metrics.AvgDelayS/60, offSchedule,
			))
		} else {
			reasons = append(reasons, fmt.Sprintf(
				"Нарушение графика: %.0f%% остановок вне допуска (порог 30%%), среднее опоздание %.1f мин",
				offSchedule, metrics.AvgDelayS/60,
			))
		}
		if !firstDelay.IsZero() {
			events = append(events, model.Event{
				Type:        "delay",
				Cause:       "schedule",
				VehicleID:   vehicleID,
				StartTS:     firstDelay,
				EndTS:       lastDelay,
				DurationS:   int(lastDelay.Sub(firstDelay).Seconds()),
				Severity:    "critical",
				Detected:    true,
				Explanation: fmt.Sprintf("Опоздание на остановках, среднее %.1f мин", metrics.AvgDelayS/60),
			})
		}
	}

	// Explainability: every event carries the stretch between stops where it
	// happened and the rule threshold that triggered it, so the card can show
	// "rule, threshold, fact and segment" instead of an unexplained number.
	for i := range events {
		events[i].Segment = attachSegment(events[i].Segment, passes, events[i].StartTS)
		events[i].Evidence = attachThresholds(events[i].Evidence, cfg, events[i].Type)
	}

	if !critical {
		reasons = append(reasons, "Критичных нарушений нет")
		trip.Verdict = "pass"
	} else {
		trip.Verdict = "fail"
	}

	metrics.EventsCount = len(events)
	trip.Metrics = metrics
	trip.Reasons = reasons
	trip.Events = events
	return trip, events
}

func detectDeviations(vehicleID string, route []geo.Pt, points []model.Point, cfg Config) ([]model.Event, bool) {
	active := false
	var start time.Time
	var maxDistance float64
	var segment int
	var entrySegment int
	var travelled float64
	var last geo.Pt
	cumulative := geo.CumulativeLengths(route)
	critical := false
	results := make([]model.Event, 0)

	closeEvent := func(end time.Time, exitSegment int) {
		if !active {
			return
		}
		duration := int(end.Sub(start).Seconds())
		if duration >= cfg.DeviationMinDurationS {
			// A shortcut covers less ground than the route stretch it skips;
			// a detour (a loop, a turn-around, a parallel street) covers more.
			cause := "detour"
			routeGap := math.Abs(cumulativeAt(cumulative, exitSegment) - cumulativeAt(cumulative, entrySegment))
			if routeGap > 0 && travelled < routeGap*0.9 {
				cause = "shortcut"
			}
			event := model.Event{
				Type:         "deviation",
				VehicleID:    vehicleID,
				StartTS:      start,
				EndTS:        end,
				DurationS:    duration,
				MaxDistanceM: maxDistance,
				Cause:        cause,
				Segment:      map[string]any{"segment_index": segment},
				Severity:     "warning",
				Detected:     true,
				Explanation:  fmt.Sprintf("Отклонение от трассы до %.0f м в течение %d с", maxDistance, duration),
			}
			if maxDistance > 200 || duration > 120 {
				event.Severity = "critical"
				critical = true
			}
			results = append(results, event)
		}
		active = false
	}

	for _, point := range points {
		position := geo.Pt{Lon: point.Lon, Lat: point.Lat}
		distance, segmentIndex := geo.DistanceToRouteMeters(route, position)
		if distance > cfg.DeviationThresholdM {
			if !active {
				active = true
				start = point.TS
				maxDistance = distance
				segment = segmentIndex
				entrySegment = segmentIndex
				travelled = 0
				last = position
			} else {
				travelled += geo.HaversineMeters(last, position)
				last = position
			}
			if distance > maxDistance {
				maxDistance = distance
			}
		} else if active && distance < cfg.DeviationThresholdM/2 {
			closeEvent(point.TS, segmentIndex)
		}
	}
	if active {
		closeEvent(points[len(points)-1].TS, entrySegment)
	}
	return results, critical
}

func detectGPSLoss(vehicleID string, points []model.Point, cfg Config) []model.Event {
	events := make([]model.Event, 0)
	for i := 1; i < len(points); i++ {
		gap := int(points[i].TS.Sub(points[i-1].TS).Seconds())
		if gap <= cfg.GPSGapS {
			continue
		}
		event := model.Event{
			Type:        "gps_loss",
			Cause:       "gps_gap",
			VehicleID:   vehicleID,
			StartTS:     points[i-1].TS,
			EndTS:       points[i].TS,
			DurationS:   gap,
			Severity:    "warning",
			Detected:    true,
			Explanation: fmt.Sprintf("Разрыв GPS %d с", gap),
		}
		if gap > 300 {
			event.Severity = "critical"
		}
		events = append(events, event)
	}
	return events
}

func filterOutliers(points []model.Point) ([]model.Point, []model.Point) {
	clean := make([]model.Point, 0, len(points))
	outliers := make([]model.Point, 0)
	var previous *model.Point
	previousWasOutlier := false
	for i := range points {
		point := points[i]
		isOutlier := point.Outlier
		if previous != nil && !previousWasOutlier {
			dt := point.TS.Sub(previous.TS).Seconds()
			if dt > 0 {
				distance := geo.HaversineMeters(
					geo.Pt{Lon: previous.Lon, Lat: previous.Lat},
					geo.Pt{Lon: point.Lon, Lat: point.Lat},
				)
				speedKMH := distance / dt * 3.6
				if speedKMH > 120 {
					isOutlier = true
				}
			}
		}
		copyPoint := point
		previous = &copyPoint
		if isOutlier {
			outliers = append(outliers, point)
			previousWasOutlier = true
			continue
		}
		clean = append(clean, point)
		previousWasOutlier = false
	}
	return clean, outliers
}

func outlierRuns(points []model.Point) [][]model.Point {
	if len(points) == 0 {
		return nil
	}
	sorted := append([]model.Point(nil), points...)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].TS.Before(sorted[j].TS)
	})
	runs := [][]model.Point{{sorted[0]}}
	for i := 1; i < len(sorted); i++ {
		if sorted[i].TS.Sub(sorted[i-1].TS) <= 15*time.Second {
			runs[len(runs)-1] = append(runs[len(runs)-1], sorted[i])
			continue
		}
		runs = append(runs, []model.Point{sorted[i]})
	}
	return runs
}

// firstPassFrom finds the first point at or after `from` within the radius and
// returns its index, so stops are matched strictly in route order. Without this
// a loop route matches its terminal stops while the bus is still at the depot
// on the first lap, and every later stop looks tens of minutes early.
func firstPassFrom(points []model.Point, stop model.Stop, radiusM float64, from int) (time.Time, int, bool) {
	stopPoint := geo.Pt{Lon: stop.Lon, Lat: stop.Lat}
	for i := from; i < len(points); i++ {
		if geo.HaversineMeters(stopPoint, geo.Pt{Lon: points[i].Lon, Lat: points[i].Lat}) <= radiusM {
			return points[i].TS, i, true
		}
	}
	return time.Time{}, from, false
}

func firstPass(points []model.Point, stop model.Stop, radiusM float64) (time.Time, bool) {
	stopPoint := geo.Pt{Lon: stop.Lon, Lat: stop.Lat}
	for _, point := range points {
		if geo.HaversineMeters(stopPoint, geo.Pt{Lon: point.Lon, Lat: point.Lat}) <= radiusM {
			return point.TS, true
		}
	}
	return time.Time{}, false
}

func nearestRoute(routes []model.Route, point model.Point) model.Route {
	bestDistance := math.Inf(1)
	var best model.Route
	for _, route := range routes {
		if len(route.Geometry) < 2 {
			continue
		}
		distance, _ := geo.DistanceToRouteMeters(toGeo(route.Geometry), geo.Pt{Lon: point.Lon, Lat: point.Lat})
		if distance < bestDistance {
			bestDistance = distance
			best = route
		}
	}
	return best
}

func matchQuality(scenarioID string, groundTruth, detected []model.Event) model.Quality {
	detectable := make([]model.Event, 0, len(groundTruth))
	for _, truth := range groundTruth {
		if truth.VisualOnly {
			continue
		}
		detectable = append(detectable, truth)
	}

	used := make([]bool, len(detected))
	matched := 0
	for _, truth := range detectable {
		for index, event := range detected {
			if used[index] || event.Type != truth.Type || event.VehicleID != truth.VehicleID {
				continue
			}
			if overlaps(event, truth) {
				used[index] = true
				matched++
				break
			}
		}
	}

	falsePositives := 0
	for _, isUsed := range used {
		if !isUsed {
			falsePositives++
		}
	}

	precision := 0.0
	if len(detected) > 0 {
		precision = float64(matched) / float64(len(detected))
	}
	recall := 0.0
	if len(detectable) > 0 {
		recall = float64(matched) / float64(len(detectable))
	}
	f1 := 0.0
	if precision+recall > 0 {
		f1 = 2 * precision * recall / (precision + recall)
	}

	return model.Quality{
		ScenarioID:     scenarioID,
		Precision:      precision,
		Recall:         recall,
		F1:             f1,
		Matched:        matched,
		Missed:         len(detectable) - matched,
		FalsePositives: falsePositives,
		GroundTruth:    len(detectable),
		Detected:       len(detected),
	}
}

func overlaps(detected, truth model.Event) bool {
	window := 2 * time.Minute
	return !detected.EndTS.Before(truth.StartTS.Add(-window)) && !detected.StartTS.After(truth.EndTS.Add(window))
}

// cumulativeAt returns the route distance at a segment index, clamped to the
// polyline so a bad index can never panic.
func cumulativeAt(cumulative []float64, segment int) float64 {
	if len(cumulative) == 0 {
		return 0
	}
	if segment < 0 {
		return cumulative[0]
	}
	if segment >= len(cumulative) {
		return cumulative[len(cumulative)-1]
	}
	return cumulative[segment]
}

func toGeo(pairs [][2]float64) []geo.Pt {
	result := make([]geo.Pt, 0, len(pairs))
	for _, pair := range pairs {
		result = append(result, geo.Pt{Lon: pair[0], Lat: pair[1]})
	}
	return result
}

// stopPass is a stop the vehicle actually reached, with the time of the first
// hit. It is used to describe where an event happened in human terms.
type stopPass struct {
	stop model.Stop
	at   time.Time
}

// attachSegment adds the stop-to-stop stretch that contains the event start.
func attachSegment(segment map[string]any, passes []stopPass, at time.Time) map[string]any {
	if len(passes) == 0 {
		return segment
	}
	if segment == nil {
		segment = make(map[string]any, 4)
	}
	first := passes[0]
	if at.Before(first.at) || len(passes) == 1 {
		segment["from_stop"] = first.stop.Name
		segment["from_seq"] = first.stop.Seq
		return segment
	}
	for i := 0; i < len(passes)-1; i++ {
		if !at.After(passes[i+1].at) {
			segment["from_stop"] = passes[i].stop.Name
			segment["from_seq"] = passes[i].stop.Seq
			segment["to_stop"] = passes[i+1].stop.Name
			segment["to_seq"] = passes[i+1].stop.Seq
			return segment
		}
	}
	last := passes[len(passes)-1]
	segment["from_stop"] = last.stop.Name
	segment["from_seq"] = last.stop.Seq
	return segment
}

// attachThresholds records the rule limits that produced the event, so the UI
// can explain a verdict instead of showing a bare number.
func attachThresholds(evidence map[string]any, cfg Config, eventType string) map[string]any {
	if evidence == nil {
		evidence = make(map[string]any, 2)
	}
	switch eventType {
	case "deviation":
		evidence["threshold_m"] = cfg.DeviationThresholdM
		evidence["min_duration_s"] = cfg.DeviationMinDurationS
	case "gps_loss":
		evidence["gap_threshold_s"] = cfg.GPSGapS
	case "delay":
		evidence["tolerance_s"] = cfg.ScheduleToleranceS
		evidence["early_s"] = cfg.ScheduleEarlyS
	case "missed_stop":
		evidence["radius_m"] = cfg.StopRadiusM
	}
	return evidence
}
