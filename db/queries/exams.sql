-- name: ListExams :many
-- As provas de uma matéria ou, sem ela, as de todas as que a pessoa dá, para copiar.
select e.id, e.course_id, e.topic, e.held_on, e.max_score, e.assessment_id, c.subject, k.name as class_name, k.school_year,
       jsonb_array_length(e.questions)::int as questions,
       coalesce((select sum((q->>'points')::int) from jsonb_array_elements(e.questions) q), 0)::int as points
  from exams e
  join courses c on c.workspace_id = e.workspace_id and c.id = e.course_id
  join classes k on k.workspace_id = c.workspace_id and k.id = c.class_id
 where e.workspace_id = cur_ws()
   and case when sqlc.narg('course_id')::uuid is null then c.teacher_id = cur_user() else e.course_id = sqlc.narg('course_id')::uuid end
 order by e.held_on desc nulls first, e.created_at desc, e.id;

-- name: GetExam :one
-- graded_* é o que está nas notas, que pode ter mudado depois.
select e.id, e.course_id, e.topic, e.held_on, e.max_score, e.questions, e.assessment_id, e.rev,
       a.held_on as graded_on, a.max_score as graded_max
  from exams e
  left join assessments a on a.workspace_id = e.workspace_id and a.id = e.assessment_id
 where e.workspace_id = cur_ws() and e.id = @id;

-- name: ExamPaper :one
-- O que vai no papel. Numa aula particular não há nome de escola.
select e.topic, e.held_on, e.questions, c.subject, k.name as class_name,
       coalesce(k.school_name, case when w.kind = 'personal' then '' else w.name end)::text as school
  from exams e
  join courses c on c.workspace_id = e.workspace_id and c.id = e.course_id
  join classes k on k.workspace_id = c.workspace_id and k.id = c.class_id
  join workspaces w on w.id = e.workspace_id
 where e.workspace_id = cur_ws() and e.id = @id;

-- name: PutExam :one
-- Só grava por cima da versão que quem envia viu (base). Sem linhas = já é outra.
insert into exams (id, workspace_id, course_id, topic, held_on, max_score, questions)
values (@id, cur_ws(), @course_id, @topic, @held_on, @max_score, @questions)
on conflict (id) do update
   set topic = excluded.topic, held_on = excluded.held_on, max_score = excluded.max_score,
       questions = excluded.questions, rev = gen_random_uuid()
 where exams.rev = sqlc.narg('base')::uuid and exams.course_id = excluded.course_id
returning rev;

-- name: SameExam :one
-- A prova guardada, se já for igual à que se envia (o pedido repetiu-se).
select rev from exams
 where workspace_id = cur_ws() and id = @id and course_id = @course_id and topic = @topic
   and held_on is not distinct from @held_on::date and max_score = @max_score and questions = @questions;

-- name: DeleteExam :execrows
delete from exams where workspace_id = cur_ws() and id = @id;

-- name: LockExam :one
-- Quem a põe nas notas espera pela vez, para não criar duas colunas. Só quem dá a matéria.
select e.topic, e.held_on, e.max_score, e.assessment_id
  from exams e where e.workspace_id = cur_ws() and e.id = @id for update;

-- name: SetExamAssessment :exec
update exams set assessment_id = @assessment_id where workspace_id = cur_ws() and id = @id;
