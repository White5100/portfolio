package simulator

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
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
	byVehicle map[string]map[string][]int
}

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{
		pool:      pool,
		scenarios: make(map[string]model.Scenario),
		points:    make(map[string][]model.Point),
		byVehicle: make(map[string]map[string][]int),
	}
}

func (s *Store) Create(ctx context.Context, scenario model.Scenario, points []model.Point) error {
	// Импортированный трек приходит без разметки; nil-срез сериализуется как
	// JSON null и ломает клиент, который ждёт массив. Нормализуем один раз.
	if scenario.GroundTruth == nil {
		scenario.GroundTruth = []model.Event{}
	}
	if s.pool != nil {
		// Persist first: a failed database write must not leave a scenario that
		// exists only in memory and disappears on the next restart.
		params, err := json.Marshal(scenario.Params)
		if err != nil {
			return fmt.Errorf("marshal scenario params: %w", err)
		}
		groundTruth, err := json.Marshal(scenario.GroundTruth)
		if err != nil {
			return fmt.Errorf("marshal ground truth: %w", err)
		}

		tx, err := s.pool.Begin(ctx)
		if err != nil {
			return fmt.Errorf("begin scenario transaction: %w", err)
		}
		defer func() { _ = tx.Rollback(ctx) }()

		if _, err := tx.Exec(ctx, `
			insert into scenarios (id, name, params, seed, status, ground_truth)
			values ($1, $2, $3, $4, $5, $6)
			on conflict (id) do update
			set status = excluded.status,
			    ground_truth = excluded.ground_truth`,
			scenario.ID, scenario.Name, string(params), scenario.Seed, scenario.Status, string(groundTruth)); err != nil {
			return fmt.Errorf("insert scenario: %w", err)
		}
		if len(points) > 0 {
			rows := make([][]any, 0, len(points))
			for _, point := range points {
				rows = append(rows, []any{
					scenario.ID, point.VehicleID, point.RouteID, point.TS, point.Lat, point.Lon,
					point.SpeedKMH, point.Course, point.Outlier,
				})
			}
			if _, err := tx.CopyFrom(ctx,
				pgx.Identifier{"scenario_points"},
				[]string{"scenario_id", "vehicle_id", "route_id", "ts", "lat", "lon", "speed_kmh", "course", "outlier"},
				pgx.CopyFromRows(rows),
			); err != nil {
				return fmt.Errorf("copy scenario points: %w", err)
			}
		}
		if err := tx.Commit(ctx); err != nil {
			return fmt.Errorf("commit scenario: %w", err)
		}
	}

	s.mu.Lock()
	s.scenarios[scenario.ID] = scenario
	s.points[scenario.ID] = points
	s.byVehicle[scenario.ID] = buildVehicleIndex(points)
	s.mu.Unlock()
	return nil
}

// Load rebuilds the in-memory view from PostgreSQL. Without it a container
// restart leaves scenarios and points in the database but invisible to the
// API until a new scenario is created.
func (s *Store) Load(ctx context.Context) error {
	if s.pool == nil {
		return nil
	}

	scenarios := make(map[string]model.Scenario)
	rows, err := s.pool.Query(ctx, `
		select id, name, params, seed, status, ground_truth, created_at
		from scenarios`)
	if err != nil {
		return fmt.Errorf("load scenarios: %w", err)
	}
	for rows.Next() {
		var scenario model.Scenario
		var params, groundTruth []byte
		if err := rows.Scan(
			&scenario.ID, &scenario.Name, &params, &scenario.Seed,
			&scenario.Status, &groundTruth, &scenario.CreatedAt,
		); err != nil {
			rows.Close()
			return fmt.Errorf("scan scenario: %w", err)
		}
		if err := json.Unmarshal(params, &scenario.Params); err != nil {
			rows.Close()
			return fmt.Errorf("decode scenario %s params: %w", scenario.ID, err)
		}
		if err := json.Unmarshal(groundTruth, &scenario.GroundTruth); err != nil {
			rows.Close()
			return fmt.Errorf("decode scenario %s ground truth: %w", scenario.ID, err)
		}
		scenarios[scenario.ID] = scenario
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return fmt.Errorf("iterate scenarios: %w", err)
	}
	rows.Close()

	points := make(map[string][]model.Point)
	pointRows, err := s.pool.Query(ctx, `
		select scenario_id, vehicle_id, route_id, ts, lat, lon, speed_kmh, course, outlier
		from scenario_points
		order by scenario_id, ts`)
	if err != nil {
		return fmt.Errorf("load scenario points: %w", err)
	}
	for pointRows.Next() {
		var scenarioID string
		var point model.Point
		if err := pointRows.Scan(
			&scenarioID, &point.VehicleID, &point.RouteID, &point.TS,
			&point.Lat, &point.Lon, &point.SpeedKMH, &point.Course, &point.Outlier,
		); err != nil {
			pointRows.Close()
			return fmt.Errorf("scan scenario point: %w", err)
		}
		points[scenarioID] = append(points[scenarioID], point)
	}
	if err := pointRows.Err(); err != nil {
		pointRows.Close()
		return fmt.Errorf("iterate scenario points: %w", err)
	}
	pointRows.Close()

	byVehicle := make(map[string]map[string][]int, len(points))
	for scenarioID, scenarioPoints := range points {
		byVehicle[scenarioID] = buildVehicleIndex(scenarioPoints)
	}

	s.mu.Lock()
	s.scenarios = scenarios
	s.points = points
	s.byVehicle = byVehicle
	s.mu.Unlock()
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

func (s *Store) SetStatus(ctx context.Context, id, status string) (bool, error) {
	s.mu.RLock()
	_, ok := s.scenarios[id]
	s.mu.RUnlock()
	if !ok {
		return false, nil
	}
	if s.pool != nil {
		// Database first: if persistence fails, the caller must see an error
		// instead of a success that disappears after a restart.
		if _, err := s.pool.Exec(ctx, `update scenarios set status = $1 where id = $2`, status, id); err != nil {
			return false, fmt.Errorf("persist scenario status: %w", err)
		}
	}
	s.mu.Lock()
	scenario, ok := s.scenarios[id]
	if ok {
		scenario.Status = status
		s.scenarios[id] = scenario
	}
	s.mu.Unlock()
	return ok, nil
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
	points := s.points[id]
	latest := make([]model.Point, 0, len(s.byVehicle[id]))
	for _, indexes := range s.byVehicle[id] {
		// indexes are sorted by time, so a binary search avoids scanning every
		// point on every one-second poll.
		position := sort.Search(len(indexes), func(i int) bool {
			return points[indexes[i]].TS.After(at)
		})
		if position > 0 {
			latest = append(latest, points[indexes[position-1]])
		}
	}
	return model.ScenarioState{
		ScenarioID: id,
		Status:     scenario.Status,
		TS:         at,
		Buses:      latest,
	}, true
}

func buildVehicleIndex(points []model.Point) map[string][]int {
	index := make(map[string][]int)
	for position, point := range points {
		index[point.VehicleID] = append(index[point.VehicleID], position)
	}
	for vehicleID := range index {
		sort.Slice(index[vehicleID], func(a, b int) bool {
			return points[index[vehicleID][a]].TS.Before(points[index[vehicleID][b]].TS)
		})
	}
	return index
}
