-- Route direction is explicit for imported forward/reverse pairs. Empty means
-- the route is bidirectional or a loop and keeps the old behaviour.
alter table routes
    add column if not exists direction text not null default '';
