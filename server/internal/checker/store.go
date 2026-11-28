package checker

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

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
		insert into quality_runs (scenario_id, precision, recall, f1, matched, missed, false_positives)
		values ($1, $2, $3, $4, $5, $6, $7)`,
		quality.ScenarioID, quality.Precision, quality.Recall, quality.F1,
		quality.Matched, quality.Missed, quality.FalsePositives,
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
