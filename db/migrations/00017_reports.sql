-- Pareceres: o texto de um professor sobre um aluno, numa matéria e num período.

-- +goose Up
-- +goose StatementBegin

create table reports (
  id           uuid primary key default gen_random_uuid(),
  workspace_id uuid not null,
  course_id    uuid not null,
  class_id     uuid not null,
  term_id      uuid not null,
  student_id   uuid not null,
  author_id    uuid references users on delete set null, -- um pronto fica quando a conta é apagada
  body         text not null,
  ready        boolean not null default false,
  rev          uuid not null default gen_random_uuid(), -- muda a cada gravação
  check (body <> '' or not ready),
  check (author_id is not null or ready),
  foreign key (workspace_id, course_id, class_id) references courses (workspace_id, id, class_id) on delete cascade,
  foreign key (workspace_id, term_id) references terms (workspace_id, id),
  foreign key (workspace_id, class_id, student_id) references enrollments (workspace_id, class_id, student_id) on delete cascade,
  -- Quem fica com a matéria de outra pessoa não vê os rascunhos dela, e escreve os seus.
  unique (workspace_id, course_id, term_id, student_id, author_id)
);
create unique index reports_one_ready on reports (workspace_id, course_id, term_id, student_id) where ready;
create index on reports (workspace_id, term_id);
create index on reports (workspace_id, class_id, student_id);
create index on reports (author_id);

-- Um rascunho, só quem o escreve, enquanto der a matéria. Um pronto, também a gestão.
alter table reports enable row level security;
create policy reports_read on reports for select
  using (workspace_id = cur_ws() and ((ready and can_manage()) or ((ready or author_id = cur_user()) and teaches_course(course_id))));
create policy reports_insert on reports for insert
  with check (workspace_id = cur_ws() and author_id = cur_user() and teaches_course(course_id));
create policy reports_update on reports for update
  using (workspace_id = cur_ws() and (ready or author_id = cur_user()) and teaches_course(course_id))
  with check (workspace_id = cur_ws() and author_id = cur_user() and teaches_course(course_id));
-- Só o rascunho próprio, quando um pronto lhe toma o lugar.
create policy reports_delete on reports for delete
  using (workspace_id = cur_ws() and author_id = cur_user() and not ready and teaches_course(course_id));
grant select, insert, delete on reports to app_user;
grant update (body, ready, author_id, rev) on reports to app_user;

-- Que existem, contando os rascunhos dos outros, mas não de quem nem o que dizem.
create function student_has_reports(p_student uuid) returns boolean
language sql stable security definer set search_path = public, pg_temp as $$
  select coalesce(cur_role() = 'admin', false)
     and exists (select 1 from reports where workspace_id = cur_ws() and student_id = p_student)
$$;
create function class_has_reports(p_class uuid) returns boolean
language sql stable security definer set search_path = public, pg_temp as $$
  select can_manage() and exists (select 1 from reports where workspace_id = cur_ws() and class_id = p_class)
$$;
revoke execute on function student_has_reports(uuid), class_has_reports(uuid) from public;
grant execute on function student_has_reports(uuid), class_has_reports(uuid) to app_user;

-- Como em 00014, e agora também com os rascunhos dos pareceres. Os prontos são da escola e ficam.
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
  delete from reports where author_id = v_user and not ready;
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
