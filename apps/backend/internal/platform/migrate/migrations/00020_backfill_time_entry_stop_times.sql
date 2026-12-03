-- +goose Up

-- Running timers store the negated Unix start timestamp as their duration.
-- At or before the Unix epoch, that value can be zero or positive.
update tracking_time_entries as entry
set stop_time = entry.start_time + entry.duration_seconds * interval '1 second'
where entry.stop_time is null
  and entry.duration_seconds >= 0
  and entry.start_time > timestamptz '1970-01-01T00:00:00Z'
  and not exists (
      select 1 from tracking_running_timers as timer where timer.time_entry_id = entry.id
  );

-- +goose Down

-- No-op: reverting the backfill would discard valid stop times.
