create table if not exists routes (
    id          text primary key,
    name        text not null,
    geometry    jsonb not null,
    stops       jsonb not null,
    schedule    jsonb not null,
    created_at  timestamptz not null default now()
);
