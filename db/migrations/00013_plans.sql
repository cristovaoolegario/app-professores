-- Planos de aula: o tema, os passos com os minutos de cada um e o que levar.

-- +goose Up
-- +goose StatementBegin

-- Um plano é de uma matéria num dia e hora, e não de uma linha em lessons: a
-- maioria das aulas por dar ainda não tem linha, e criá-la fazia a aula contar
-- como registada (por exemplo, num feriado marcado depois).
create table lesson_plans (
  workspace_id uuid not null,
  course_id    uuid not null,
  held_on      date not null,
  starts_at    time not null,
  theme        text not null,
  steps        jsonb not null default '[]' check (jsonb_typeof(steps) = 'array'), -- [{title, minutes, text}]
  bring        text not null default '',
  rev          uuid not null default gen_random_uuid(), -- muda a cada gravação
  primary key (course_id, held_on, starts_at),
  foreign key (workspace_id, course_id) references courses (workspace_id, id) on delete cascade
);

-- Como o resto do diário: lê a gestão e quem dá a matéria; escreve só quem a dá.
alter table lesson_plans enable row level security;
create policy lesson_plans_read on lesson_plans for select
  using (workspace_id = cur_ws() and (can_manage() or teaches_course(course_id)));
create policy lesson_plans_write on lesson_plans for all
  using (workspace_id = cur_ws() and teaches_course(course_id))
  with check (workspace_id = cur_ws() and teaches_course(course_id));
grant select, insert, update, delete on lesson_plans to app_user;

-- O plano vai atrás da aula quando ela muda de dia ou de hora, a não ser que já
-- haja outro no lugar novo.
create function plan_follows_lesson() returns trigger
language plpgsql security definer set search_path = public, pg_temp as $$
begin
  update lesson_plans p set held_on = new.held_on, starts_at = new.starts_at
   where p.course_id = old.course_id and p.held_on = old.held_on and p.starts_at = old.starts_at
     and not exists (select 1 from lesson_plans x
                      where x.course_id = p.course_id and x.held_on = new.held_on and x.starts_at = new.starts_at);
  return null;
end $$;
create trigger lessons_plan after update on lessons
  for each row when ((old.held_on, old.starts_at) is distinct from (new.held_on, new.starts_at))
  execute function plan_follows_lesson();

-- O mesmo quando se corrige um horário, também pela coordenação. As aulas já
-- registadas ficam onde estavam, e os planos delas também.
create function plans_follow_slot() returns trigger
language plpgsql security definer set search_path = public, pg_temp as $$
begin
  update lesson_plans p set held_on = p.held_on + (new.weekday - old.weekday), starts_at = new.starts_at
   where p.course_id = old.course_id and p.starts_at = old.starts_at and extract(isodow from p.held_on) = old.weekday
     and p.held_on >= old.valid_from and (old.valid_until is null or p.held_on <= old.valid_until)
     and not exists (select 1 from lessons l
                      where l.course_id = p.course_id and l.held_on = p.held_on and l.starts_at = p.starts_at)
     and not exists (select 1 from lesson_plans x
                      where x.course_id = p.course_id and x.held_on = p.held_on + (new.weekday - old.weekday) and x.starts_at = new.starts_at);
  return null;
end $$;
create trigger timetable_plans after update on timetable_slots
  for each row when ((old.weekday, old.starts_at) is distinct from (new.weekday, new.starts_at))
  execute function plans_follow_slot();

-- As telas só marcam aulas "Sem plano" a quem já fez algum plano, em qualquer espaço.
create function makes_plans() returns boolean
language sql stable security definer set search_path = public, pg_temp as $$
  select exists (select 1 from lesson_plans p join courses c on c.workspace_id = p.workspace_id and c.id = p.course_id
                  where c.teacher_id = cur_user())
$$;

revoke execute on function plan_follows_lesson(), plans_follow_slot(), makes_plans() from public;
grant execute on function makes_plans() to app_user;
-- +goose StatementEnd
