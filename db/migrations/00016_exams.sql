-- Provas escritas à mão: as questões, por ordem, com as respostas.

-- +goose Up
-- +goose StatementBegin

-- Para uma prova só poder apontar para uma avaliação da mesma matéria.
alter table assessments add unique (workspace_id, course_id, id);

create table exams (
  id            uuid primary key,
  workspace_id  uuid not null,
  course_id     uuid not null,
  topic         text not null,
  held_on       date, -- vazio = ainda sem dia
  max_score     int  not null check (max_score > 0), -- centésimos
  questions     jsonb not null default '[]' check (jsonb_typeof(questions) = 'array'), -- ver internal/exam
  assessment_id uuid, -- a coluna dela nas notas, se já a tiver
  rev           uuid not null default gen_random_uuid(), -- muda a cada gravação
  created_at    timestamptz not null default now(),
  foreign key (workspace_id, course_id) references courses (workspace_id, id) on delete cascade,
  foreign key (workspace_id, course_id, assessment_id) references assessments (workspace_id, course_id, id)
    on delete set null (assessment_id)
);
create index on exams (workspace_id, course_id);
create index on exams (assessment_id);

-- Como o resto do diário: lê a gestão e quem dá a matéria; escreve só quem a dá.
alter table exams enable row level security;
create policy exams_read on exams for select
  using (workspace_id = cur_ws() and (can_manage() or teaches_course(course_id)));
create policy exams_write on exams for all
  using (workspace_id = cur_ws() and teaches_course(course_id))
  with check (workspace_id = cur_ws() and teaches_course(course_id));
grant select, insert, update, delete on exams to app_user;
-- +goose StatementEnd
