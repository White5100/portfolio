alter table quality_runs
    add column if not exists ground_truth integer not null default 0;

alter table quality_runs
    add column if not exists detected integer not null default 0;
