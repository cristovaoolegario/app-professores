-- name: ListBilling :many
-- Turmas antigas com o nome da escola escrito não são aulas particulares.
select b.course_id::uuid as course_id, k.id as class_id, k.name as class_name, c.subject, b.month::date as month, b.days::date[] as days,
       b.unpriced::int as unpriced, b.absences::int as absences, b.total::int as total, b.paid::int as paid, b.paid_on,
       due_on(b.month::date)::date as due_on
  from billing b
  join courses c on c.workspace_id = b.workspace_id and c.id = b.course_id
  join classes k on k.workspace_id = c.workspace_id and k.id = c.class_id
 where b.workspace_id = cur_ws() and k.school_name is null and bills_lessons()
 order by b.month, k.name, c.subject, c.id;

-- name: ListPrices :many
select course_id, valid_from, cents from lesson_prices where workspace_id = cur_ws() order by course_id, valid_from;

-- name: MonthTotal :one
select total::int as total from billing
 where workspace_id = cur_ws() and course_id = @course_id::uuid and month = @month::date;

-- name: SetPrice :one
insert into lesson_prices (workspace_id, course_id, valid_from, cents)
values (cur_ws(), @course_id, @valid_from, @cents)
on conflict (course_id, valid_from) do update set cents = excluded.cents
returning course_id, valid_from, cents;

-- name: DeletePrice :execrows
delete from lesson_prices where workspace_id = cur_ws() and course_id = @course_id and valid_from = @valid_from;

-- name: SetPayment :one
insert into payments (workspace_id, course_id, month, cents, paid_on)
values (cur_ws(), @course_id, @month, @cents, @paid_on)
on conflict (course_id, month) do update set cents = excluded.cents, paid_on = excluded.paid_on
returning course_id, month, cents, paid_on;

-- name: DeletePayment :execrows
delete from payments where workspace_id = cur_ws() and course_id = @course_id and month = @month;

-- name: LateBills :many
-- O que já venceu e falta receber. Sem o valor: Hoje pode estar à vista da turma.
-- Se há aulas sem valor, a conta ainda não está certa para se cobrar.
select b.course_id::uuid as course_id, c.subject, k.id as class_id, k.name as class_name,
       b.month::date as month, due_on(b.month::date)::date as due_on
  from billing b
  join courses c on c.workspace_id = b.workspace_id and c.id = b.course_id
  join classes k on k.workspace_id = c.workspace_id and k.id = c.class_id
 where b.workspace_id = cur_ws() and k.school_name is null and bills_lessons()
   and b.total > b.paid and b.unpriced = 0
   and due_on(b.month::date) < coalesce(sqlc.narg('date')::date, (now() at time zone 'America/Sao_Paulo')::date)
 order by b.month, k.name, c.subject, c.id;

-- name: GetBillingSettings :one
-- Sem nada guardado, a chave vem vazia e o dia é o de costume.
select coalesce(s.pix_kind, '')::text as pix_kind, coalesce(s.pix_key, '')::text as pix_key,
       coalesce(s.pix_name, '')::text as pix_name, coalesce(s.pix_city, '')::text as pix_city, due_day()::int as due_day
  from (select cur_ws() as id) w left join billing_settings s on s.workspace_id = w.id;

-- name: SetBillingSettings :one
insert into billing_settings (workspace_id, pix_kind, pix_key, pix_name, pix_city, due_day)
values (cur_ws(), @pix_kind, @pix_key, @pix_name, @pix_city, @due_day)
on conflict (workspace_id) do update set pix_kind = excluded.pix_kind, pix_key = excluded.pix_key,
  pix_name = excluded.pix_name, pix_city = excluded.pix_city, due_day = excluded.due_day
returning pix_kind, pix_key, pix_name, pix_city, due_day;
