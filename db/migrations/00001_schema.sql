-- Fase 1: espaços (escola ou professor), turmas, alunos, aulas, chamada e notas.
-- Postgres 16. Deve ser aplicado por um dono que NÃO é o usuário da aplicação.
--
-- A aplicação conecta como app_user e, em cada transação, define:
--   select set_config('app.user_id', $1, true), set_config('app.workspace_id', $2, true);
--
-- IDs são uuid para o celular poder criar registos sem internet.

-- +goose Up
-- +goose StatementBegin

do $$ begin
  if not exists (select 1 from pg_roles where rolname = 'app_user') then
    create role app_user nologin;
  end if;
end $$;

create type workspace_kind as enum ('school', 'personal');
create type member_role    as enum ('admin', 'coordinator', 'teacher');
create type recovery_rule  as enum ('replace_if_higher', 'mean_with_term');
create type attendance_mark as enum ('absent', 'justified'); -- presente = sem linha
create type assessment_kind as enum ('regular', 'recovery');

create table users (
  id             uuid primary key default gen_random_uuid(),
  email          text not null,
  name           text not null,
  google_subject text unique,
  created_at     timestamptz not null default now()
);
create unique index users_email_key on users (lower(email));

create table workspaces (
  id                    uuid primary key default gen_random_uuid(),
  kind                  workspace_kind not null,
  name                  text not null,
  -- Regras de avaliação. Notas em centésimos: 600 = 6,0.
  pass_mark             int not null default 600 check (pass_mark between 0 and 1000),
  recovery              recovery_rule not null default 'replace_if_higher',
  justified_counts      boolean not null default true,
  absence_limit_percent int not null default 25 check (absence_limit_percent between 0 and 100),
  absence_warn_percent  int not null default 80 check (absence_warn_percent between 1 and 100),
  next_student_code     int not null default 1,
  created_at            timestamptz not null default now()
);

create table memberships (
  workspace_id uuid not null references workspaces on delete cascade,
  user_id      uuid not null references users on delete cascade,
  role         member_role not null,
  ended_at     timestamptz,   -- saiu da escola: perde o acesso, o histórico fica
  primary key (workspace_id, user_id)
);

-- Bimestres (4) ou trimestres (3).
create table terms (
  id           uuid primary key default gen_random_uuid(),
  workspace_id uuid not null references workspaces on delete cascade,
  school_year  int  not null,
  number       int  not null check (number between 1 and 4),
  starts_on    date not null,
  ends_on      date not null check (ends_on > starts_on),
  unique (workspace_id, school_year, number),
  unique (workspace_id, id)
);

create table classes (
  id           uuid primary key default gen_random_uuid(),
  workspace_id uuid not null references workspaces on delete cascade,
  school_year  int  not null,
  name         text not null,
  school_name  text,           -- professor individual: em que escola é a turma
  archived_at  timestamptz,
  unique (workspace_id, id)
);

-- Uma matéria dada por um professor a uma turma. Chamada e notas pertencem aqui.
create table courses (
  id              uuid primary key default gen_random_uuid(),
  workspace_id    uuid not null,
  class_id        uuid not null,
  teacher_id      uuid not null,
  subject         text not null,
  color           text not null default '#888888',
  planned_periods int  not null default 0 check (planned_periods >= 0), -- horas-aula no ano
  foreign key (workspace_id, class_id) references classes (workspace_id, id) on delete cascade,
  foreign key (workspace_id, teacher_id) references memberships (workspace_id, user_id),
  unique (workspace_id, id),
  unique (workspace_id, id, class_id)
);

create table students (
  id           uuid primary key default gen_random_uuid(),
  workspace_id uuid not null references workspaces on delete cascade,
  name         text not null,
  code         int  not null default 0, -- preenchido por trigger; é o que a IA vê (A-11)
  created_at   timestamptz not null default now(),
  unique (workspace_id, id),
  unique (workspace_id, code)
);

create table enrollments (
  workspace_id uuid not null,
  class_id     uuid not null,
  student_id   uuid not null,
  roll_number  int  not null check (roll_number > 0),
  joined_on    date not null default current_date,
  left_on      date,          -- quem saiu fica na lista, com a linha vazia na cópia de notas
  primary key (workspace_id, class_id, student_id),
  unique (workspace_id, class_id, roll_number),
  foreign key (workspace_id, class_id)   references classes  (workspace_id, id) on delete cascade,
  foreign key (workspace_id, student_id) references students (workspace_id, id) on delete cascade
);

-- Horário semanal (tela Semana).
create table timetable_slots (
  id           uuid primary key default gen_random_uuid(),
  workspace_id uuid not null,
  course_id    uuid not null,
  weekday      int  not null check (weekday between 1 and 7), -- ISO: 1 = segunda
  starts_at    time not null,
  ends_at      time not null check (ends_at > starts_at),
  valid_from   date not null,
  valid_until  date,
  foreign key (workspace_id, course_id) references courses (workspace_id, id) on delete cascade
);

-- Uma aula dada (ou a dar) num dia.
create table lessons (
  id                  uuid primary key default gen_random_uuid(),
  workspace_id        uuid not null,
  course_id           uuid not null,
  class_id            uuid not null,
  held_on             date not null,
  starts_at           time not null,
  periods             int  not null default 1 check (periods > 0),
  topic               text,
  content_taught      text,
  attendance_taken_at timestamptz,          -- null = chamada por fazer
  version             int  not null default 1,
  foreign key (workspace_id, course_id, class_id)
    references courses (workspace_id, id, class_id) on delete cascade,
  unique (workspace_id, course_id, held_on, starts_at),
  unique (workspace_id, id, class_id)
);

create table attendance (
  workspace_id uuid not null,
  lesson_id    uuid not null,
  class_id     uuid not null,
  student_id   uuid not null,
  mark         attendance_mark not null,
  primary key (workspace_id, lesson_id, student_id),
  foreign key (workspace_id, lesson_id, class_id)
    references lessons (workspace_id, id, class_id) on delete cascade,
  foreign key (workspace_id, class_id, student_id)
    references enrollments (workspace_id, class_id, student_id) on delete cascade
);

create table assessments (
  id           uuid primary key default gen_random_uuid(),
  workspace_id uuid not null,
  course_id    uuid not null,
  class_id     uuid not null,
  term_id      uuid not null,
  kind         assessment_kind not null default 'regular',
  title        text not null,
  held_on      date,
  weight       int  not null default 1 check (weight > 0),
  max_score    int  not null default 1000 check (max_score > 0), -- centésimos
  foreign key (workspace_id, course_id, class_id)
    references courses (workspace_id, id, class_id) on delete cascade,
  foreign key (workspace_id, term_id) references terms (workspace_id, id),
  unique (workspace_id, id, class_id)
);
-- No máximo uma recuperação por matéria e período.
create unique index one_recovery_per_term
  on assessments (workspace_id, course_id, term_id) where kind = 'recovery';

create table scores (
  workspace_id  uuid not null,
  assessment_id uuid not null,
  class_id      uuid not null,
  student_id    uuid not null,
  value         int  not null check (value >= 0), -- centésimos; sem linha = por lançar
  version       int  not null default 1,
  updated_at    timestamptz not null default now(),
  primary key (workspace_id, assessment_id, student_id),
  foreign key (workspace_id, assessment_id, class_id)
    references assessments (workspace_id, id, class_id) on delete cascade,
  foreign key (workspace_id, class_id, student_id)
    references enrollments (workspace_id, class_id, student_id) on delete cascade
);

-- Sincronização offline: reenviar a mesma operação não a aplica duas vezes.
create table sync_mutations (
  id           uuid primary key,  -- gerado no celular
  workspace_id uuid not null references workspaces on delete cascade,
  user_id      uuid not null references users on delete cascade,
  applied_at   timestamptz not null default now()
);

---------------------------------------------------------------------------
-- Triggers
---------------------------------------------------------------------------

create function assign_student_code() returns trigger
language plpgsql security definer set search_path = public, pg_temp as $$
begin
  update workspaces set next_student_code = next_student_code + 1
   where id = new.workspace_id
   returning next_student_code - 1 into new.code;
  return new;
end $$;
create trigger students_code before insert on students
  for each row execute function assign_student_code();

create function bump_version() returns trigger language plpgsql as $$
begin
  new.version := old.version + 1;
  return new;
end $$;
create trigger lessons_version before update on lessons
  for each row execute function bump_version();
create trigger scores_version before update on scores
  for each row execute function bump_version();

create function check_score_max() returns trigger
language plpgsql security definer set search_path = public, pg_temp as $$
begin
  if new.value > (select max_score from assessments
                   where workspace_id = new.workspace_id and id = new.assessment_id) then
    raise exception 'nota acima do máximo da avaliação' using errcode = 'check_violation';
  end if;
  new.updated_at := now();
  return new;
end $$;
create trigger scores_max before insert or update on scores
  for each row execute function check_score_max();

---------------------------------------------------------------------------
-- Isolamento: cada espaço só vê o que é seu; professor só vê o que leciona.
-- admin e coordinator gerem o cadastro e leem os diários; só o professor
-- da matéria escreve chamada e notas.
---------------------------------------------------------------------------

create function cur_user() returns uuid language sql stable as
  $$ select nullif(current_setting('app.user_id', true), '')::uuid $$;
create function cur_ws() returns uuid language sql stable as
  $$ select nullif(current_setting('app.workspace_id', true), '')::uuid $$;

create function cur_role() returns member_role
language sql stable security definer set search_path = public, pg_temp as $$
  select role from memberships where workspace_id = cur_ws() and user_id = cur_user() and ended_at is null
$$;
create function can_manage() returns boolean language sql stable as
  $$ select coalesce(cur_role() in ('admin', 'coordinator'), false) $$;

create function teaches_course(c uuid) returns boolean
language sql stable security definer set search_path = public, pg_temp as $$
  select exists (select 1 from courses
    where id = c and workspace_id = cur_ws() and teacher_id = cur_user())
    and cur_role() is not null
$$;
create function teaches_class(c uuid) returns boolean
language sql stable security definer set search_path = public, pg_temp as $$
  select exists (select 1 from courses
    where class_id = c and workspace_id = cur_ws() and teacher_id = cur_user())
    and cur_role() is not null
$$;
create function teaches_student(s uuid) returns boolean
language sql stable security definer set search_path = public, pg_temp as $$
  select exists (select 1 from enrollments e
    where e.student_id = s and e.workspace_id = cur_ws() and teaches_class(e.class_id))
$$;

alter table users           enable row level security;
alter table workspaces      enable row level security;
alter table memberships     enable row level security;
alter table terms           enable row level security;
alter table classes         enable row level security;
alter table courses         enable row level security;
alter table students        enable row level security;
alter table enrollments     enable row level security;
alter table timetable_slots enable row level security;
alter table lessons         enable row level security;
alter table attendance      enable row level security;
alter table assessments     enable row level security;
alter table scores          enable row level security;
alter table sync_mutations  enable row level security;

create policy users_read on users for select using (
  id = cur_user() or (cur_role() is not null and exists (
    select 1 from memberships m where m.user_id = users.id and m.workspace_id = cur_ws())));

create policy ws_read on workspaces for select using (id = cur_ws() and cur_role() is not null);
create policy ws_update on workspaces for update
  using (id = cur_ws() and cur_role() = 'admin') with check (id = cur_ws());

create policy members_read on memberships for select
  using (workspace_id = cur_ws() and cur_role() is not null);

create policy terms_read on terms for select
  using (workspace_id = cur_ws() and cur_role() is not null);
create policy terms_write on terms for all
  using (workspace_id = cur_ws() and can_manage())
  with check (workspace_id = cur_ws() and can_manage());

create policy classes_read on classes for select
  using (workspace_id = cur_ws() and (can_manage() or teaches_class(id)));
create policy classes_insert on classes for insert
  with check (workspace_id = cur_ws() and can_manage());
create policy classes_update on classes for update
  using (workspace_id = cur_ws() and can_manage()) with check (workspace_id = cur_ws());
-- Apagar leva o diário em cascata, por isso só o admin (o normal é arquivar).
create policy classes_delete on classes for delete
  using (workspace_id = cur_ws() and cur_role() = 'admin');

create policy courses_read on courses for select
  using (workspace_id = cur_ws() and (can_manage() or (teacher_id = cur_user() and cur_role() is not null)));
create policy courses_insert on courses for insert
  with check (workspace_id = cur_ws() and can_manage());
create policy courses_update on courses for update
  using (workspace_id = cur_ws() and can_manage()) with check (workspace_id = cur_ws());
-- Apagar leva o diário em cascata, por isso só o admin (o normal é arquivar).
create policy courses_delete on courses for delete
  using (workspace_id = cur_ws() and cur_role() = 'admin');

create policy students_read on students for select
  using (workspace_id = cur_ws() and (can_manage() or teaches_student(id)));
create policy students_insert on students for insert
  with check (workspace_id = cur_ws() and can_manage());
create policy students_update on students for update
  using (workspace_id = cur_ws() and can_manage()) with check (workspace_id = cur_ws());
create policy students_delete on students for delete
  using (workspace_id = cur_ws() and cur_role() = 'admin');

create policy enrollments_read on enrollments for select
  using (workspace_id = cur_ws() and (can_manage() or teaches_class(class_id)));
create policy enrollments_insert on enrollments for insert
  with check (workspace_id = cur_ws() and can_manage());
create policy enrollments_update on enrollments for update
  using (workspace_id = cur_ws() and can_manage()) with check (workspace_id = cur_ws());
-- Apagar leva o diário em cascata, por isso só o admin (o normal é arquivar).
create policy enrollments_delete on enrollments for delete
  using (workspace_id = cur_ws() and cur_role() = 'admin');

-- Diário: leitura para gestão e para o professor; escrita só do professor.
do $$
declare t text;
begin
  foreach t in array array['lessons', 'assessments'] loop
    execute format($f$
      create policy %1$s_read on %1$s for select
        using (workspace_id = cur_ws() and (can_manage() or teaches_course(course_id)));
      create policy %1$s_write on %1$s for all
        using (workspace_id = cur_ws() and teaches_course(course_id))
        with check (workspace_id = cur_ws() and teaches_course(course_id));
    $f$, t);
  end loop;
end $$;

create policy timetable_read on timetable_slots for select
  using (workspace_id = cur_ws() and (can_manage() or teaches_course(course_id)));
create policy timetable_write on timetable_slots for all
  using (workspace_id = cur_ws() and (can_manage() or teaches_course(course_id)))
  with check (workspace_id = cur_ws() and (can_manage() or teaches_course(course_id)));

-- attendance e scores herdam a visibilidade da aula ou avaliação.
create policy attendance_read on attendance for select using (
  workspace_id = cur_ws() and exists (select 1 from lessons l where l.id = lesson_id));
create policy attendance_write on attendance for all
  using (workspace_id = cur_ws() and exists (
    select 1 from lessons l where l.id = lesson_id and teaches_course(l.course_id)))
  with check (workspace_id = cur_ws() and exists (
    select 1 from lessons l where l.id = lesson_id and teaches_course(l.course_id)));

create policy scores_read on scores for select using (
  workspace_id = cur_ws() and exists (select 1 from assessments a where a.id = assessment_id));
create policy scores_write on scores for all
  using (workspace_id = cur_ws() and exists (
    select 1 from assessments a where a.id = assessment_id and teaches_course(a.course_id)))
  with check (workspace_id = cur_ws() and exists (
    select 1 from assessments a where a.id = assessment_id and teaches_course(a.course_id)));

create policy sync_own on sync_mutations for all
  using (workspace_id = cur_ws() and user_id = cur_user() and cur_role() is not null)
  with check (workspace_id = cur_ws() and user_id = cur_user() and cur_role() is not null);

grant usage on schema public to app_user;
grant select, insert, update, delete on
  terms, classes, courses, enrollments, timetable_slots,
  lessons, attendance, assessments, scores to app_user;
grant select, insert, delete on students to app_user;
grant update (name) on students to app_user; -- o código da IA não muda
grant select, insert on sync_mutations to app_user;
grant select on users, memberships, workspaces to app_user;
-- Só as regras de avaliação são editáveis; o contador de códigos não.
grant update (name, pass_mark, recovery, justified_counts,
              absence_limit_percent, absence_warn_percent) on workspaces to app_user;

-- +goose StatementEnd
