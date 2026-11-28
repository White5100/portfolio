package simulator

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/routeproof/server/internal/model"
)

type Store struct {
	pool *pgxpool.Pool

	mu        sync.RWMutex
	scenarios map[string]model.Scenario
	points    map[string][]model.Point
}

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{
		pool:      pool,
		scenarios: make(map[string]model.Scenario),
		points:    make(map[string][]model.Point),
	}
}

func (s *Store) Create(ctx context.Context, scenario model.Scenario, points []model.Point) error {
	s.mu.Lock()
	s.scenarios[scenario.ID] = scenario
	s.points[scenario.ID] = points
	s.mu.Unlock()

	if s.pool == nil {
		return nil
	}
	params, err := json.Marshal(scenario.Params)
	if err != nil {
		return fmt.Errorf("marshal scenario params: %w", err)
	}
	groundTruth, err := json.Marshal(scenario.GroundTruth)
	if err != nil {
		return fmt.Errorf("marshal ground truth: %w", err)
	}
	_, err = s.pool.Exec(ctx, `
		insert into scenarios (id, name, params, seed, status, ground_truth)
		values ($1, $2, $3, $4, $5, $6)
		on conflict (id) do update
		set status = excluded.status,
		    ground_truth = excluded.ground_truth`,
		scenario.ID, scenario.Name, string(params), scenario.Seed, scenario.Status, string(groundTruth))
	if err != nil {
		return fmt.Errorf("insert scenario: %w", err)
	}
	if len(points) == 0 {
		return nil
	}
	rows := make([][]any, 0, len(points))
	for _, point := range points {
		rows = append(rows, []any{
			scenario.ID, point.VehicleID, point.TS, point.Lat, point.Lon, point.SpeedKMH, point.Course,
		})
	}
	_, err = s.pool.CopyFrom(ctx,
		pgx.Identifier{"scenario_points"},
		[]string{"scenario_id", "vehicle_id", "ts", "lat", "lon", "speed_kmh", "course"},
		pgx.CopyFromRows(rows),
	)
	if err != nil {
		return fmt.Errorf("copy scenario points: %w", err)
	}
	return nil
}

func (s *Store) List() []model.Scenario {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]model.Scenario, 0, len(s.scenarios))
	for _, scenario := range s.scenarios {
		result = append(result, scenario)
	}
	return result
}

func (s *Store) Get(id string) (model.Scenario, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	scenario, ok := s.scenarios[id]
	return scenario, ok
}

func (s *Store) SetStatus(id, status string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	scenario, ok := s.scenarios[id]
	if !ok {
		return false
	}
	scenario.Status = status
	s.scenarios[id] = scenario
	return true
}

func (s *Store) Points(id string) []model.Point {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.points[id]
}

func (s *Store) State(id string, at time.Time) (model.ScenarioState, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	scenario, ok := s.scenarios[id]
	if !ok {
		return model.ScenarioState{}, false
	}
	latest := make(map[string]model.Point)
	for _, point := range s.points[id] {
		if point.TS.After(at) {
			continue
		}
		current, exists := latest[point.VehicleID]
		if !exists || point.TS.After(current.TS) {
			latest[point.VehicleID] = point
		}
	}
	buses := make([]model.Point, 0, len(latest))
	for _, point := range latest {
		buses = append(buses, point)
	}
	return model.ScenarioState{
		ScenarioID: id,
		Status:     scenario.Status,
		TS:         at,
		Buses:      buses,
	}, true
}
