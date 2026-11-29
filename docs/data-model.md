# Модель данных

Каждый сервис владеет своей БД. Никаких跨-сервисных JOIN и чтения чужой БД.

## routes

```sql
create table routes (
  id              text primary key,
  name            text not null,
  direction       text not null default '', -- forward | reverse | loop
  geometry        jsonb not null,   -- [[lon,lat], ...]
  stops           jsonb not null,   -- [{id,name,lon,lat,seq,scheduled_offset_s}]
  schedule        jsonb not null,   -- [{trip_id,direction,start_time,stops:[...]}]
  control_points  jsonb not null default '[]'::jsonb, -- [{id,name,lon,lat,seq,scheduled_offset_s}]
  created_at      timestamptz not null default now()
);
```

### Route JSON

```json
{
  "id": "route-10",
  "name": "Маршрут 1",
  "direction": "forward",
  "geometry": [[73.39, 61.25], [73.40, 61.26]],
  "stops": [
    {
      "id": "stop-1",
      "name": "Площадь",
      "lon": 73.39,
      "lat": 61.25,
      "seq": 1,
      "scheduled_offset_s": 0
    }
  ],
  "schedule": [
    {
      "trip_id": "trip-1-1",
      "direction": "forward",
      "start_time": "07:00",
      "interval_s": 600
    }
  ],
  "control_points": [
    {
      "id": "cp-1",
      "name": "КП Площадь",
      "lon": 73.39,
      "lat": 61.25,
      "seq": 1,
      "scheduled_offset_s": 600
    }
  ]
}
```

## simulator

```sql
create table scenarios (
  id            text primary key,
  name          text not null,
  params        jsonb not null,
  seed          bigint not null,
  status        text not null,          -- draft|generated|running|finished
  ground_truth  jsonb not null,         -- [Event]
  created_at    timestamptz not null default now()
);

create table scenario_points (
  id          bigserial primary key,
  scenario_id text not null references scenarios(id) on delete cascade,
  vehicle_id  text not null,
  ts          timestamptz not null,
  lat         double precision not null,
  lon         double precision not null,
  speed_kmh   double precision not null default 0,
  course      double precision not null default 0
);

create index scenario_points_lookup
  on scenario_points (scenario_id, vehicle_id, ts);
```

`params` содержит `incident_count` и список типов `events`. В `ground_truth`
дополнительно хранятся `visual_only`-события `accident`/`congestion` с `segment`
(индекс участка и координата). Они рисуются на карте, но не входят в
precision/recall — checker их не детектирует.

## checker

```sql
create table trips (
  id               text primary key,
  scenario_id      text not null,
  route_id         text not null,
  vehicle_id       text not null,
  scheduled_start  timestamptz,
  actual_start     timestamptz,
  actual_end       timestamptz,
  verdict          text not null,        -- pass|fail
  reasons          jsonb not null,
  metrics          jsonb not null,
  rules            jsonb,                -- применённые правила А/Б/OR/AND
  created_at       timestamptz not null default now()
);

create table trip_points (
  id        bigserial primary key,
  trip_id   text not null references trips(id) on delete cascade,
  ts        timestamptz not null,
  lat       double precision not null,
  lon       double precision not null,
  is_outlier boolean not null default false
);

create table events (
  id            bigserial primary key,
  trip_id       text not null references trips(id) on delete cascade,
  type          text not null,          -- deviation|gps_loss|outlier|missed_stop|delay|early|wrong_order
  start_ts      timestamptz,
  end_ts        timestamptz,
  duration_s    integer,
  max_distance_m double precision,
  segment       jsonb,
  severity      text not null,          -- info|warning|critical
  detected      boolean not null default true,
  ground_truth  boolean not null default false,
  explanation   text not null,
  evidence      jsonb
);

create table quality_runs (
  id              bigserial primary key,
  scenario_id     text not null,
  precision       double precision not null,
  recall          double precision not null,
  f1              double precision not null,
  matched         integer not null,
  missed          integer not null,
  false_positives integer not null,
  created_at      timestamptz not null default now()
);
```

## Общие типы

### Point

```json
{
  "vehicle_id": "bus-17",
  "trip_id": "case1-3",
  "ts": "2026-11-28T12:00:03Z",
  "lat": 61.2501,
  "lon": 73.3962,
  "speed_kmh": 42.5,
  "course": 187.3
}
```

### Event

```json
{
  "type": "deviation",
  "vehicle_id": "bus-17",
  "trip_id": "trip_scn_01J_bus-17",
  "start_ts": "2026-11-28T12:04:00Z",
  "end_ts": "2026-11-28T12:06:10Z",
  "duration_s": 130,
  "max_distance_m": 318,
  "segment": {"from_stop": 4, "to_stop": 5},
  "severity": "critical",
  "ground_truth": true,
  "detected": true,
  "explanation": "Автобус отклонился на 318 м на 2 мин 10 с между остановками 4 и 5"
}
```

### Trip

```json
{
  "id": "trip_01J...",
  "scenario_id": "scn_01J...",
  "route_id": "route-10",
  "vehicle_id": "bus-17",
  "scheduled_start": "2026-11-28T12:00:00Z",
  "actual_start": "2026-11-28T12:00:20Z",
  "actual_end": "2026-11-28T12:42:10Z",
  "verdict": "fail",
  "reasons": [
    "Сход с маршрута: 318 м, 2 мин 10 с",
    "Пропущена остановка: 5"
  ],
  "metrics": {
    "stops_passed_pct": 85.0,
    "stops_passed": 11,
    "stops_total": 13,
    "stops_in_time": 10,
    "avg_delay_s": 252,
    "max_deviation_m": 318,
    "events_count": 3,
    "on_time_pct": 77
  },
  "rules": {
    "combine": "or",
    "early_tolerance_s": 600,
    "late_tolerance_s": 900,
    "stop_radius_m": 200,
    "control_point_radius_m": 100,
    "deviation": {"enabled": true, "applicable": true, "ok": false, "threshold": 100, "actual": 318},
    "control_points": {"enabled": true, "applicable": false, "ok": false, "total": 0},
    "stops": {"enabled": true, "applicable": true, "ok": true, "threshold": 50, "actual": 85, "passed": 11, "total": 13, "in_time": 10}
  }
}
```

## Идентификаторы

- `route-10`, `route-31`, `route-45` - демо-маршруты.
- `bus-1` … `bus-N` — автобусы.
- `scn_<random>` — сценарий.
- `trip_<scenario>_<bus>` — рейс.

## Правила

- Все времена — UTC, `timestamptz`.
- Геометрия — GeoJSON-совместимые массивы `[lon, lat]`.
- Деньги/цены не используются.
- Персональные данные не хранятся.
