package routes

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/routeproof/server/internal/model"
)

var ErrNotFound = errors.New("route not found")

type Store struct {
	pool *pgxpool.Pool
}

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

func (s *Store) List(ctx context.Context) ([]model.Route, error) {
	if s.pool == nil {
		return nil, fmt.Errorf("routes database is not configured")
	}
	rows, err := s.pool.Query(ctx, `
		select id, name, direction, geometry, stops, schedule, control_points
		from routes
		order by id`)
	if err != nil {
		return nil, fmt.Errorf("list routes: %w", err)
	}
	defer rows.Close()

	result := make([]model.Route, 0)
	for rows.Next() {
		route, err := scanRoute(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, route)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate routes: %w", err)
	}
	return result, nil
}

func (s *Store) Get(ctx context.Context, id string) (model.Route, error) {
	if s.pool == nil {
		return model.Route{}, fmt.Errorf("routes database is not configured")
	}
	row := s.pool.QueryRow(ctx, `
		select id, name, direction, geometry, stops, schedule, control_points
		from routes
		where id = $1`, id)
	route, err := scanRoute(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Route{}, ErrNotFound
	}
	return route, err
}

func (s *Store) Upsert(ctx context.Context, route model.Route) error {
	if s.pool == nil {
		return fmt.Errorf("routes database is not configured")
	}
	geometry, err := json.Marshal(route.Geometry)
	if err != nil {
		return fmt.Errorf("marshal geometry: %w", err)
	}
	stops, err := json.Marshal(route.Stops)
	if err != nil {
		return fmt.Errorf("marshal stops: %w", err)
	}
	schedule, err := json.Marshal(route.Schedule)
	if err != nil {
		return fmt.Errorf("marshal schedule: %w", err)
	}
	controlPoints := route.ControlPoints
	if controlPoints == nil {
		controlPoints = []model.ControlPoint{}
	}
	checkpoints, err := json.Marshal(controlPoints)
	if err != nil {
		return fmt.Errorf("marshal control points: %w", err)
	}
	_, err = s.pool.Exec(ctx, `
		insert into routes (id, name, direction, geometry, stops, schedule, control_points)
		values ($1, $2, $3, $4, $5, $6, $7)
		on conflict (id) do update
		set name = excluded.name,
		    direction = excluded.direction,
		    geometry = excluded.geometry,
		    stops = excluded.stops,
		    schedule = excluded.schedule,
		    control_points = excluded.control_points`,
		route.ID, route.Name, route.Direction, string(geometry), string(stops), string(schedule), string(checkpoints))
	if err != nil {
		return fmt.Errorf("upsert route %s: %w", route.ID, err)
	}
	return nil
}

// UpdateControlPoints replaces the user-defined checkpoints of one route.
func (s *Store) UpdateControlPoints(ctx context.Context, id string, controlPoints []model.ControlPoint) error {
	if s.pool == nil {
		return fmt.Errorf("routes database is not configured")
	}
	if controlPoints == nil {
		controlPoints = []model.ControlPoint{}
	}
	payload, err := json.Marshal(controlPoints)
	if err != nil {
		return fmt.Errorf("marshal control points: %w", err)
	}
	tag, err := s.pool.Exec(ctx, `update routes set control_points = $2 where id = $1`, id, string(payload))
	if err != nil {
		return fmt.Errorf("update control points for %s: %w", id, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) Count(ctx context.Context) (int, error) {
	if s.pool == nil {
		return 0, fmt.Errorf("routes database is not configured")
	}
	var count int
	if err := s.pool.QueryRow(ctx, `select count(*) from routes`).Scan(&count); err != nil {
		return 0, fmt.Errorf("count routes: %w", err)
	}
	return count, nil
}

func (s *Store) SeedFromDir(ctx context.Context, dir string) (int, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return 0, fmt.Errorf("list route files: %w", err)
	}
	// A directory without route files used to seed nothing and still report
	// success, so a wrong DEMO_ROUTES_DIR left stale data in the database while
	// the operator believed the demo was reseeded.
	if len(files) == 0 {
		return 0, fmt.Errorf("no route files in %q: check DEMO_ROUTES_DIR (local runs default to ../demo/routes from server/)", dir)
	}
	seeded := 0
	ids := make([]string, 0, len(files))
	for _, file := range files {
		content, err := os.ReadFile(file)
		if err != nil {
			return seeded, fmt.Errorf("read route %s: %w", file, err)
		}
		var route model.Route
		if err := json.Unmarshal(content, &route); err != nil {
			return seeded, fmt.Errorf("parse route %s: %w", file, err)
		}
		if err := s.Upsert(ctx, route); err != nil {
			return seeded, err
		}
		ids = append(ids, route.ID)
		seeded++
	}
	// The demo route files are the source of truth: drop routes that were
	// removed from the directory so an updated dataset does not leave stale
	// geometry in the database.
	if _, err := s.pool.Exec(ctx, `delete from routes where id <> all($1)`, ids); err != nil {
		return seeded, fmt.Errorf("delete stale routes: %w", err)
	}
	return seeded, nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanRoute(row scanner) (model.Route, error) {
	var route model.Route
	var geometry, stops, schedule, controlPoints string
	if err := row.Scan(&route.ID, &route.Name, &route.Direction, &geometry, &stops, &schedule, &controlPoints); err != nil {
		return model.Route{}, err
	}
	if err := json.Unmarshal([]byte(geometry), &route.Geometry); err != nil {
		return model.Route{}, fmt.Errorf("parse geometry: %w", err)
	}
	if err := json.Unmarshal([]byte(stops), &route.Stops); err != nil {
		return model.Route{}, fmt.Errorf("parse stops: %w", err)
	}
	if err := json.Unmarshal([]byte(schedule), &route.Schedule); err != nil {
		return model.Route{}, fmt.Errorf("parse schedule: %w", err)
	}
	if controlPoints != "" {
		if err := json.Unmarshal([]byte(controlPoints), &route.ControlPoints); err != nil {
			return model.Route{}, fmt.Errorf("parse control points: %w", err)
		}
	}
	return route, nil
}
