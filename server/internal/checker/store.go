package checker

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/routeproof/server/internal/model"
)

type Store struct {
	pool *pgxpool.Pool

	mu         sync.RWMutex
	trips      map[string][]model.Trip
	events     map[string][]model.Event
	quality    map[string]model.Quality
	tripIndex  map[string]model.Trip
	eventIndex map[string][]model.Event
}

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{
		pool:       pool,
		trips:      make(map[string][]model.Trip),
		events:     make(map[string][]model.Event),
		quality:    make(map[string]model.Quality),
		tripIndex:  make(map[string]model.Trip),
		eventIndex: make(map[string][]model.Event),
	}
}

// Load rebuilds trips, events and quality from PostgreSQL after a restart.
// The checker writes them to the database already; without this read-back the
// API would return an empty list until the next scenario is checked.
func (s *Store) Load(ctx context.Context) error {
	if s.pool == nil {
		return nil
	}

	trips := make(map[string][]model.Trip)
	eventsByTrip := make(map[string][]model.Event)
	eventsByScenario := make(map[string][]model.Event)
	scenarioByTrip := make(map[string]string)
	quality := make(map[string]model.Quality)

	rows, err := s.pool.Query(ctx, `
		select id, scenario_id, route_id, vehicle_id,
		       scheduled_start, actual_start, actual_end,
		       verdict, reasons, metrics, rules
		from trips`)
	if err != nil {
		return fmt.Errorf("load trips: %w", err)
	}
	for rows.Next() {
		var trip model.Trip
		var scheduledStart, actualStart, actualEnd pgtype.Timestamptz
		var reasons, metrics, rules []byte
		if err := rows.Scan(
			&trip.ID, &trip.ScenarioID, &trip.RouteID, &trip.VehicleID,
			&scheduledStart, &actualStart, &actualEnd,
			&trip.Verdict, &reasons, &metrics, &rules,
		); err != nil {
			rows.Close()
			return fmt.Errorf("scan trip: %w", err)
		}
		if scheduledStart.Valid {
			trip.ScheduledStart = scheduledStart.Time
		}
		if actualStart.Valid {
			trip.ActualStart = actualStart.Time
		}
		if actualEnd.Valid {
			trip.ActualEnd = actualEnd.Time
		}
		if len(reasons) > 0 {
			if err := json.Unmarshal(reasons, &trip.Reasons); err != nil {
				rows.Close()
				return fmt.Errorf("decode trip %s reasons: %w", trip.ID, err)
			}
		}
		if len(metrics) > 0 {
			if err := json.Unmarshal(metrics, &trip.Metrics); err != nil {
				rows.Close()
				return fmt.Errorf("decode trip %s metrics: %w", trip.ID, err)
			}
		}
		if len(rules) > 0 {
			if err := json.Unmarshal(rules, &trip.Rules); err != nil {
				rows.Close()
				return fmt.Errorf("decode trip %s rules: %w", trip.ID, err)
			}
		}
		trips[trip.ScenarioID] = append(trips[trip.ScenarioID], trip)
		scenarioByTrip[trip.ID] = trip.ScenarioID
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return fmt.Errorf("iterate trips: %w", err)
	}
	rows.Close()

	eventRows, err := s.pool.Query(ctx, `
		select e.trip_id, t.vehicle_id, e.type, e.start_ts, e.end_ts,
		       e.duration_s, e.max_distance_m, e.segment, e.severity,
		       e.detected, e.ground_truth, e.explanation, e.evidence
		from events e
		join trips t on t.id = e.trip_id`)
	if err != nil {
		return fmt.Errorf("load events: %w", err)
	}
	for eventRows.Next() {
		var tripID string
		var startTS, endTS pgtype.Timestamptz
		var durationS pgtype.Int4
		var maxDistanceM pgtype.Float8
		var segment, evidence []byte
		var event model.Event
		if err := eventRows.Scan(
			&tripID, &event.VehicleID, &event.Type, &startTS, &endTS, &durationS, &maxDistanceM,
			&segment, &event.Severity, &event.Detected, &event.GroundTruth,
			&event.Explanation, &evidence,
		); err != nil {
			eventRows.Close()
			return fmt.Errorf("scan event: %w", err)
		}
		event.TripID = tripID
		if startTS.Valid {
			event.StartTS = startTS.Time
		}
		if endTS.Valid {
			event.EndTS = endTS.Time
		}
		if durationS.Valid {
			event.DurationS = int(durationS.Int32)
		}
		if maxDistanceM.Valid {
			event.MaxDistanceM = maxDistanceM.Float64
		}
		if len(segment) > 0 {
			if err := json.Unmarshal(segment, &event.Segment); err != nil {
				eventRows.Close()
				return fmt.Errorf("decode event %s segment: %w", event.Type, err)
			}
		}
		if len(evidence) > 0 {
			if err := json.Unmarshal(evidence, &event.Evidence); err != nil {
				eventRows.Close()
				return fmt.Errorf("decode event %s evidence: %w", event.Type, err)
			}
		}
		scenarioID := scenarioByTrip[tripID]
		eventsByTrip[tripID] = append(eventsByTrip[tripID], event)
		eventsByScenario[scenarioID] = append(eventsByScenario[scenarioID], event)
	}
	if err := eventRows.Err(); err != nil {
		eventRows.Close()
		return fmt.Errorf("iterate events: %w", err)
	}
	eventRows.Close()

	tripIndex := make(map[string]model.Trip)
	for scenarioID, list := range trips {
		for i := range list {
			list[i].Events = eventsByTrip[list[i].ID]
			tripIndex[list[i].ID] = list[i]
		}
		trips[scenarioID] = list
	}

	qualityRows, err := s.pool.Query(ctx, `
		select distinct on (scenario_id)
		       scenario_id, precision, recall, f1, matched, missed,
		       false_positives, ground_truth, detected
		from quality_runs
		order by scenario_id, created_at desc, id desc`)
	if err != nil {
		return fmt.Errorf("load quality: %w", err)
	}
	for qualityRows.Next() {
		var item model.Quality
		if err := qualityRows.Scan(
			&item.ScenarioID, &item.Precision, &item.Recall, &item.F1,
			&item.Matched, &item.Missed, &item.FalsePositives,
			&item.GroundTruth, &item.Detected,
		); err != nil {
			qualityRows.Close()
			return fmt.Errorf("scan quality: %w", err)
		}
		quality[item.ScenarioID] = item
	}
	if err := qualityRows.Err(); err != nil {
		qualityRows.Close()
		return fmt.Errorf("iterate quality: %w", err)
	}
	qualityRows.Close()

	s.mu.Lock()
	s.trips = trips
	s.events = eventsByScenario
	s.quality = quality
	s.tripIndex = tripIndex
	s.eventIndex = eventsByTrip
	s.mu.Unlock()
	return nil
}

func (s *Store) Save(ctx context.Context, scenarioID string, trips []model.Trip, events []model.Event, quality model.Quality) error {
	if s.pool != nil {
		tx, err := s.pool.Begin(ctx)
		if err != nil {
			return fmt.Errorf("begin checker transaction: %w", err)
		}
		defer func() { _ = tx.Rollback(ctx) }()

		if _, err := tx.Exec(ctx, `delete from events where scenario_id = $1`, scenarioID); err != nil {
			return fmt.Errorf("clear events: %w", err)
		}
		if _, err := tx.Exec(ctx, `delete from trips where scenario_id = $1`, scenarioID); err != nil {
			return fmt.Errorf("clear trips: %w", err)
		}
		for _, trip := range trips {
			reasons, _ := json.Marshal(trip.Reasons)
			metrics, _ := json.Marshal(trip.Metrics)
			rules, _ := json.Marshal(trip.Rules)
			if _, err := tx.Exec(ctx, `
				insert into trips (id, scenario_id, route_id, vehicle_id, scheduled_start, actual_start, actual_end, verdict, reasons, metrics, rules)
				values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
				on conflict (id) do update
				set verdict = excluded.verdict,
				    reasons = excluded.reasons,
				    metrics = excluded.metrics,
				    rules = excluded.rules`,
				trip.ID, trip.ScenarioID, trip.RouteID, trip.VehicleID,
				trip.ScheduledStart, trip.ActualStart, trip.ActualEnd,
				trip.Verdict, string(reasons), string(metrics), string(rules),
			); err != nil {
				return fmt.Errorf("save trip %s: %w", trip.ID, err)
			}
		}

		for _, event := range events {
			tripID := eventTripID(scenarioID, event)
			segment, _ := json.Marshal(event.Segment)
			evidence, _ := json.Marshal(event.Evidence)
			if _, err := tx.Exec(ctx, `
				insert into events (scenario_id, trip_id, type, start_ts, end_ts, duration_s, max_distance_m, segment, severity, detected, ground_truth, explanation, evidence)
				values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)`,
				scenarioID, tripID, event.Type, event.StartTS, event.EndTS, event.DurationS,
				event.MaxDistanceM, string(segment), event.Severity, event.Detected,
				event.GroundTruth, event.Explanation, string(evidence),
			); err != nil {
				return fmt.Errorf("save event: %w", err)
			}
		}

		if _, err := tx.Exec(ctx, `
			insert into quality_runs (
				scenario_id, precision, recall, f1, matched, missed,
				false_positives, ground_truth, detected
			)
			values ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
			quality.ScenarioID, quality.Precision, quality.Recall, quality.F1,
			quality.Matched, quality.Missed, quality.FalsePositives,
			quality.GroundTruth, quality.Detected,
		); err != nil {
			return fmt.Errorf("save quality: %w", err)
		}

		if err := tx.Commit(ctx); err != nil {
			return fmt.Errorf("commit checker result: %w", err)
		}
	}

	s.mu.Lock()
	s.trips[scenarioID] = trips
	s.events[scenarioID] = events
	s.quality[scenarioID] = quality
	for _, trip := range trips {
		s.tripIndex[trip.ID] = trip
		s.eventIndex[trip.ID] = nil
	}
	for _, event := range events {
		tripID := eventTripID(scenarioID, event)
		s.eventIndex[tripID] = append(s.eventIndex[tripID], event)
	}
	s.mu.Unlock()
	return nil
}

func eventTripID(scenarioID string, event model.Event) string {
	if event.TripID != "" {
		return event.TripID
	}
	return "trip_" + scenarioID + "_" + event.VehicleID
}

func (s *Store) List(scenarioID string) []model.Trip {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if scenarioID != "" {
		return s.trips[scenarioID]
	}
	result := make([]model.Trip, 0)
	for _, trips := range s.trips {
		result = append(result, trips...)
	}
	return result
}

func (s *Store) Get(id string) (model.Trip, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	trip, ok := s.tripIndex[id]
	return trip, ok
}

func (s *Store) Events(id string) ([]model.Event, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if _, ok := s.tripIndex[id]; !ok {
		return nil, false
	}
	result := append([]model.Event(nil), s.eventIndex[id]...)
	return result, true
}

func (s *Store) Quality(scenarioID string) (model.Quality, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	quality, ok := s.quality[scenarioID]
	return quality, ok
}

// Hotspot — участок между двумя остановками, где чаще всего случаются события.
type Hotspot struct {
	RouteID  string   `json:"route_id"`
	FromSeq  int      `json:"from_seq"`
	ToSeq    int      `json:"to_seq"`
	FromStop string   `json:"from_stop"`
	ToStop   string   `json:"to_stop"`
	Count    int      `json:"count"`
	Critical int      `json:"critical"`
	Types    []string `json:"types"`
}

// Hotspots группирует события сценария по участкам «от остановки к остановке».
// Нужны для тепловой карты проблемных участков.
// segmentInt приводит номер остановки к int. Детектор пишет туда int, а
// события, прочитанные из JSON, приходят как float64 или json.Number —
// агрегатор должен понимать все три варианта.
func segmentInt(value any) (int, bool) {
	switch number := value.(type) {
	case int:
		return number, true
	case int32:
		return int(number), true
	case int64:
		return int(number), true
	case float64:
		return int(number), true
	case json.Number:
		parsed, err := number.Int64()
		if err != nil {
			return 0, false
		}
		return int(parsed), true
	default:
		return 0, false
	}
}

func (s *Store) Hotspots(scenarioID string) []Hotspot {
	s.mu.RLock()
	defer s.mu.RUnlock()

	trips := s.trips[scenarioID]
	if trips == nil {
		return []Hotspot{}
	}

	type key struct {
		route          string
		fromSeq, toSeq int
	}
	order := make([]key, 0)
	index := make(map[key]*Hotspot)
	types := make(map[key]map[string]bool)

	for _, trip := range trips {
		for _, event := range s.eventIndex[trip.ID] {
			if event.Segment == nil {
				continue
			}
			fromSeq, okFrom := segmentInt(event.Segment["from_seq"])
			toSeq, okTo := segmentInt(event.Segment["to_seq"])
			if !okFrom || !okTo {
				continue
			}
			k := key{trip.RouteID, fromSeq, toSeq}
			spot, exists := index[k]
			if !exists {
				fromStop, _ := event.Segment["from_stop"].(string)
				toStop, _ := event.Segment["to_stop"].(string)
				spot = &Hotspot{
					RouteID:  trip.RouteID,
					FromSeq:  fromSeq,
					ToSeq:    toSeq,
					FromStop: fromStop,
					ToStop:   toStop,
				}
				index[k] = spot
				types[k] = make(map[string]bool)
				order = append(order, k)
			}
			spot.Count++
			if event.Severity == "critical" {
				spot.Critical++
			}
			types[k][event.Type] = true
		}
	}

	result := make([]Hotspot, 0, len(order))
	for _, k := range order {
		spot := *index[k]
		spot.Types = make([]string, 0, len(types[k]))
		for t := range types[k] {
			spot.Types = append(spot.Types, t)
		}
		result = append(result, spot)
	}
	return result
}
