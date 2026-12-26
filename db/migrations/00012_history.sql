-- Histórico de mudanças numa escola: quem fez o quê, e quando. Escrevem-no só
-- estes triggers, na mesma transação da mudança; a aplicação não o altera.
-- Não copia nomes de pessoas: guarda a conta, e um aluno apagado não deixa nome.

-- +goose Up
-- +goose StatementBegin
create table history (
  id           bigint generated always as identity primary key,
  workspace_id uuid not null references workspaces on delete cascade,
  at           timestamptz not null default now(),
  action       text not null,
  actor_id     uuid references users on delete set null, -- null = conta excluída
  target_id    uuid references users on delete set null, -- a quem aconteceu
  previous_id  uuid references users on delete set null, -- quem dava a matéria antes
  class_name   text,
  subject      text,
  from_role    member_role,
  to_role      member_role
);
create index history_recent on history (workspace_id, id desc);

alter table history enable row level security;
create policy history_read on history for select
  using (workspace_id = cur_ws() and cur_role() = 'admin');
grant select on history to app_user;

-- add_history completa e grava uma linha. Fora das escolas há uma só pessoa, e
-- sem sessão (linha de comandos, migrações) não há a quem a atribuir.
create function add_history(h history) returns void
language plpgsql security definer set search_path = public, pg_temp as $$
begin
  if cur_user() is null
     or not exists (select 1 from workspaces where id = h.workspace_id and kind = 'school') then
    return;
  end if;
  delete from history where workspace_id = h.workspace_id and at < now() - interval '1 year';
  insert into history (workspace_id, action, actor_id, target_id, previous_id, class_name, subject, from_role, to_role)
    values (h.workspace_id, h.action, cur_user(), h.target_id, h.previous_id, h.class_name, h.subject, h.from_role, h.to_role);
end $$;

create function history_members() returns trigger
language plpgsql security definer set search_path = public, pg_temp as $$
declare
  h history;
begin
  if tg_op = 'DELETE' then
    if old.ended_at is not null then return null; end if;
    h.workspace_id := old.workspace_id; h.target_id := old.user_id; h.action := 'left';
  else
    h.workspace_id := new.workspace_id; h.target_id := new.user_id; h.to_role := new.role;
    if tg_op = 'INSERT' or (old.ended_at is not null and new.ended_at is null) then
      h.action := 'joined';
    elsif old.ended_at is null and new.ended_at is not null then
      h.action := 'left';
    elsif old.role <> new.role then
      h.action := 'role_changed'; h.from_role := old.role;
    else
      return null;
    end if;
  end if;
  perform add_history(h);
  return null;
end $$;
create trigger history after insert or update or delete on memberships
  for each row execute function history_members();

-- Sem o e-mail da pessoa convidada. Reenviar o mesmo convite não conta.
create function history_invites() returns trigger
language plpgsql security definer set search_path = public, pg_temp as $$
declare
  h history;
begin
  if tg_op = 'UPDATE' and new.role = old.role then return null; end if;
  h.workspace_id := new.workspace_id; h.action := 'invited'; h.to_role := new.role;
  perform add_history(h);
  return null;
end $$;
create trigger history after insert or update on invites
  for each row execute function history_invites();

create function history_courses() returns trigger
language plpgsql security definer set search_path = public, pg_temp as $$
declare
  h history;
begin
  h.workspace_id := old.workspace_id; h.subject := old.subject; h.previous_id := old.teacher_id;
  select name into h.class_name from classes where id = old.class_id;
  if tg_op = 'DELETE' then
    if not found then return null; end if; -- foi com a turma, que já tem a sua linha
    h.action := 'course_deleted';
  else
    h.action := 'course_handed'; h.subject := new.subject; h.target_id := new.teacher_id;
  end if;
  perform add_history(h);
  return null;
end $$;
create trigger history_handed after update on courses
  for each row when (old.teacher_id <> new.teacher_id) execute function history_courses();
create trigger history_deleted after delete on courses
  for each row execute function history_courses();

create function history_classes() returns trigger
language plpgsql security definer set search_path = public, pg_temp as $$
declare
  h history;
begin
  h.workspace_id := old.workspace_id; h.class_name := old.name;
  if tg_op = 'DELETE' then h.action := 'class_deleted';
  elsif new.archived_at is null then h.action := 'class_reopened';
  else h.action := 'class_archived';
  end if;
  perform add_history(h);
  return null;
end $$;
create trigger history_archived after update on classes
  for each row when ((old.archived_at is null) <> (new.archived_at is null)) execute function history_classes();
create trigger history_deleted after delete on classes
  for each row execute function history_classes();

create function history_students() returns trigger
language plpgsql security definer set search_path = public, pg_temp as $$
declare
  h history;
begin
  h.workspace_id := old.workspace_id; h.action := 'student_deleted';
  perform add_history(h);
  return null;
end $$;
create trigger history after delete on students
  for each row execute function history_students();

create function history_rules() returns trigger
language plpgsql security definer set search_path = public, pg_temp as $$
declare
  h history;
begin
  h.workspace_id := new.id; h.action := 'rules_changed';
  perform add_history(h);
  return null;
end $$;
create trigger history after update on workspaces
  for each row when ((old.name, old.pass_mark, old.recovery, old.justified_counts, old.absence_limit_percent, old.absence_warn_percent)
         is distinct from (new.name, new.pass_mark, new.recovery, new.justified_counts, new.absence_limit_percent, new.absence_warn_percent))
  execute function history_rules();

revoke execute on function add_history(history), history_members(), history_invites(), history_courses(),
  history_classes(), history_students(), history_rules() from public;
-- +goose StatementEnd
