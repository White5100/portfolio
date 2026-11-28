create table if not exists scenarios (
    id            text primary key,
    name          text not null,
    params        jsonb not null,
    seed          bigint not null,
    status        text not null,
    ground_truth  jsonb not null,
    created_at    timestamptz not null default now()
);

create table if not exists scenario_points (
    id          bigserial primary key,
    scenario_id text not null references scenarios(id) on delete cascade,
    vehicle_id  text not null,
    ts          timestamptz not null,
    lat         double precision not null,
    lon         double precision not null,
    speed_kmh   double precision not null default 0,
    course      double precision not null default 0
);

create index if not exists scenario_points_lookup
    on scenario_points (scenario_id, vehicle_id, ts);
