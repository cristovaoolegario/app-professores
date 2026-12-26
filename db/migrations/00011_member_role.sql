-- +goose Up
-- +goose StatementBegin

-- Só o admin muda o papel de um membro, e a escola fica sempre com um admin.
-- Sem linhas = a pessoa não é membro.
create function set_member_role(p_user uuid, p_role member_role) returns setof uuid
language plpgsql security definer set search_path = public, pg_temp as $$
begin
  -- Como em end_membership: dois admins não perdem o papel ao mesmo tempo.
  perform 1 from workspaces where id = cur_ws() for update;
  if cur_role() is distinct from 'admin' then
    raise exception 'sem permissão' using errcode = 'insufficient_privilege';
  end if;
  update memberships set role = p_role
   where workspace_id = cur_ws() and user_id = p_user and ended_at is null;
  if not found then return; end if;
  if not exists (
    select 1 from memberships
     where workspace_id = cur_ws() and role = 'admin' and ended_at is null) then
    raise exception 'o espaço ficaria sem admin' using errcode = 'object_not_in_prerequisite_state';
  end if;
  return next p_user;
end $$;

revoke execute on function set_member_role(uuid, member_role) from public;
grant execute on function set_member_role(uuid, member_role) to app_user;
-- +goose StatementEnd
