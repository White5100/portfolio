package checker

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/routeproof/server/internal/geo"
	"github.com/routeproof/server/internal/model"
)

type Config struct {
	DeviationThresholdM   float64
	DeviationMinDurationS int
	GPSGapS               int
	StopRadiusM           float64
	ControlPointRadiusM   float64
	ScheduleToleranceS    int
	ScheduleEarlyS        int
	StopsThresholdPct     float64
	ControlPointsEnabled  bool
	StopsEnabled          bool
	CombineMode           string
	CriticalStopS         int
}

// DefaultConfig matches the customer's acceptance rules: a deviation over
// 100 m fails the trip, stops count from a 200 m radius, lateness up to 15 min
// and early arrival up to 10 min are allowed, at least 50% of stops are
// required, and the two criteria are combined with OR.
func DefaultConfig() Config {
	return Config{
		DeviationThresholdM:   100,
		DeviationMinDurationS: 30,
		GPSGapS:               120,
		StopRadiusM:           200,
		ControlPointRadiusM:   100,
		ScheduleToleranceS:    900,
		ScheduleEarlyS:        600,
		StopsThresholdPct:     50,
		ControlPointsEnabled:  true,
		StopsEnabled:          true,
		CombineMode:           "or",
		CriticalStopS:         600,
	}
}

// normalized keeps a partial or hand-built config from producing nonsense:
// unknown combine modes fall back to OR, percentages stay in 0..100.
func (c Config) normalized() Config {
	if c.CombineMode != "and" {
		c.CombineMode = "or"
	}
	if c.StopsThresholdPct < 0 {
		c.StopsThresholdPct = 0
	}
	if c.StopsThresholdPct > 100 {
		c.StopsThresholdPct = 100
	}
	if c.DeviationThresholdM <= 0 {
		c.DeviationThresholdM = DefaultConfig().DeviationThresholdM
	}
	if c.StopRadiusM <= 0 {
		c.StopRadiusM = DefaultConfig().StopRadiusM
	}
	if c.ControlPointRadiusM <= 0 {
		c.ControlPointRadiusM = DefaultConfig().ControlPointRadiusM
	}
	if c.ScheduleToleranceS < 0 {
		c.ScheduleToleranceS = DefaultConfig().ScheduleToleranceS
	}
	if c.ScheduleEarlyS < 0 {
		c.ScheduleEarlyS = 0
	}
	if c.CriticalStopS <= 0 {
		c.CriticalStopS = DefaultConfig().CriticalStopS
	}
	return c
}

func (c Config) inTime(delayS float64) bool {
	return delayS >= -float64(c.ScheduleEarlyS) && delayS <= float64(c.ScheduleToleranceS)
}

// Check runs the route checker over all vehicles in a scenario.
func Check(scenarioID string, routes []model.Route, points []model.Point, groundTruth []model.Event, cfg Config) ([]model.Trip, []model.Event, model.Quality) {
	routeByID := make(map[string]model.Route, len(routes))
	for _, route := range routes {
		routeByID[route.ID] = route
	}

	type groupKey struct {
		vehicle string
		trip    string
	}
	groups := make(map[groupKey][]model.Point)
	for _, point := range points {
		key := groupKey{vehicle: point.VehicleID, trip: point.TripID}
		groups[key] = append(groups[key], point)
	}

	keys := make([]groupKey, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].vehicle != keys[j].vehicle {
			return keys[i].vehicle < keys[j].vehicle
		}
		return keys[i].trip < keys[j].trip
	})

	trips := make([]model.Trip, 0, len(keys))
	allEvents := make([]model.Event, 0)

	for _, key := range keys {
		vehiclePoints := groups[key]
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

		trip, events := checkTrip(scenarioID, route, key.vehicle, key.trip, vehiclePoints, cfg)
		trips = append(trips, trip)
		allEvents = append(allEvents, events...)
	}

	quality := matchQuality(scenarioID, groundTruth, allEvents)
	return trips, allEvents, quality
}

func checkTrip(scenarioID string, route model.Route, vehicleID, tripKey string, points []model.Point, cfg Config) (model.Trip, []model.Event) {
	cfg = cfg.normalized()
	tripID := "trip_" + scenarioID + "_" + vehicleID
	if tripKey != "" {
		tripID += "_" + sanitizeID(tripKey)
	}
	routePoints := toGeo(route.Geometry)
	clean, outliers := filterOutliers(points, bboxForRoute(routePoints, 0.1))
	events := make([]model.Event, 0)
	reasons := make([]string, 0)

	trip := model.Trip{
		ID:         tripID,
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

	trip.ActualStart = clean[0].TS
	trip.ActualEnd = clean[len(clean)-1].TS
	trip.ScheduledStart = clean[0].TS

	projector := geo.NewProjector(routePoints)
	loop := geo.HaversineMeters(routePoints[0], routePoints[len(routePoints)-1]) < 50
	projections := projectTrack(projector, clean, routePoints, loop)

	// 1. Deviation. The customer's rule is a hard fail, independent of the
	// control-point/stop combination: a trip that leaves the planned geometry
	// by more than the allowed distance is not accepted.
	deviationEvents, _ := detectDeviations(vehicleID, routePoints, clean, cfg)
	events = append(events, deviationEvents...)
	maxDeviation := 0.0
	for _, event := range deviationEvents {
		if event.MaxDistanceM > maxDeviation {
			maxDeviation = event.MaxDistanceM
		}
	}
	deviationCheck := model.RuleCheck{
		Enabled:    true,
		Applicable: true,
		OK:         len(deviationEvents) == 0,
		Threshold:  cfg.DeviationThresholdM,
		Actual:     maxDeviation,
	}
	if len(deviationEvents) > 0 {
		deviationCheck.Violations = []string{fmt.Sprintf(
			"Сход с маршрута: %.0f м (порог %.0f м), %d эпизод(ов)",
			maxDeviation, cfg.DeviationThresholdM, len(deviationEvents),
		)}
	}

	// 2. GPS loss is an event, not a verdict criterion: the customer's rules
	// only fail a trip on deviations and the chosen stop/checkpoint criteria.
	// Detect gaps on the raw track: points removed as outliers are present in
	// the feed, so filtering them must not turn a burst into a fake GPS loss.
	gpsEvents := detectGPSLoss(vehicleID, points, cfg)
	events = append(events, gpsEvents...)

	// 3. Outliers: only a consecutive run of more than three points is an
	// event. A single bad fix must not become a route deviation.
	for _, run := range outlierRuns(outliers) {
		if len(run) <= 3 {
			continue
		}
		events = append(events, model.Event{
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
		})
	}

	// 3a. Критическая остановка: длительная стоянка вне остановки — поломка.
	// Это самостоятельный отказ, независимо от критериев A/B/C.
	criticalStopEvents := detectCriticalStops(vehicleID, route.Stops, clean, cfg)
	if len(criticalStopEvents) > 0 {
		events = append(events, criticalStopEvents...)
	}

	// 4. Stops, their times and the schedule base. A bus may enter the route
	// mid-way, so the schedule is anchored to the first stop it actually
	// passes instead of assuming it started at stop #1.
	stops := append([]model.Stop(nil), route.Stops...)
	sort.Slice(stops, func(i, j int) bool { return stops[i].Seq < stops[j].Seq })
	scheduleBase := trip.ScheduledStart
	previousTarget := 0.0
	for i, stop := range stops {
		point := geo.Pt{Lon: stop.Lon, Lat: stop.Lat}
		stopAlong := routeAlong(projector, point, routePoints[0], routePoints[len(routePoints)-1], previousTarget, i == 0, i == len(stops)-1, cfg.StopRadiusM)
		previousTarget = stopAlong
		if actual, _, _, found := firstPassByProgress(clean, projections, stopAlong, 0, cfg.StopRadiusM, 0); found {
			scheduleBase = actual.Add(-time.Duration(stop.ScheduledOffsetS) * time.Second)
			break
		}
	}
	trip.ScheduledStart = scheduleBase

	passes := make([]stopPass, 0, len(stops))
	cursor := 0
	cursorAlong := 0.0
	previousTarget = 0.0
	passed := 0
	onTime := 0
	var delaySum float64
	outside := make([]stopDelay, 0)
	late := make([]stopDelay, 0)
	early := make([]stopDelay, 0)
	for i, stop := range stops {
		point := geo.Pt{Lon: stop.Lon, Lat: stop.Lat}
		stopAlong := routeAlong(projector, point, routePoints[0], routePoints[len(routePoints)-1], previousTarget, i == 0, i == len(stops)-1, cfg.StopRadiusM)
		previousTarget = stopAlong
		actual, next, along, found := firstPassByProgress(clean, projections, stopAlong, cursorAlong, cfg.StopRadiusM, cursor)
		if !found {
			continue
		}
		cursor, cursorAlong = next, along
		passed++
		passes = append(passes, stopPass{stop: stop, at: actual})
		planned := scheduleBase.Add(time.Duration(stop.ScheduledOffsetS) * time.Second)
		delay := actual.Sub(planned).Seconds()
		delaySum += delay
		if cfg.inTime(delay) {
			onTime++
			continue
		}
		item := stopDelay{name: stop.Name, at: actual, delayS: delay}
		outside = append(outside, item)
		if delay > float64(cfg.ScheduleToleranceS) {
			late = append(late, item)
		} else {
			early = append(early, item)
		}
	}

	totalStops := len(stops)
	metrics := model.TripMetrics{
		StopsPassed: passed,
		StopsTotal:  totalStops,
		StopsInTime: onTime,
	}
	if totalStops > 0 {
		metrics.StopsPassedPct = float64(passed) / float64(totalStops) * 100
		metrics.OnTimePct = float64(onTime) / float64(totalStops) * 100
	}
	if passed > 0 {
		metrics.AvgDelayS = delaySum / float64(passed)
	}
	metrics.MaxDeviationM = maxDeviation

	stopsCheck := model.RuleCheck{
		Enabled:   cfg.StopsEnabled,
		Total:     totalStops,
		Passed:    passed,
		InTime:    onTime,
		Threshold: cfg.StopsThresholdPct,
		Actual:    metrics.StopsPassedPct,
	}
	if cfg.StopsEnabled && totalStops > 0 {
		stopsCheck.Applicable = true
		stopsCheck.OK = metrics.StopsPassedPct >= cfg.StopsThresholdPct && onTime == passed
		if !stopsCheck.OK {
			if metrics.StopsPassedPct < cfg.StopsThresholdPct {
				stopsCheck.Violations = append(stopsCheck.Violations, fmt.Sprintf(
					"Пройдено %.0f%% остановок при пороге %.0f%%",
					metrics.StopsPassedPct, cfg.StopsThresholdPct,
				))
			}
			stopsCheck.Violations = append(stopsCheck.Violations, formatStopDelays(outside, cfg)...)
		}
	}

	// 5. Control points are user-defined and checked in route order with the
	// same radius and time window as stops.
	controlPoints := append([]model.ControlPoint(nil), route.ControlPoints...)
	sort.Slice(controlPoints, func(i, j int) bool { return controlPoints[i].Seq < controlPoints[j].Seq })
	controlCheck := model.RuleCheck{
		Enabled: cfg.ControlPointsEnabled,
		Total:   len(controlPoints),
	}
	if cfg.ControlPointsEnabled && len(controlPoints) > 0 {
		controlCheck.Applicable = true
		cpCursor := 0
		cpAlong := 0.0
		cpTarget := 0.0
		for _, cp := range controlPoints {
			targetAlong := routeAlong(projector, geo.Pt{Lon: cp.Lon, Lat: cp.Lat}, routePoints[0], routePoints[len(routePoints)-1], cpTarget, false, false, cfg.ControlPointRadiusM)
			cpTarget = targetAlong
			actual, next, along, found := firstPassByProgress(clean, projections, targetAlong, cpAlong, cfg.ControlPointRadiusM, cpCursor)
			if !found {
				controlCheck.Violations = append(controlCheck.Violations, fmt.Sprintf("КП «%s» не пройден", cp.Name))
				continue
			}
			cpCursor, cpAlong = next, along
			controlCheck.Passed++
			planned := scheduleBase.Add(time.Duration(cp.ScheduledOffsetS) * time.Second)
			delay := actual.Sub(planned).Seconds()
			if cfg.inTime(delay) {
				controlCheck.InTime++
			} else {
				controlCheck.Violations = append(controlCheck.Violations, fmt.Sprintf(
					"КП «%s»: %s (допуск −%d/+%d мин)",
					cp.Name, formatDelay(delay), cfg.ScheduleEarlyS/60, cfg.ScheduleToleranceS/60,
				))
			}
		}
		controlCheck.OK = controlCheck.Passed == controlCheck.Total && controlCheck.InTime == controlCheck.Total
	}

	// 6. Combine the enabled criteria. OR is the customer's default: a trip is
	// accepted if at least one criterion is met. Deviation still wins over both.
	verdict := combineChecks(deviationCheck, controlCheck, stopsCheck, cfg.CombineMode)
	if len(criticalStopEvents) > 0 {
		verdict = false
	}

	reasons = append(reasons, verdictReasons(deviationCheck, controlCheck, stopsCheck, cfg.CombineMode, verdict)...)
	if len(criticalStopEvents) > 0 {
		reasons = append(reasons, fmt.Sprintf(
			"Критическая остановка: %.0f мин вне остановки",
			float64(criticalStopEvents[0].DurationS)/60,
		))
	}

	// Schedule events are emitted per direction: lateness and early arrival are
	// different violations and the ground truth distinguishes them. Severity
	// follows the verdict: an outside-window stop that did not fail the trip is
	// a warning, not a critical failure.
	emitScheduleEvent := func(kind string, items []stopDelay) {
		if len(items) == 0 {
			return
		}
		severity := "warning"
		if !verdict {
			severity = "critical"
		}
		explanation := fmt.Sprintf(
			"Опоздание: %d остановок вне допуска (допуск +%d мин), максимум %s",
			len(items), cfg.ScheduleToleranceS/60, formatDelay(worstDelay(items)),
		)
		if kind == "early" {
			explanation = fmt.Sprintf(
				"Опережение: %d остановок вне допуска (допуск −%d мин), максимум %s",
				len(items), cfg.ScheduleEarlyS/60, formatDelay(worstDelay(items)),
			)
		}
		events = append(events, model.Event{
			Type:        kind,
			Cause:       "schedule",
			VehicleID:   vehicleID,
			StartTS:     items[0].at,
			EndTS:       items[len(items)-1].at,
			DurationS:   int(items[len(items)-1].at.Sub(items[0].at).Seconds()),
			Severity:    severity,
			Detected:    true,
			Explanation: explanation,
		})
	}
	emitScheduleEvent("delay", late)
	emitScheduleEvent("early", early)

	// Explainability: every event carries the stretch between stops where it
	// happened and the rule threshold that triggered it.
	for i := range events {
		events[i].TripID = trip.ID
		events[i].Segment = attachSegment(events[i].Segment, passes, events[i].StartTS)
		events[i].Evidence = attachThresholds(events[i].Evidence, cfg, events[i].Type)
	}

	if verdict {
		trip.Verdict = "pass"
	} else {
		trip.Verdict = "fail"
	}
	metrics.EventsCount = len(events)
	trip.Metrics = metrics
	trip.Reasons = reasons
	trip.Events = events
	trip.Rules = &model.VerdictRules{
		Combine:             cfg.CombineMode,
		EarlyToleranceS:     cfg.ScheduleEarlyS,
		LateToleranceS:      cfg.ScheduleToleranceS,
		StopRadiusM:         cfg.StopRadiusM,
		ControlPointRadiusM: cfg.ControlPointRadiusM,
		Deviation:           deviationCheck,
		ControlPoints:       controlCheck,
		Stops:               stopsCheck,
	}
	return trip, events
}

// stopDelay is a passed stop whose time is outside the allowed window.
type stopDelay struct {
	name   string
	at     time.Time
	delayS float64
}

func formatStopDelays(items []stopDelay, cfg Config) []string {
	const limit = 3
	result := make([]string, 0, limit+1)
	for i, item := range items {
		if i == limit {
			result = append(result, fmt.Sprintf("и ещё %d остановок вне допуска", len(items)-limit))
			break
		}
		result = append(result, fmt.Sprintf(
			"Остановка «%s»: %s (допуск −%d/+%d мин)",
			item.name, formatDelay(item.delayS), cfg.ScheduleEarlyS/60, cfg.ScheduleToleranceS/60,
		))
	}
	return result
}

func worstDelay(items []stopDelay) float64 {
	worst := 0.0
	for _, item := range items {
		if math.Abs(item.delayS) > math.Abs(worst) {
			worst = item.delayS
		}
	}
	return worst
}

func formatDelay(delayS float64) string {
	sign := "+"
	if delayS < 0 {
		sign = "−"
		delayS = -delayS
	}
	minutes := int(delayS) / 60
	seconds := int(delayS) % 60
	if minutes > 0 {
		return fmt.Sprintf("%s%d мин %d с", sign, minutes, seconds)
	}
	return fmt.Sprintf("%s%d с", sign, seconds)
}

func combineChecks(deviation, control, stops model.RuleCheck, mode string) bool {
	applicable := 0
	ok := false
	if control.Applicable {
		applicable++
		ok = control.OK
	}
	if stops.Applicable {
		applicable++
		if applicable == 1 {
			ok = stops.OK
		} else if mode == "and" {
			ok = ok && stops.OK
		} else {
			ok = ok || stops.OK
		}
	}
	if applicable == 0 {
		// Both criteria are disabled: there is nothing to reject the trip for.
		ok = true
	}
	if !deviation.OK {
		return false
	}
	return ok
}

func verdictReasons(deviation, control, stops model.RuleCheck, mode string, verdict bool) []string {
	reasons := make([]string, 0, 8)
	if !deviation.OK {
		reasons = append(reasons, deviation.Violations...)
	}
	if control.Enabled {
		if !control.Applicable {
			reasons = append(reasons, "Критерий А (КП): контрольные пункты не заданы — не применяется")
		} else {
			reasons = append(reasons, fmt.Sprintf(
				"Критерий А (КП): %d/%d пройдены, %d/%d в допуске — %s",
				control.Passed, control.Total, control.InTime, control.Total, okLabel(control.OK),
			))
			if !control.OK {
				reasons = append(reasons, control.Violations...)
			}
		}
	}
	if stops.Enabled {
		if !stops.Applicable {
			reasons = append(reasons, "Критерий Б (остановки): на маршруте нет остановок — не применяется")
		} else {
			reasons = append(reasons, fmt.Sprintf(
				"Критерий Б (остановки): %d/%d (%.0f%%) при пороге %.0f%%, в допуске %d/%d — %s",
				stops.Passed, stops.Total, stops.Actual, stops.Threshold, stops.InTime, stops.Passed, okLabel(stops.OK),
			))
			if !stops.OK {
				reasons = append(reasons, stops.Violations...)
			}
		}
	}
	reasons = append(reasons, outcomeLine(deviation, control, stops, mode, verdict))
	return reasons
}

func outcomeLine(deviation, control, stops model.RuleCheck, mode string, verdict bool) string {
	if !verdict {
		parts := make([]string, 0, 3)
		if !deviation.OK {
			parts = append(parts, "сход с маршрута")
		}
		if control.Applicable && !control.OK {
			parts = append(parts, "критерий А (КП)")
		}
		if stops.Applicable && !stops.OK {
			parts = append(parts, "критерий Б (остановки)")
		}
		if len(parts) == 0 {
			parts = append(parts, "правила зачёта")
		}
		return "Рейс не зачтён: " + strings.Join(parts, "; ")
	}
	parts := make([]string, 0, 2)
	if control.Applicable && control.OK {
		parts = append(parts, "критерий А (КП)")
	}
	if stops.Applicable && stops.OK {
		parts = append(parts, "критерий Б (остановки)")
	}
	if len(parts) == 0 {
		return "Рейс зачтён: критерии остановок и КП отключены"
	}
	suffix := ""
	if control.Applicable && stops.Applicable {
		suffix = fmt.Sprintf(" (правило %s)", combineLabel(mode))
	}
	return "Рейс зачтён: " + strings.Join(parts, " и ") + suffix
}

func okLabel(ok bool) string {
	if ok {
		return "выполнен"
	}
	return "не выполнен"
}

func combineLabel(mode string) string {
	if mode == "and" {
		return "И"
	}
	return "ИЛИ"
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
			if maxDistance > cfg.DeviationThresholdM {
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

// detectCriticalStops ищет длительную стоянку вне остановочного пункта:
// поломку, ДТП или иное ЧП. Короткие остановки на светофорах и в пробках не
// считаются, как и стоянки в радиусе остановки или терминала.
func detectCriticalStops(vehicleID string, stops []model.Stop, points []model.Point, cfg Config) []model.Event {
	if cfg.CriticalStopS <= 0 || len(points) < 2 {
		return nil
	}
	threshold := time.Duration(cfg.CriticalStopS) * time.Second
	results := make([]model.Event, 0)

	hasSpeed := false
	for _, point := range points {
		if point.SpeedKMH > 1 {
			hasSpeed = true
			break
		}
	}

	isStationary := func(index int) bool {
		point := points[index]
		if hasSpeed {
			return point.SpeedKMH <= 2
		}
		if index == 0 {
			return true
		}
		previous := points[index-1]
		distance := geo.HaversineMeters(
			geo.Pt{Lon: previous.Lon, Lat: previous.Lat},
			geo.Pt{Lon: point.Lon, Lat: point.Lat},
		)
		return distance <= 5
	}

	nearestStop := func(point model.Point) float64 {
		best := math.MaxFloat64
		for _, stop := range stops {
			distance := geo.HaversineMeters(
				geo.Pt{Lon: point.Lon, Lat: point.Lat},
				geo.Pt{Lon: stop.Lon, Lat: stop.Lat},
			)
			if distance < best {
				best = distance
			}
		}
		return best
	}

	start := -1
	emit := func(from, to int) {
		if from < 0 || to <= from {
			return
		}
		duration := points[to].TS.Sub(points[from].TS)
		if duration < threshold {
			return
		}
		distanceToStop := nearestStop(points[from])
		if distanceToStop <= cfg.StopRadiusM {
			return
		}
		results = append(results, model.Event{
			Type:        "critical_stop",
			Cause:       "breakdown",
			VehicleID:   vehicleID,
			StartTS:     points[from].TS,
			EndTS:       points[to].TS,
			DurationS:   int(duration.Seconds()),
			Severity:    "critical",
			Detected:    true,
			Explanation: fmt.Sprintf("Критическая остановка: %.0f мин вне остановки", duration.Minutes()),
			Evidence: map[string]any{
				"nearest_stop_m":  math.Round(distanceToStop),
				"critical_stop_s": cfg.CriticalStopS,
			},
		})
	}

	for index := range points {
		if isStationary(index) {
			if start < 0 {
				start = index
			}
			continue
		}
		emit(start, index-1)
		start = -1
	}
	emit(start, len(points)-1)
	return results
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

type outlierBBox struct {
	minLon, minLat, maxLon, maxLat float64
	valid                          bool
}

func bboxForRoute(route []geo.Pt, marginDegrees float64) outlierBBox {
	if len(route) == 0 {
		return outlierBBox{}
	}
	minLon, minLat, maxLon, maxLat := geo.BBox(route)
	return outlierBBox{
		minLon: minLon - marginDegrees,
		minLat: minLat - marginDegrees,
		maxLon: maxLon + marginDegrees,
		maxLat: maxLat + marginDegrees,
		valid:  true,
	}
}

func (b outlierBBox) contains(lon, lat float64) bool {
	if !b.valid {
		return true
	}
	return lon >= b.minLon && lon <= b.maxLon && lat >= b.minLat && lat <= b.maxLat
}

// filterOutliers removes noise and whole teleport bursts. The trusted point is
// not advanced while the track is implausible, so every point of a 25 km burst
// stays an outlier until the track returns to the route. A single bad fix and
// a series of them are therefore handled by the same rule.
func filterOutliers(points []model.Point, box outlierBBox) ([]model.Point, []model.Point) {
	clean := make([]model.Point, 0, len(points))
	outliers := make([]model.Point, 0)
	var trusted *model.Point
	for i := range points {
		point := points[i]
		isOutlier := point.Outlier
		if box.valid && !box.contains(point.Lon, point.Lat) {
			isOutlier = true
		}
		if !isOutlier && trusted != nil {
			dt := point.TS.Sub(trusted.TS).Seconds()
			if dt <= 0 {
				isOutlier = true
			} else {
				distance := geo.HaversineMeters(
					geo.Pt{Lon: trusted.Lon, Lat: trusted.Lat},
					geo.Pt{Lon: point.Lon, Lat: point.Lat},
				)
				// 120 km/h plus 500 m of slack for a noisy fix.
				if distance > 33.4*dt+500 {
					isOutlier = true
				}
			}
		}
		if isOutlier {
			outliers = append(outliers, point)
			continue
		}
		copyPoint := point
		trusted = &copyPoint
		clean = append(clean, point)
	}
	return clean, outliers
}

func sanitizeID(value string) string {
	var builder strings.Builder
	for _, char := range value {
		switch {
		case char >= 'a' && char <= 'z', char >= 'A' && char <= 'Z', char >= '0' && char <= '9':
			builder.WriteRune(char)
		case char == '_' || char == '-':
			builder.WriteRune(char)
		default:
			builder.WriteByte('-')
		}
	}
	result := strings.Trim(builder.String(), "-")
	if result == "" {
		return "trip"
	}
	return result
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
		// The sampling step can be up to 45 s, so a burst of consecutive bad
		// fixes is not always 5 s apart. A minute still separates two bursts.
		if sorted[i].TS.Sub(sorted[i-1].TS) <= 60*time.Second {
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
// routeAlong resolves the progress of a stop or checkpoint. The first and the
// last stop of a loop share coordinates, so the closest-segment projection is
// ambiguous there; the route endpoints decide it unambiguously.
func routeAlong(projector *geo.Projector, point, routeStart, routeEnd geo.Pt, minAlong float64, first, last bool, radiusM float64) float64 {
	if first && geo.HaversineMeters(point, routeStart) <= radiusM {
		return 0
	}
	if last && geo.HaversineMeters(point, routeEnd) <= radiusM {
		return projector.Total()
	}
	if along, ok := projector.AlongFirstWithin(point, minAlong, radiusM); ok {
		return along
	}
	along, _ := projector.ProjectAfter(point, minAlong)
	return along
}

type trackProjection struct {
	along   float64
	lateral float64
}

func projectTrack(projector *geo.Projector, points []model.Point, route []geo.Pt, loop bool) []trackProjection {
	result := make([]trackProjection, len(points))
	total := projector.Total()
	previous := 0.0
	for i, point := range points {
		p := geo.Pt{Lon: point.Lon, Lat: point.Lat}
		window := 300.0
		if i > 0 {
			// 120 km/h is the outlier limit used elsewhere; a GPS gap can
			// legitimately move the bus several kilometres between points, so
			// the window grows with the time step.
			if dt := point.TS.Sub(points[i-1].TS).Seconds(); dt > 0 {
				window = 300 + 33.4*dt
			}
		}
		along, lateral, ok := projector.ProjectWithin(p, previous-50, previous+window)
		if !ok {
			along, lateral = projector.Project(p)
		}
		if loop && len(route) >= 2 && total > 0 {
			// At a loop closure the closest segment is ambiguous: the start and
			// the end are the same place. Choose the branch from the previous
			// point so a first point does not jump to the end of the trip.
			startDistance := geo.HaversineMeters(p, route[0])
			endDistance := geo.HaversineMeters(p, route[len(route)-1])
			if startDistance <= 200 && endDistance <= 200 {
				if i > 0 && result[i-1].along > total/2 {
					along = total
				} else {
					along = 0
				}
			}
		}
		result[i] = trackProjection{along: along, lateral: lateral}
		previous = along
	}
	return result
}

// firstPassByProgress finds the first point inside the radius that is also at
// the right progress along the route. The progress check keeps a loop route
// from matching an outbound stop on the return leg when the two stops are
// physically close.
func firstPassByProgress(points []model.Point, projections []trackProjection, targetAlong, fromAlong, radiusM float64, from int) (time.Time, int, float64, bool) {
	for i := from; i < len(points); i++ {
		current := projections[i]
		if current.along < fromAlong-1 {
			continue
		}
		if current.lateral <= radiusM && math.Abs(current.along-targetAlong) <= radiusM {
			return points[i].TS, i, current.along, true
		}
		if i+1 < len(points) {
			next := projections[i+1]
			// A sparse track (the customer asked for a 5–45 s step) can jump
			// over a stop between two fixes. Interpolate only when at least one
			// fix is close to the route, so a bus that was 300 m away during a
			// deviation does not get the stop for free.
			if current.along < targetAlong && next.along > targetAlong &&
				(current.lateral <= radiusM || next.lateral <= radiusM) {
				span := next.along - current.along
				fraction := 0.0
				if span > 0 {
					fraction = (targetAlong - current.along) / span
				}
				ts := points[i].TS.Add(time.Duration(fraction * float64(points[i+1].TS.Sub(points[i].TS))))
				return ts, i, targetAlong, true
			}
		}
		if current.along > targetAlong+radiusM {
			// The bus has passed the stop without ever entering the radius.
			break
		}
	}
	return time.Time{}, from, fromAlong, false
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
	case "delay", "early":
		evidence["tolerance_s"] = cfg.ScheduleToleranceS
		evidence["early_s"] = cfg.ScheduleEarlyS
		evidence["stop_radius_m"] = cfg.StopRadiusM
	}
	return evidence
}
