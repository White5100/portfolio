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

	mu      sync.RWMutex
	trips   map[string][]model.Trip
	events  map[string][]model.Event
	quality map[string]model.Quality
}

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{
		pool:    pool,
		trips:   make(map[string][]model.Trip),
		events:  make(map[string][]model.Event),
		quality: make(map[string]model.Quality),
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
		       verdict, reasons, metrics
		from trips`)
	if err != nil {
		return fmt.Errorf("load trips: %w", err)
	}
	for rows.Next() {
		var trip model.Trip
		var scheduledStart, actualStart, actualEnd pgtype.Timestamptz
		var reasons, metrics []byte
		if err := rows.Scan(
			&trip.ID, &trip.ScenarioID, &trip.RouteID, &trip.VehicleID,
			&scheduledStart, &actualStart, &actualEnd,
			&trip.Verdict, &reasons, &metrics,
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

	for scenarioID, list := range trips {
		for i := range list {
			list[i].Events = eventsByTrip[list[i].ID]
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
	s.mu.Unlock()
	return nil
}

func (s *Store) Save(ctx context.Context, scenarioID string, trips []model.Trip, events []model.Event, quality model.Quality) error {
	s.mu.Lock()
	s.trips[scenarioID] = trips
	s.events[scenarioID] = events
	s.quality[scenarioID] = quality
	s.mu.Unlock()

	if s.pool == nil {
		return nil
	}
	for _, trip := range trips {
		reasons, _ := json.Marshal(trip.Reasons)
		metrics, _ := json.Marshal(trip.Metrics)
		_, err := s.pool.Exec(ctx, `
			insert into trips (id, scenario_id, route_id, vehicle_id, scheduled_start, actual_start, actual_end, verdict, reasons, metrics)
			values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
			on conflict (id) do update
			set verdict = excluded.verdict,
			    reasons = excluded.reasons,
			    metrics = excluded.metrics`,
			trip.ID, trip.ScenarioID, trip.RouteID, trip.VehicleID,
			trip.ScheduledStart, trip.ActualStart, trip.ActualEnd,
			trip.Verdict, string(reasons), string(metrics),
		)
		if err != nil {
			return fmt.Errorf("save trip %s: %w", trip.ID, err)
		}
	}

	if _, err := s.pool.Exec(ctx, `delete from events where trip_id like $1`, "trip_"+scenarioID+"_%"); err != nil {
		return fmt.Errorf("clear events: %w", err)
	}
	for _, event := range events {
		tripID := "trip_" + scenarioID + "_" + event.VehicleID
		segment, _ := json.Marshal(event.Segment)
		evidence, _ := json.Marshal(event.Evidence)
		_, err := s.pool.Exec(ctx, `
			insert into events (trip_id, type, start_ts, end_ts, duration_s, max_distance_m, segment, severity, detected, ground_truth, explanation, evidence)
			values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
			tripID, event.Type, event.StartTS, event.EndTS, event.DurationS,
			event.MaxDistanceM, string(segment), event.Severity, event.Detected,
			event.GroundTruth, event.Explanation, string(evidence),
		)
		if err != nil {
			return fmt.Errorf("save event: %w", err)
		}
	}

	_, err := s.pool.Exec(ctx, `
		insert into quality_runs (
			scenario_id, precision, recall, f1, matched, missed,
			false_positives, ground_truth, detected
		)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		quality.ScenarioID, quality.Precision, quality.Recall, quality.F1,
		quality.Matched, quality.Missed, quality.FalsePositives,
		quality.GroundTruth, quality.Detected,
	)
	if err != nil {
		return fmt.Errorf("save quality: %w", err)
	}
	return nil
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
	for _, trips := range s.trips {
		for _, trip := range trips {
			if trip.ID == id {
				return trip, true
			}
		}
	}
	return model.Trip{}, false
}

func (s *Store) Events(id string) ([]model.Event, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for scenarioID, trips := range s.trips {
		for _, trip := range trips {
			if trip.ID != id {
				continue
			}
			result := make([]model.Event, 0)
			for _, event := range s.events[scenarioID] {
				if event.VehicleID == trip.VehicleID {
					result = append(result, event)
				}
			}
			return result, true
		}
	}
	return nil, false
}

func (s *Store) Quality(scenarioID string) (model.Quality, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	quality, ok := s.quality[scenarioID]
	return quality, ok
}
