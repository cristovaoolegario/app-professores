-- name: ListPlans :many
-- has_lesson = ainda há aula nesse dia e hora: o horário pode ter mudado, ou a aula não acontecer.
select p.held_on as day, p.starts_at::text as starts_at, p.theme, p.steps, p.bring, p.rev,
       (case when l.id is not null then l.cancelled_at is null
             else exists (select 1 from timetable_slots s
                           where s.workspace_id = p.workspace_id and s.course_id = p.course_id
                             and s.weekday = extract(isodow from p.held_on) and s.starts_at = p.starts_at
                             and p.held_on >= s.valid_from and (s.valid_until is null or p.held_on <= s.valid_until))
              and not exists (select 1 from days_off o
                               where o.workspace_id = p.workspace_id and p.held_on between o.starts_on and o.ends_on)
        end)::boolean as has_lesson
  from lesson_plans p
  left join lessons l on l.workspace_id = p.workspace_id and l.course_id = p.course_id
   and l.held_on = p.held_on and l.starts_at = p.starts_at
 where p.workspace_id = cur_ws() and p.course_id = @course_id
 order by p.held_on, p.starts_at;

-- name: PutPlan :one
-- Só grava por cima da versão que quem envia viu (base). Sem linhas = já é outra.
insert into lesson_plans (workspace_id, course_id, held_on, starts_at, theme, steps, bring)
values (cur_ws(), @course_id, @held_on, @starts_at::text::time, @theme, @steps, @bring)
on conflict (course_id, held_on, starts_at) do update
   set theme = excluded.theme, steps = excluded.steps, bring = excluded.bring, rev = gen_random_uuid()
 where lesson_plans.rev = sqlc.narg('base')::uuid
returning rev;

-- name: SamePlan :one
-- O plano guardado, se já for igual ao que se envia (o pedido repetiu-se).
select rev from lesson_plans
 where workspace_id = cur_ws() and course_id = @course_id and held_on = @held_on and starts_at = @starts_at::text::time
   and theme = @theme and steps = @steps and bring = @bring;

-- name: PlanExists :one
select exists (select 1 from lesson_plans where workspace_id = cur_ws() and course_id = @course_id
                  and held_on = @held_on and starts_at = @starts_at::text::time);

-- name: DeletePlan :execrows
delete from lesson_plans where workspace_id = cur_ws() and course_id = @course_id
   and held_on = @held_on and starts_at = @starts_at::text::time;

-- name: MakesPlans :one
select makes_plans()::boolean;
