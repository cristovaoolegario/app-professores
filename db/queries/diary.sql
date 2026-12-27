-- name: GetCourse :one
select c.id, c.class_id, c.planned_periods, k.school_year
  from courses c join classes k on k.workspace_id = c.workspace_id and k.id = c.class_id
 where c.workspace_id = cur_ws() and c.id = @id;

-- name: ListLessons :many
select id, course_id, held_on, starts_at::text as starts_at, periods, topic, content_taught,
       attendance_taken_at, cancelled_at, cancel_reason, version
  from lessons where workspace_id = cur_ws() and course_id = @course_id
 order by held_on, starts_at;

-- name: CreateLesson :one
insert into lessons (workspace_id, course_id, class_id, held_on, starts_at, periods, topic)
values (cur_ws(), @course_id, @class_id, @held_on, @starts_at::text::time, @periods, @topic)
returning id, course_id, held_on, starts_at::text as starts_at, periods, topic, content_taught,
          attendance_taken_at, cancelled_at, cancel_reason, version;

-- name: MarkAttendanceTaken :one
update lessons set attendance_taken_at = now()
 where workspace_id = cur_ws() and id = @id returning class_id;

-- name: UnmarkAttendanceTaken :one
update lessons set attendance_taken_at = null
 where workspace_id = cur_ws() and id = @id returning id;

-- name: ClearAttendance :exec
delete from attendance where workspace_id = cur_ws() and lesson_id = @lesson_id;

-- name: AddAttendance :exec
insert into attendance (workspace_id, lesson_id, class_id, student_id, mark)
values (cur_ws(), @lesson_id, @class_id, @student_id, @mark);

-- name: ListAttendance :many
select student_id, mark from attendance
 where workspace_id = cur_ws() and lesson_id = @lesson_id order by student_id;

-- name: GetLesson :one
select id from lessons where workspace_id = cur_ws() and id = @id;

-- name: ListAssessments :many
select id, term_id, kind, title, held_on, weight, max_score from assessments
 where workspace_id = cur_ws() and course_id = @course_id order by held_on nulls last, title;

-- name: CreateAssessment :one
-- O aparelho pode trazer o ID: assim lança notas nela antes de ela chegar aqui.
insert into assessments (id, workspace_id, course_id, class_id, term_id, kind, title, held_on, weight, max_score)
values (coalesce(sqlc.narg('id')::uuid, gen_random_uuid()), cur_ws(), @course_id, @class_id, @term_id, @kind, @title, @held_on, @weight, @max_score)
on conflict do nothing -- o mesmo envio, repetido ao mesmo tempo, ou outra recuperação
returning id, term_id, kind, title, held_on, weight, max_score;

-- name: GetAssessment :one
select id, class_id, course_id, term_id, kind, title, held_on, weight, max_score
  from assessments where workspace_id = cur_ws() and id = @id;

-- name: SetScore :one
insert into scores (workspace_id, assessment_id, class_id, student_id, value)
values (cur_ws(), @assessment_id, @class_id, @student_id, @value)
on conflict (workspace_id, assessment_id, student_id) do update set value = excluded.value
returning student_id, value, version;

-- name: LockAssessment :one
-- Quem grava notas ou muda a avaliação espera pela vez. Só quem dá a matéria.
select id from assessments where workspace_id = cur_ws() and id = @id for no key update;

-- name: GetScore :one
select value from scores
 where workspace_id = cur_ws() and assessment_id = @assessment_id and student_id = @student_id;

-- name: DeleteScore :execrows
delete from scores
 where workspace_id = cur_ws() and assessment_id = @assessment_id and student_id = @student_id;

-- name: CourseTerms :many
-- closed = o período já terminou, pela data do Brasil.
select id, number, (ends_on < (now() at time zone 'America/Sao_Paulo')::date)::boolean as closed
  from terms where workspace_id = cur_ws() and school_year = @school_year order by number;

-- name: CourseScores :many
select s.assessment_id, s.student_id, s.value
  from scores s join assessments a on a.workspace_id = s.workspace_id and a.id = s.assessment_id
 where s.workspace_id = cur_ws() and a.course_id = @course_id;

-- name: CourseAbsences :many
-- Em horas-aula: faltar a uma aula de dois períodos conta duas.
select t.student_id,
       coalesce(sum(l.periods) filter (where t.mark = 'absent'), 0)::int    as unjustified,
       coalesce(sum(l.periods) filter (where t.mark = 'justified'), 0)::int as justified
  from attendance t join lessons l on l.workspace_id = t.workspace_id and l.id = t.lesson_id
 where t.workspace_id = cur_ws() and l.course_id = @course_id
 group by t.student_id;

-- name: UpdateLesson :one
update lessons set
  held_on        = coalesce(sqlc.narg('held_on'), held_on),
  starts_at      = coalesce(sqlc.narg('starts_at')::text::time, starts_at),
  periods        = coalesce(sqlc.narg('periods'), periods),
  topic          = case when @set_topic::boolean then sqlc.narg('topic')::text else topic end,
  content_taught = case when @set_content_taught::boolean then sqlc.narg('content_taught')::text else content_taught end,
  cancelled_at   = case when sqlc.narg('cancelled')::boolean is null then cancelled_at
                        when sqlc.narg('cancelled')::boolean then coalesce(cancelled_at, now()) end,
  cancel_reason  = case when sqlc.narg('cancelled')::boolean is null then cancel_reason
                        when sqlc.narg('cancelled')::boolean then sqlc.narg('cancel_reason')::text end
 where workspace_id = cur_ws() and id = @id
returning id, course_id, held_on, starts_at::text as starts_at, periods, topic, content_taught,
          attendance_taken_at, cancelled_at, cancel_reason, version;

-- name: LockContent :one
select coalesce(content_taught, '')::text as content_taught
  from lessons where workspace_id = cur_ws() and id = @id for update;

-- name: DeleteLesson :execrows
delete from lessons where workspace_id = cur_ws() and id = @id;

-- name: UpdateAssessment :one
update assessments set
  term_id   = coalesce(sqlc.narg('term_id'), term_id),
  kind      = coalesce(sqlc.narg('kind'), kind),
  title     = coalesce(sqlc.narg('title'), title),
  held_on   = case when @set_held_on::boolean then sqlc.narg('held_on')::date else held_on end,
  weight    = coalesce(sqlc.narg('weight'), weight),
  max_score = coalesce(sqlc.narg('max_score'), max_score)
 where workspace_id = cur_ws() and id = @id
returning id, term_id, kind, title, held_on, weight, max_score;

-- name: DeleteAssessment :execrows
delete from assessments where workspace_id = cur_ws() and id = @id;

-- name: PendingAssessments :many
-- Avaliações já feitas com notas por lançar, nas matérias de quem pergunta.
-- joined_on não conta, a não ser numa mudança de turma: quem cola a lista a meio do ano fica com a data desse dia.
select a.id, a.title, a.held_on, c.id as course_id, c.subject,
       k.id as class_id, k.name as class_name, count(*)::int as missing
  from assessments a
  join courses c on c.workspace_id = a.workspace_id and c.id = a.course_id
  join classes k on k.workspace_id = a.workspace_id and k.id = a.class_id
  join enrollments e on e.workspace_id = a.workspace_id and e.class_id = a.class_id and e.left_on is null
 where a.workspace_id = cur_ws() and c.teacher_id = cur_user() and k.archived_at is null
   and a.kind = 'regular'
   and (e.transferred_from is null or a.held_on >= e.joined_on) -- as anteriores fizeram-nas na outra turma
   and a.held_on <= coalesce(sqlc.narg('date')::date, (now() at time zone 'America/Sao_Paulo')::date)
   and not exists (select 1 from scores s where s.workspace_id = a.workspace_id
                      and s.assessment_id = a.id and s.student_id = e.student_id)
 group by a.id, c.id, k.id
 order by a.held_on, k.name, a.title;

-- name: MyAbsences :many
-- Faltas em horas-aula de quem está nas turmas de quem pergunta.
select c.id as course_id, c.subject, c.planned_periods, k.id as class_id, k.name as class_name,
       s.id as student_id, s.name,
       coalesce(sum(l.periods) filter (where t.mark = 'absent'), 0)::int    as unjustified,
       coalesce(sum(l.periods) filter (where t.mark = 'justified'), 0)::int as justified
  from attendance t
  join lessons l on l.workspace_id = t.workspace_id and l.id = t.lesson_id
  join courses c on c.workspace_id = l.workspace_id and c.id = l.course_id
  join classes k on k.workspace_id = l.workspace_id and k.id = l.class_id
  join enrollments e on e.workspace_id = t.workspace_id and e.class_id = t.class_id
   and e.student_id = t.student_id and e.left_on is null
  join students s on s.workspace_id = t.workspace_id and s.id = t.student_id
 where t.workspace_id = cur_ws() and c.teacher_id = cur_user() and k.archived_at is null
 group by c.id, k.id, s.id
 order by k.name, c.subject, s.name;

-- name: LockLesson :one
select (attendance_taken_at is not null)::boolean as taken
  from lessons where workspace_id = cur_ws() and id = @id for update;
