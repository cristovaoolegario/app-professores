-- Anotações de um professor sobre um aluno. Só quem as escreve as lê.

-- +goose Up
-- +goose StatementBegin

create type note_kind as enum ('well', 'difficulty', 'talk', 'other');

create table student_notes (
  id           uuid primary key, -- escolhido por quem envia: repetir o pedido não faz outra
  workspace_id uuid not null,
  student_id   uuid not null,
  author_id    uuid not null references users on delete cascade,
  held_on      date not null,
  kind         note_kind not null,
  body         text not null check (body <> ''),
  rev          uuid not null default gen_random_uuid(), -- muda a cada gravação
  created_at   timestamptz not null default now(),
  foreign key (workspace_id, student_id) references students (workspace_id, id) on delete cascade
);
create index student_notes_student on student_notes (workspace_id, student_id);
create index student_notes_author on student_notes (author_id);

-- Nem a gestão as vê. Quem sai da escola também deixa de as ver.
alter table student_notes enable row level security;
create policy student_notes_own on student_notes for all
  using (workspace_id = cur_ws() and author_id = cur_user() and cur_role() is not null)
  with check (workspace_id = cur_ws() and author_id = cur_user() and teaches_student(student_id));
grant select, insert, delete on student_notes to app_user;
grant update (held_on, kind, body, rev) on student_notes to app_user;

-- Quem vai apagar um aluno fica a saber que há anotações, mas não de quem nem o que dizem.
create function student_has_notes(p_student uuid) returns boolean
language sql stable security definer set search_path = public, pg_temp as $$
  select coalesce(cur_role() = 'admin', false)
     and exists (select 1 from student_notes where workspace_id = cur_ws() and student_id = p_student)
$$;
revoke execute on function student_has_notes(uuid) from public;
grant execute on function student_has_notes(uuid) to app_user;

-- Como em 00009, e agora também com as anotações: numa escola o diário fica, mas elas são da pessoa.
create or replace function delete_account(p_email text) returns boolean
language plpgsql security definer set search_path = public, pg_temp as $$
declare
  v_user  uuid := cur_user();
  v_email text;
begin
  select lower(email) into v_email from users where id = v_user for update;
  if not found or v_email <> lower(trim(p_email)) then return false; end if;

  -- Como em end_membership: dois admins não saem ao mesmo tempo.
  perform 1 from workspaces w join memberships m on m.workspace_id = w.id
    where m.user_id = v_user and m.ended_at is null and w.kind = 'school' order by w.id for update of w;
  if exists (
    select 1 from memberships m join workspaces w on w.id = m.workspace_id
     where m.user_id = v_user and m.ended_at is null and m.role = 'admin' and w.kind = 'school'
       and not exists (select 1 from memberships o where o.workspace_id = m.workspace_id
                          and o.user_id <> v_user and o.role = 'admin' and o.ended_at is null)) then
    raise exception 'uma escola ficaria sem admin' using errcode = 'object_not_in_prerequisite_state';
  end if;

  -- Primeiro as turmas: as matérias prendem os membros e as avaliações prendem os períodos.
  delete from classes k using workspaces w, memberships m
    where k.workspace_id = w.id and m.workspace_id = w.id and m.user_id = v_user and w.kind <> 'school';
  delete from workspaces w using memberships m
    where m.workspace_id = w.id and m.user_id = v_user and w.kind <> 'school';
  delete from memberships m where m.user_id = v_user
    and not exists (select 1 from courses c where c.workspace_id = m.workspace_id and c.teacher_id = v_user);
  delete from student_notes where author_id = v_user;
  delete from invites where email = v_email;
  delete from login_tokens where email = v_email;

  if exists (select 1 from memberships where user_id = v_user) then
    update memberships set ended_at = coalesce(ended_at, now()) where user_id = v_user;
    delete from sync_mutations where user_id = v_user;
    delete from sessions where user_id = v_user;
    update users set name = 'Conta excluída', email = 'excluida-' || id || '@invalid', google_subject = null
     where id = v_user;
  else
    delete from users where id = v_user; -- leva as sessões
  end if;
  return true;
end $$;
-- +goose StatementEnd
