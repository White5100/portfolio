alter table scenario_points
    add column if not exists route_id text not null default '';

alter table scenario_points
    add column if not exists outlier boolean not null default false;
