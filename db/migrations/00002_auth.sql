-- Login por link de e-mail, sessões e convites.
--
-- A aplicação (app_user) não lê nem escreve login_tokens e sessions: só chama
-- as funções auth_*. Os tokens são guardados como SHA-256, nunca em claro.

-- +goose Up
-- +goose StatementBegin
create table login_tokens (
  token_hash bytea primary key,
  email      text not null,
  created_at timestamptz not null default now(),
  expires_at timestamptz not null default now() + interval '15 minutes',
  used_at    timestamptz
);
create index login_tokens_email on login_tokens (email, created_at);

create table sessions (
  token_hash bytea primary key,
  user_id    uuid not null references users on delete cascade,
  created_at timestamptz not null default now(),
  expires_at timestamptz not null default now() + interval '30 days'
);
create index sessions_user on sessions (user_id);

create table invites (
  id           uuid primary key default gen_random_uuid(),
  workspace_id uuid not null references workspaces on delete cascade,
  email        text not null check (email = lower(email)),
  role         member_role not null,
  created_at   timestamptz not null default now(),
  expires_at   timestamptz not null default now() + interval '14 days',
  accepted_at  timestamptz
);
-- Convidar de novo renova o convite pendente em vez de criar outro.
create unique index invites_pending on invites (workspace_id, email) where accepted_at is null;

alter table login_tokens enable row level security; -- sem políticas: ninguém além do dono
alter table sessions     enable row level security;
alter table invites      enable row level security;

---------------------------------------------------------------------------
-- Funções de login
---------------------------------------------------------------------------

-- false = já houve 3 pedidos para este e-mail nos últimos 15 minutos.
create function auth_request_link(p_email text, p_token_hash bytea) returns boolean
language plpgsql security definer set search_path = public, pg_temp as $$
begin
  perform pg_advisory_xact_lock(hashtextextended(lower(p_email), 0));
  delete from login_tokens where expires_at < now() - interval '1 day';
  if (select count(*) from login_tokens
       where email = lower(p_email) and created_at > now() - interval '15 minutes') >= 3 then
    return false;
  end if;
  insert into login_tokens (token_hash, email) values (p_token_hash, lower(p_email));
  return true;
end $$;

-- Troca um link válido por uma sessão. Na primeira vez cria a conta e o espaço
-- pessoal. Sem linhas = link inválido, usado ou expirado.
create function auth_login(p_token_hash bytea, p_session_hash bytea) returns setof uuid
language plpgsql security definer set search_path = public, pg_temp as $$
declare
  v_email text;
  v_user  uuid;
  v_ws    uuid;
begin
  update login_tokens set used_at = now()
   where token_hash = p_token_hash and used_at is null and expires_at > now()
   returning email into v_email;
  if not found then return; end if;

  insert into users (email, name) values (v_email, split_part(v_email, '@', 1))
    on conflict (lower(email)) do nothing;
  select id into v_user from users where lower(email) = v_email for update;

  if not exists (select 1 from memberships m join workspaces w on w.id = m.workspace_id
                  where m.user_id = v_user and w.kind = 'personal') then
    insert into workspaces (kind, name) values ('personal', 'Meu espaço') returning id into v_ws;
    insert into memberships (workspace_id, user_id, role) values (v_ws, v_user, 'admin');
  end if;

  delete from sessions where expires_at < now();
  insert into sessions (token_hash, user_id) values (p_session_hash, v_user);
  return next v_user;
end $$;

create function auth_session_user(p_session_hash bytea) returns setof uuid
language sql stable security definer set search_path = public, pg_temp as $$
  select user_id from sessions where token_hash = p_session_hash and expires_at > now()
$$;

create function auth_logout(p_session_hash bytea) returns void
language sql security definer set search_path = public, pg_temp as $$
  delete from sessions where token_hash = p_session_hash
$$;

---------------------------------------------------------------------------
-- Convites
---------------------------------------------------------------------------

-- Só o admin de uma escola convida, e não convida quem já é membro ativo.
create function can_invite(p_email text) returns boolean
language sql stable security definer set search_path = public, pg_temp as $$
  select coalesce(cur_role() = 'admin', false)
     and exists (select 1 from workspaces where id = cur_ws() and kind = 'school')
     and not exists (select 1 from memberships m join users u on u.id = m.user_id
                      where m.workspace_id = cur_ws() and m.ended_at is null
                        and lower(u.email) = p_email)
$$;

create policy invites_read on invites for select
  using (workspace_id = cur_ws() and cur_role() = 'admin');
create policy invites_insert on invites for insert
  with check (workspace_id = cur_ws() and can_invite(email));
create policy invites_update on invites for update
  using (workspace_id = cur_ws() and cur_role() = 'admin')
  with check (workspace_id = cur_ws() and can_invite(email));
create policy invites_delete on invites for delete
  using (workspace_id = cur_ws() and cur_role() = 'admin');

-- O utilizador da sessão aceita um convite feito ao e-mail dele.
-- Sem linhas = não existe, expirou ou é de outra pessoa.
create function accept_invite(p_invite uuid) returns setof uuid
language plpgsql security definer set search_path = public, pg_temp as $$
declare
  v invites;
begin
  update invites i set accepted_at = now()
    from users u
   where i.id = p_invite and u.id = cur_user() and i.email = lower(u.email)
     and i.accepted_at is null and i.expires_at > now()
   returning i.* into v;
  if not found then return; end if;
  -- Quem saiu volta com o papel do convite; quem já é membro mantém o que tem.
  insert into memberships (workspace_id, user_id, role)
    values (v.workspace_id, cur_user(), v.role)
    on conflict (workspace_id, user_id)
    do update set role = excluded.role, ended_at = null
     where memberships.ended_at is not null;
  return next v.workspace_id;
end $$;

---------------------------------------------------------------------------
-- Sem espaço escolhido, cada um vê a própria lista: os espaços de que é
-- membro e os convites pendentes. Com espaço escolhido, nada disto se aplica.
---------------------------------------------------------------------------

create policy members_read_own on memberships for select
  using (cur_ws() is null and user_id = cur_user() and ended_at is null);
create policy invites_read_own on invites for select
  using (cur_ws() is null and accepted_at is null and expires_at > now()
         and email = (select lower(u.email) from users u where u.id = cur_user()));
create policy ws_read_own on workspaces for select using (cur_ws() is null and (
  exists (select 1 from memberships m where m.workspace_id = workspaces.id and m.user_id = cur_user())
  or exists (select 1 from invites i where i.workspace_id = workspaces.id)));

create policy users_update_self on users for update
  using (id = cur_user()) with check (id = cur_user());

revoke execute on function
  auth_request_link(text, bytea), auth_login(bytea, bytea), auth_session_user(bytea),
  auth_logout(bytea), accept_invite(uuid), can_invite(text) from public;
grant execute on function
  auth_request_link(text, bytea), auth_login(bytea, bytea), auth_session_user(bytea),
  auth_logout(bytea), accept_invite(uuid), can_invite(text) to app_user;
grant select, delete on invites to app_user;
grant insert (workspace_id, email, role), update (role, created_at, expires_at) on invites to app_user;
grant update (name) on users to app_user;
-- +goose StatementEnd
