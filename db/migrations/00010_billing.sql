-- Cobrança das aulas particulares: valor por aula e meses pagos.

-- +goose Up
-- +goose StatementBegin

-- O valor vale a partir de um dia: mudá-lo não mexe nos meses anteriores.
create table lesson_prices (
  workspace_id uuid not null,
  course_id    uuid not null,
  valid_from   date not null,
  cents        int  not null check (cents between 0 and 1000000), -- centavos; 0 = não se cobra
  primary key (course_id, valid_from),
  foreign key (workspace_id, course_id) references courses (workspace_id, id) on delete cascade
);

-- Quanto se recebeu por um mês. Guarda o valor: se depois entrar mais uma aula
-- nesse mês, vê-se que falta receber.
create table payments (
  workspace_id uuid not null,
  course_id    uuid not null,
  month        date not null check (extract(day from month) = 1),
  cents        int  not null check (cents > 0),
  paid_on      date not null,
  primary key (course_id, month),
  foreign key (workspace_id, course_id) references courses (workspace_id, id) on delete cascade
);

-- Só no espaço das aulas particulares; numa escola ninguém cobra por aula.
create function bills_lessons() returns boolean
language sql stable security definer set search_path = public, pg_temp as $$
  select exists (select 1 from workspaces where id = cur_ws() and kind = 'personal') and coalesce(cur_role() = 'admin', false)
$$;
revoke execute on function bills_lessons() from public;
grant execute on function bills_lessons() to app_user;

alter table lesson_prices enable row level security;
alter table payments      enable row level security;
create policy lesson_prices_own on lesson_prices for all
  using (workspace_id = cur_ws() and bills_lessons()) with check (workspace_id = cur_ws() and bills_lessons());
create policy payments_own on payments for all
  using (workspace_id = cur_ws() and bills_lessons()) with check (workspace_id = cur_ws() and bills_lessons());
grant select, insert, update, delete on lesson_prices, payments to app_user;

-- Uma linha por matéria e mês com aulas dadas ou pagamento. Só contam as aulas
-- com chamada feita. As regras de leitura são as de quem consulta.
create view billing with (security_invoker = true) as
with given as (
  select l.workspace_id, l.course_id, l.held_on,
         (select p.cents from lesson_prices p where p.course_id = l.course_id and p.valid_from <= l.held_on
           order by p.valid_from desc limit 1) as cents,
         exists (select 1 from attendance a where a.workspace_id = l.workspace_id and a.lesson_id = l.id) as absent
    from lessons l where l.attendance_taken_at is not null
), months as (
  select workspace_id, course_id, date_trunc('month', held_on)::date as month,
         array_agg(held_on order by held_on) as days,
         count(*) filter (where cents is null)::int as unpriced,
         count(*) filter (where absent)::int as absences,
         coalesce(sum(cents), 0)::int as total
    from given group by 1, 2, 3
)
select coalesce(m.workspace_id, p.workspace_id) as workspace_id, coalesce(m.course_id, p.course_id) as course_id,
       coalesce(m.month, p.month) as month, coalesce(m.days, '{}') as days, coalesce(m.unpriced, 0) as unpriced,
       coalesce(m.absences, 0) as absences, coalesce(m.total, 0) as total, coalesce(p.cents, 0) as paid, p.paid_on
  from months m
  full join payments p on p.workspace_id = m.workspace_id and p.course_id = m.course_id and p.month = m.month;
grant select on billing to app_user;
-- +goose StatementEnd
