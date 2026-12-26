-- name: SetContext :exec
select set_config('app.user_id', @user_id::text, true),
       set_config('app.workspace_id', @workspace_id::text, true);

-- name: RequestLink :one
select auth_request_link(@email::text, @token_hash::bytea)::boolean as allowed;

-- name: Login :one
select l::uuid as user_id from auth_login(@token_hash::bytea, @session_hash::bytea) l;

-- name: SessionUser :one
select s::uuid as user_id from auth_session_user(@session_hash::bytea) s;

-- name: Logout :exec
select auth_logout(@session_hash::bytea);

-- name: AcceptInvite :one
select a::uuid as workspace_id from accept_invite(@invite_id::uuid) a;

-- name: Me :one
select id, email, name from users where id = cur_user();

-- name: RenameMe :one
update users set name = @name where id = cur_user() returning id, email, name;

-- name: MyWorkspaces :many
select w.id, w.kind, w.name, m.role
  from memberships m join workspaces w on w.id = m.workspace_id
 where m.user_id = cur_user() and m.ended_at is null
 order by w.kind desc, w.name;

-- name: MyInvites :many
select i.id, w.name as workspace_name, i.role, i.expires_at
  from invites i join workspaces w on w.id = i.workspace_id
 order by i.created_at;

-- name: LoginGoogle :one
select l::uuid as user_id
  from auth_login_google(@subject::text, @email::text, @name::text, @session_hash::bytea) l;

-- name: DeleteAccount :one
select delete_account(@email::text)::boolean as deleted;
