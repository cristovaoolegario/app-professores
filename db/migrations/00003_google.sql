-- Login com Google. A conta é a mesma do link por e-mail.

-- +goose Up
-- +goose StatementBegin

-- Parte comum aos dois logins. Só as funções auth_* a chamam, nunca a aplicação.
create function start_session(p_user uuid, p_session_hash bytea) returns void
language plpgsql set search_path = public, pg_temp as $$
declare
  v_ws uuid;
begin
  perform 1 from users where id = p_user for update;
  if not exists (select 1 from memberships m join workspaces w on w.id = m.workspace_id
                  where m.user_id = p_user and w.kind = 'personal') then
    insert into workspaces (kind, name) values ('personal', 'Meu espaço') returning id into v_ws;
    insert into memberships (workspace_id, user_id, role) values (v_ws, p_user, 'admin');
  end if;
  delete from sessions where expires_at < now();
  insert into sessions (token_hash, user_id) values (p_session_hash, p_user);
end $$;

create or replace function auth_login(p_token_hash bytea, p_session_hash bytea) returns setof uuid
language plpgsql security definer set search_path = public, pg_temp as $$
declare
  v_email text;
  v_user  uuid;
begin
  update login_tokens set used_at = now()
   where token_hash = p_token_hash and used_at is null and expires_at > now()
   returning email into v_email;
  if not found then return; end if;

  insert into users (email, name) values (v_email, split_part(v_email, '@', 1))
    on conflict (lower(email)) do nothing;
  select id into v_user from users where lower(email) = v_email;
  perform start_session(v_user, p_session_hash);
  return next v_user;
end $$;

-- Quem já entrou com este Google é reconhecido pelo subject, mesmo que o e-mail
-- tenha mudado. Na primeira vez, liga à conta com o mesmo e-mail ou cria uma.
-- p_email vazio = a Google não garante de quem é o e-mail: não liga nem cria.
-- Sem linhas = recusado (inclui e-mail já ligado a outra conta Google).
create function auth_login_google(p_subject text, p_email text, p_name text, p_session_hash bytea)
returns setof uuid
language plpgsql security definer set search_path = public, pg_temp as $$
declare
  v_user uuid;
begin
  select id into v_user from users where google_subject = p_subject;
  if not found then
    if p_email = '' then return; end if;
    insert into users (email, name) values (lower(p_email), p_name)
      on conflict (lower(email)) do nothing;
    update users set google_subject = p_subject
     where lower(email) = lower(p_email) and (google_subject is null or google_subject = p_subject)
     returning id into v_user;
    if not found then return; end if;
  end if;
  perform start_session(v_user, p_session_hash);
  return next v_user;
end $$;

revoke execute on function
  start_session(uuid, bytea), auth_login_google(text, text, text, bytea) from public;
grant execute on function auth_login_google(text, text, text, bytea) to app_user;
-- +goose StatementEnd
