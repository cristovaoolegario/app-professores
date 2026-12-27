-- name: ListSlots :many
select id, course_id, weekday, starts_at::text as starts_at, ends_at::text as ends_at,
       valid_from, valid_until
  from timetable_slots where workspace_id = cur_ws()
 order by weekday, timetable_slots.starts_at, valid_from;

-- name: CreateSlot :one
insert into timetable_slots (workspace_id, course_id, weekday, starts_at, ends_at, valid_from, valid_until)
values (cur_ws(), @course_id, @weekday, @starts_at::text::time, @ends_at::text::time,
        coalesce(sqlc.narg('valid_from')::date, (now() at time zone 'America/Sao_Paulo')::date),
        sqlc.narg('valid_until')::date)
returning id, course_id, weekday, starts_at::text as starts_at, ends_at::text as ends_at,
          valid_from, valid_until;

-- name: UpdateSlot :one
update timetable_slots
   set weekday = @weekday, starts_at = @starts_at::text::time, ends_at = @ends_at::text::time,
       valid_from = coalesce(sqlc.narg('valid_from')::date, valid_from),
       valid_until = sqlc.narg('valid_until')::date
 where workspace_id = cur_ws() and id = @id
returning id, course_id, weekday, starts_at::text as starts_at, ends_at::text as ends_at,
          valid_from, valid_until;

-- name: DeleteSlot :execrows
delete from timetable_slots where workspace_id = cur_ws() and id = @id;

-- name: WeekStart :one
-- A segunda-feira da semana de date; sem date, da semana atual no Brasil.
select date_trunc('week', coalesce(sqlc.narg('date')::date,
         (now() at time zone 'America/Sao_Paulo')::date)::timestamp)::date as monday;

-- name: WeekSlots :many
-- Cada horário válido no seu dia, com a aula já registada e o plano, se houver. O
-- plano só vai para quem dá a matéria: a coordenação lê-o na tela da turma.
select d.day::date as day, s.starts_at::text as starts_at, s.ends_at::text as ends_at, s.id as slot_id,
       c.id as course_id, c.subject, c.color, c.teacher_id,
       k.id as class_id, k.name as class_name, k.school_name,
       l.id as lesson_id, l.topic, l.attendance_taken_at, l.cancelled_at, l.cancel_reason,
       (case when p.rev is not null and c.teacher_id = cur_user()
             then jsonb_build_object('theme', p.theme, 'steps', p.steps, 'bring', p.bring, 'rev', p.rev) end)::jsonb as plan
  from generate_series(@monday::date::timestamp, @monday::date::timestamp + interval '6 days', interval '1 day') as d(day)
  join timetable_slots s on s.weekday = extract(isodow from d.day)
   and d.day::date >= s.valid_from and (s.valid_until is null or d.day::date <= s.valid_until)
  join courses c on c.workspace_id = s.workspace_id and c.id = s.course_id
  join classes k on k.workspace_id = c.workspace_id and k.id = c.class_id
  left join lessons l on l.workspace_id = s.workspace_id and l.course_id = s.course_id
   and l.held_on = d.day::date and l.starts_at = s.starts_at
  left join lesson_plans p on p.workspace_id = s.workspace_id and p.course_id = s.course_id
   and p.held_on = d.day::date and p.starts_at = s.starts_at
 where s.workspace_id = cur_ws()
   and (k.archived_at is null or d.day::date < (k.archived_at at time zone 'America/Sao_Paulo')::date);

-- name: WeekExtraLessons :many
-- Aulas registadas fora do horário: reposições, trocas, aulas avulsas.
select l.held_on, l.starts_at::text as starts_at,
       c.id as course_id, c.subject, c.color, c.teacher_id,
       k.id as class_id, k.name as class_name, k.school_name,
       l.id as lesson_id, l.topic, l.attendance_taken_at, l.cancelled_at, l.cancel_reason, l.periods,
       (case when p.rev is not null and c.teacher_id = cur_user()
             then jsonb_build_object('theme', p.theme, 'steps', p.steps, 'bring', p.bring, 'rev', p.rev) end)::jsonb as plan
  from lessons l
  join courses c on c.workspace_id = l.workspace_id and c.id = l.course_id
  join classes k on k.workspace_id = c.workspace_id and k.id = c.class_id
  left join lesson_plans p on p.workspace_id = l.workspace_id and p.course_id = l.course_id
   and p.held_on = l.held_on and p.starts_at = l.starts_at
 where l.workspace_id = cur_ws() and l.held_on between @monday::date and @monday::date + 6
   and not (l.id = any(@scheduled::uuid[]));
