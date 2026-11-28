create table if not exists trips (
    id               text primary key,
    scenario_id      text not null,
    route_id         text not null,
    vehicle_id       text not null,
    scheduled_start  timestamptz,
    actual_start     timestamptz,
    actual_end       timestamptz,
    verdict          text not null,
    reasons          jsonb not null,
    metrics          jsonb not null,
    created_at       timestamptz not null default now()
);

create table if not exists events (
    id             bigserial primary key,
    trip_id        text not null references trips(id) on delete cascade,
    type           text not null,
    start_ts       timestamptz,
    end_ts         timestamptz,
    duration_s     integer,
    max_distance_m double precision,
    segment        jsonb,
    severity       text not null,
    detected       boolean not null default true,
    ground_truth   boolean not null default false,
    explanation    text not null,
    evidence       jsonb
);

create table if not exists quality_runs (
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
