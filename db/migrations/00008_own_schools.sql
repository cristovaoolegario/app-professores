-- Escolas que não usam o app: cada professor cria as suas, com os seus
-- períodos, feriados e regras. São espaços só dele; can_invite continua a
-- aceitar apenas 'school', por isso não dá para lá convidar ninguém.

-- +goose Up
-- +goose StatementBegin
alter type workspace_kind add value 'own_school';

create function create_own_school(p_name text) returns uuid
language plpgsql security definer set search_path = public, pg_temp as $$
declare
  v_ws uuid;
begin
  -- Um pedido de cada vez, para o limite e o nome valerem.
  perform 1 from users where id = cur_user() for update;
  if not found then
    raise exception 'sem sessão' using errcode = 'insufficient_privilege';
  end if;
  if exists (select 1 from memberships m join workspaces w on w.id = m.workspace_id
              where m.user_id = cur_user() and m.ended_at is null
                and w.kind <> 'personal' and lower(w.name) = lower(p_name)) then
    raise exception 'escola repetida' using errcode = 'unique_violation';
  end if;
  if (select count(*) from memberships m join workspaces w on w.id = m.workspace_id
       where m.user_id = cur_user() and w.kind = 'own_school') >= 20 then
    raise exception 'escolas a mais' using errcode = 'check_violation';
  end if;
  insert into workspaces (kind, name) values ('own_school', p_name) returning id into v_ws;
  insert into memberships (workspace_id, user_id, role) values (v_ws, cur_user(), 'admin');
  return v_ws;
end $$;

-- Só uma escola própria e sem turmas, nem arquivadas. Sem linhas = não apagou.
create function delete_own_school() returns setof uuid
language plpgsql security definer set search_path = public, pg_temp as $$
begin
  if cur_role() is distinct from 'admin' then
    raise exception 'sem permissão' using errcode = 'insufficient_privilege';
  end if;
  return query delete from workspaces w
    where w.id = cur_ws() and w.kind = 'own_school'
      and not exists (select 1 from classes k where k.workspace_id = w.id)
    returning w.id;
end $$;

revoke execute on function create_own_school(text), delete_own_school() from public;
grant execute on function create_own_school(text), delete_own_school() to app_user;
-- +goose StatementEnd
