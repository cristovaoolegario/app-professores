-- As regras de leitura (RLS) já escondem os rascunhos dos outros.

-- name: ListReports :many
-- Um por aluno. Havendo um pronto e um rascunho de quem pergunta, vale o pronto.
-- author é quem o assina; vazio se a conta já não existe.
select distinct on (r.student_id) r.student_id, r.body, r.ready, r.rev,
       (case when u.email like 'excluida-%' then '' else coalesce(u.name, '') end)::text as author
  from reports r left join users u on u.id = r.author_id
 where r.workspace_id = cur_ws() and r.course_id = @course_id and r.term_id = @term_id
 order by r.student_id, r.ready desc;

-- name: TermAttendance :many
-- Em horas-aula, só as aulas do período com chamada feita e, para quem mudou de
-- turma, só as do tempo em que cá esteve.
select e.student_id,
       coalesce(sum(l.periods), 0)::int                                    as given,
       coalesce(sum(l.periods) filter (where t.mark = 'absent'), 0)::int    as unjustified,
       coalesce(sum(l.periods) filter (where t.mark = 'justified'), 0)::int as justified
  from enrollments e
  join terms p on p.workspace_id = e.workspace_id and p.id = @term_id
  join lessons l on l.workspace_id = e.workspace_id and l.course_id = @course_id and l.attendance_taken_at is not null
   and l.held_on between p.starts_on and p.ends_on
   and (e.transferred_from is null or l.held_on >= e.joined_on) and (e.left_on is null or l.held_on < e.left_on)
  left join attendance t on t.workspace_id = l.workspace_id and t.lesson_id = l.id and t.student_id = e.student_id
 where e.workspace_id = cur_ws() and e.class_id = @class_id
 group by e.student_id;

-- name: TermNotes :many
-- Quantas anotações de quem pergunta há neste período sobre cada aluno.
select n.student_id, count(*)::int as notes
  from student_notes n
  join terms p on p.workspace_id = n.workspace_id and p.id = @term_id and n.held_on between p.starts_on and p.ends_on
  join enrollments e on e.workspace_id = n.workspace_id and e.student_id = n.student_id
 where n.workspace_id = cur_ws() and e.class_id = @class_id
 group by n.student_id;

-- name: CreateReport :one
-- Sem linhas = já há um.
insert into reports (workspace_id, course_id, class_id, term_id, student_id, author_id, body, ready)
select cur_ws(), @course_id, @class_id, @term_id, @student_id, cur_user(), @body, @ready
 where not exists (select 1 from reports r where r.workspace_id = cur_ws() and r.course_id = @course_id
                      and r.term_id = @term_id and r.student_id = @student_id)
on conflict do nothing
returning rev;

-- name: UpdateReport :one
-- Só grava por cima da versão que quem envia viu (base). Sem linhas = já é outra.
update reports set body = @body, ready = @ready, author_id = cur_user(), rev = gen_random_uuid()
 where workspace_id = cur_ws() and course_id = @course_id and term_id = @term_id and student_id = @student_id and rev = @base
returning rev;

-- name: SameReport :one
-- O parecer guardado, se já for igual ao que se envia (o pedido repetiu-se).
select rev from reports
 where workspace_id = cur_ws() and course_id = @course_id and term_id = @term_id and student_id = @student_id
   and author_id = cur_user() and body = @body and ready = @ready;

-- name: ReportPaper :one
-- O que vai no papel. Numa aula particular não há nome de escola.
select c.subject, k.name as class_name, k.school_year,
       coalesce(k.school_name, case when w.kind = 'personal' then '' else w.name end)::text as school
  from courses c
  join classes k on k.workspace_id = c.workspace_id and k.id = c.class_id
  join workspaces w on w.id = c.workspace_id
 where c.workspace_id = cur_ws() and c.id = @id;

-- name: StudentHasReports :one
select student_has_reports(@student_id::uuid)::boolean;

-- name: ClassHasReports :one
select class_has_reports(@class_id::uuid)::boolean;

-- name: TeachesCourse :one
select teaches_course(@id::uuid)::boolean;

-- name: DropOldDraft :exec
-- Quem volta a uma matéria e muda o parecer pronto de outra pessoa pode ter cá um
-- rascunho antigo; o pronto fica no lugar dele.
delete from reports d using reports r
 where d.workspace_id = cur_ws() and d.course_id = @course_id and d.term_id = @term_id and d.student_id = @student_id
   and d.author_id = cur_user() and not d.ready
   and r.workspace_id = d.workspace_id and r.course_id = d.course_id and r.term_id = d.term_id and r.student_id = d.student_id
   and r.ready and r.rev = @base;
