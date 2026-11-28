-- User-defined checkpoints are an acceptance criterion, separate from stops.
-- The column is additive and defaults to an empty list, so old rows stay valid.
alter table routes
    add column if not exists control_points jsonb not null default '[]'::jsonb;
