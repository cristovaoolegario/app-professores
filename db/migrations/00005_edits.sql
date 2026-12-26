-- Correções e saídas.

-- +goose Up
-- +goose StatementBegin

-- Baixar a nota máxima não pode deixar notas já lançadas acima dela.
create function check_max_score() returns trigger
language plpgsql security definer set search_path = public, pg_temp as $$
begin
  if exists (select 1 from scores
              where workspace_id = new.workspace_id and assessment_id = new.id
                and value > new.max_score) then
    raise exception 'há notas acima do novo máximo' using errcode = 'check_violation';
  end if;
  return new;
end $$;
create trigger assessments_max before update of max_score on assessments
  for each row execute function check_max_score();

-- O admin tira qualquer membro; os outros só saem eles próprios. O histórico
-- fica. Sem linhas = não é membro ativo. 55000 = ficaria sem nenhum admin.
create function end_membership(p_user uuid) returns setof uuid
language plpgsql security definer set search_path = public, pg_temp as $$
declare
  v_role member_role;
begin
  -- Um de cada vez: dois admins não se tiram um ao outro ao mesmo tempo.
  perform 1 from workspaces where id = cur_ws() for update;
  if cur_role() is null or (cur_role() <> 'admin' and p_user <> cur_user()) then
    raise exception 'sem permissão' using errcode = 'insufficient_privilege';
  end if;
  update memberships set ended_at = now()
   where workspace_id = cur_ws() and user_id = p_user and ended_at is null
   returning role into v_role;
  if not found then return; end if;
  if v_role = 'admin' and not exists (
    select 1 from memberships
     where workspace_id = cur_ws() and role = 'admin' and ended_at is null) then
    raise exception 'o espaço ficaria sem admin' using errcode = 'object_not_in_prerequisite_state';
  end if;
  return next p_user;
end $$;

revoke execute on function end_membership(uuid) from public;
grant execute on function end_membership(uuid) to app_user;
-- +goose StatementEnd
