-- name: ListDaysOff :many
select id, name, starts_on, ends_on from days_off
 where workspace_id = cur_ws() order by starts_on, ends_on, name;

-- name: WeekDaysOff :many
select id, name, starts_on, ends_on from days_off
 where workspace_id = cur_ws() and starts_on <= @monday::date + 6 and ends_on >= @monday::date
 order by starts_on, ends_on, name;

-- name: CreateDayOff :one
insert into days_off (workspace_id, name, starts_on, ends_on)
values (cur_ws(), @name, @starts_on, @ends_on) returning id, name, starts_on, ends_on;

-- name: UpdateDayOff :one
update days_off set name = @name, starts_on = @starts_on, ends_on = @ends_on
 where workspace_id = cur_ws() and id = @id returning id, name, starts_on, ends_on;

-- name: DeleteDayOff :execrows
delete from days_off where workspace_id = cur_ws() and id = @id;
