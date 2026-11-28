-- The checker stores the applied verdict rules with each trip so the trip card
-- can explain A/B/OR/AND after a restart. Nullable for rows from older builds.
alter table trips
    add column if not exists rules jsonb;
