-- Como o professor recebe as aulas particulares: chave Pix e dia do vencimento.

-- +goose Up
-- +goose StatementBegin

-- A chave entra já no formato do Pix (celular com +55, só os números do CPF),
-- que é o que vai no código. Nome e cidade são obrigatórios nesse código.
create table billing_settings (
  workspace_id uuid primary key references workspaces on delete cascade,
  pix_kind     text not null,
  pix_key      text not null,
  pix_name     text not null check (length(pix_name) between 1 and 100),
  pix_city     text not null check (length(pix_city) between 1 and 100),
  due_day      int  not null check (due_day between 1 and 28),
  constraint billing_settings_pix_key check (length(pix_key) <= 77 and coalesce(pix_key ~ case pix_kind
    when 'email'  then '^[a-z0-9.!#$%&''*+/=?^_`{|}~-]+@[a-z0-9-]+(\.[a-z0-9-]+)+$'
    when 'phone'  then '^\+55[1-9][0-9]{9,10}$'
    when 'cpf'    then '^[0-9]{11}$'
    when 'cnpj'   then '^[0-9A-Z]{12}[0-9]{2}$'
    when 'random' then '^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$'
  end, false))
);

alter table billing_settings enable row level security;
create policy billing_settings_own on billing_settings for all
  using (workspace_id = cur_ws() and bills_lessons()) with check (workspace_id = cur_ws() and bills_lessons());
grant select, insert, update, delete on billing_settings to app_user;

-- Um mês vence no mês seguinte, para todos os alunos no mesmo dia; enquanto o
-- professor não o disser, a 10.
create function due_day() returns int
language sql stable set search_path = public, pg_temp as $$
  select coalesce((select due_day from billing_settings where workspace_id = cur_ws()), 10)
$$;
create function due_on(p_month date) returns date
language sql stable set search_path = public, pg_temp as $$
  select (p_month + interval '1 month')::date + due_day() - 1
$$;
revoke execute on function due_day(), due_on(date) from public;
grant execute on function due_day(), due_on(date) to app_user;
-- +goose StatementEnd
