-- +goose Up

-- Prior to this migration, the Billable Rates UI multiplied workspace and
-- workspace_user rates by 100 (storing cents), whereas project, project_user,
-- task rates and Toggl Track API v9 use currency units. Normalize existing
-- workspace and workspace_user rows back to currency units so every rate level
-- shares one canonical unit.
update tenant_workspaces w
set default_hourly_rate = round((w.default_hourly_rate / 100.0)::numeric, 4)::double precision
where w.default_hourly_rate > 0
  and exists (
      select 1
      from catalog_rates r
      where r.workspace_id = w.id
        and r.level = 'workspace'
        and r.level_id = w.id
        and r.type = 'billable_rates'
  );

update membership_workspace_members m
set hourly_rate = round((m.hourly_rate / 100.0)::numeric, 4)::double precision
where m.hourly_rate is not null
  and m.hourly_rate > 0
  and exists (
      select 1
      from catalog_rates r
      where r.workspace_id = m.workspace_id
        and r.level = 'workspace_user'
        and r.level_id = m.id
        and r.type = 'billable_rates'
  );

update membership_workspace_members m
set labor_cost = round((m.labor_cost / 100.0)::numeric, 4)::double precision
where m.labor_cost is not null
  and m.labor_cost > 0
  and exists (
      select 1
      from catalog_rates r
      where r.workspace_id = m.workspace_id
        and r.level = 'workspace_user'
        and r.level_id = m.id
        and r.type = 'labor_costs'
  );

update catalog_rates
set amount = round((amount / 100.0)::numeric, 4)::double precision
where level in ('workspace', 'workspace_user')
  and amount > 0;

-- +goose Down

-- No-op: reverting unit normalization would risk rescaling rates written in currency units.
