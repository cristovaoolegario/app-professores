-- Feriados, períodos sem aula e aulas que não aconteceram.

-- +goose Up
-- +goose StatementBegin

-- Vale para o espaço todo: quem gere as turmas marca, os professores leem.
create table days_off (
  id           uuid primary key default gen_random_uuid(),
  workspace_id uuid not null references workspaces on delete cascade,
  name         text not null,
  starts_on    date not null,
  ends_on      date not null check (ends_on >= starts_on)
);
create index days_off_range on days_off (workspace_id, starts_on);

alter table days_off enable row level security;
create policy days_off_read on days_off for select
  using (workspace_id = cur_ws() and cur_role() is not null);
create policy days_off_write on days_off for all
  using (workspace_id = cur_ws() and can_manage())
  with check (workspace_id = cur_ws() and can_manage());
grant select, insert, update, delete on days_off to app_user;

-- Uma aula só: o professor faltou, houve passeio. A linha fica, para a aula do
-- horário não voltar a aparecer como "sem chamada".
alter table lessons
  add column cancelled_at  timestamptz,
  add column cancel_reason text,
  add constraint lessons_cancelled_or_taken check (cancelled_at is null or attendance_taken_at is null);
-- +goose StatementEnd
