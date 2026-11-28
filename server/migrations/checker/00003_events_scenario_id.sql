-- Events are queried and replaced by scenario, not by a fragile trip_id LIKE
-- pattern. Backfill from trips for existing rows.
alter table events add column if not exists scenario_id text;

update events e
set scenario_id = t.scenario_id
from trips t
where e.trip_id = t.id
  and e.scenario_id is null;

alter table events alter column scenario_id set not null;

create index if not exists events_scenario_id_idx on events (scenario_id);
