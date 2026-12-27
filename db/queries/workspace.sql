-- name: MyRole :one
select role from memberships
 where workspace_id = cur_ws() and user_id = cur_user() and ended_at is null;

-- name: GetWorkspace :one
select id, kind, name, pass_mark, recovery, justified_counts,
       absence_limit_percent, absence_warn_percent
  from workspaces where id = cur_ws();

-- name: UpdateWorkspace :one
update workspaces set
  name                  = coalesce(sqlc.narg('name'), name),
  pass_mark             = coalesce(sqlc.narg('pass_mark'), pass_mark),
  recovery              = coalesce(sqlc.narg('recovery'), recovery),
  justified_counts      = coalesce(sqlc.narg('justified_counts'), justified_counts),
  absence_limit_percent = coalesce(sqlc.narg('absence_limit_percent'), absence_limit_percent),
  absence_warn_percent  = coalesce(sqlc.narg('absence_warn_percent'), absence_warn_percent)
 where id = cur_ws()
returning id, kind, name, pass_mark, recovery, justified_counts,
          absence_limit_percent, absence_warn_percent;

-- name: ListMembers :many
-- O e-mail dos colegas, só para quem gere a escola.
select u.id, u.name, (case when can_manage() or u.id = cur_user() then u.email else '' end)::text as email, m.role
  from memberships m join users u on u.id = m.user_id
 where m.workspace_id = cur_ws() and m.ended_at is null
 order by u.name;

-- name: CreateInvite :one
insert into invites (workspace_id, email, role) values (cur_ws(), @email, @role)
on conflict (workspace_id, email) where accepted_at is null
do update set role = excluded.role, created_at = now(), expires_at = now() + interval '14 days'
returning id, email, role, expires_at;

-- name: ListTerms :many
select id, school_year, number, starts_on, ends_on from terms
 where workspace_id = cur_ws() order by school_year, number;

-- name: CreateTerm :one
insert into terms (workspace_id, school_year, number, starts_on, ends_on)
values (cur_ws(), @school_year, @number, @starts_on, @ends_on)
returning id, school_year, number, starts_on, ends_on;

-- name: ListClasses :many
select id, school_year, name, school_name, archived_at from classes
 where workspace_id = cur_ws() and (archived_at is not null) = @archived::boolean order by school_year desc, name;

-- name: CreateClass :one
insert into classes (workspace_id, school_year, name, school_name)
values (cur_ws(), @school_year, @name, @school_name)
returning id, school_year, name, school_name, archived_at;

-- name: ListStudents :many
select s.id, s.name, e.roll_number, e.joined_on, e.left_on,
       (e.transferred_from is not null)::boolean as transferred,
       f.name as from_class, coalesce(n.name, '')::text as to_class -- só para quem vê essas turmas
  from enrollments e join students s on s.workspace_id = e.workspace_id and s.id = e.student_id
  left join classes f on f.workspace_id = e.workspace_id and f.id = e.transferred_from
  left join lateral (
    select k.name from enrollments x join classes k on k.workspace_id = x.workspace_id and k.id = x.class_id
     where x.workspace_id = e.workspace_id and x.student_id = e.student_id and x.transferred_from = e.class_id
       and x.joined_on = e.left_on limit 1) n on true
 where e.workspace_id = cur_ws() and e.class_id = @class_id
 order by e.roll_number;

-- name: LockClass :exec
-- Quem dá números da chamada espera pela vez, senão dois alunos ficavam com o mesmo.
select 1 from classes where workspace_id = cur_ws() and id = @id for no key update;

-- name: LastRollNumber :one
-- Só depois de LockClass.
select coalesce(max(roll_number), 0)::int from enrollments
 where workspace_id = cur_ws() and class_id = @class_id;

-- name: CreateStudent :one
insert into students (workspace_id, name) values (cur_ws(), @name) returning id;

-- name: Enroll :exec
insert into enrollments (workspace_id, class_id, student_id, roll_number)
values (cur_ws(), @class_id, @student_id, @roll_number);

-- name: ListCourses :many
select c.id, c.class_id, c.teacher_id, c.subject, c.color, c.planned_periods,
       (select count(*) from enrollments e where e.workspace_id = c.workspace_id
           and e.class_id = c.class_id and e.left_on is null)::int as students
  from courses c join classes k on k.workspace_id = c.workspace_id and k.id = c.class_id
 where c.workspace_id = cur_ws() and (k.archived_at is not null) = @archived::boolean
 order by c.subject;

-- name: CreateCourse :one
insert into courses (workspace_id, class_id, teacher_id, subject, planned_periods)
values (cur_ws(), @class_id, @teacher_id, @subject, @planned_periods)
returning id, class_id, teacher_id, subject, color, planned_periods;

-- name: ListInvites :many
select id, email, role, expires_at from invites
 where workspace_id = cur_ws() and accepted_at is null order by created_at;

-- name: DeleteInvite :execrows
delete from invites where workspace_id = cur_ws() and id = @id and accepted_at is null;

-- name: IsMember :one
select exists (select 1 from memberships
  where workspace_id = cur_ws() and user_id = @user_id and ended_at is null)::boolean;

-- name: CoursesTaughtBy :many
select c.id, c.class_id, c.subject
  from courses c join classes k on k.workspace_id = c.workspace_id and k.id = c.class_id
 where c.workspace_id = cur_ws() and c.teacher_id = @teacher_id and k.archived_at is null
 order by c.subject;

-- name: EndMembership :one
select e::uuid as user_id from end_membership(@user_id::uuid) e;

-- name: UpdateTerm :one
update terms set starts_on = coalesce(sqlc.narg('starts_on'), starts_on),
                 ends_on   = coalesce(sqlc.narg('ends_on'), ends_on)
 where workspace_id = cur_ws() and id = @id
returning id, school_year, number, starts_on, ends_on;

-- name: PutTerm :one
insert into terms (workspace_id, school_year, number, starts_on, ends_on)
values (cur_ws(), @school_year, @number, @starts_on, @ends_on)
on conflict (workspace_id, school_year, number)
do update set starts_on = excluded.starts_on, ends_on = excluded.ends_on
returning id, school_year, number, starts_on, ends_on;

-- name: DeleteTermsAfter :exec
delete from terms where workspace_id = cur_ws() and school_year = @school_year and number > @number;

-- name: DeleteTerm :execrows
delete from terms where workspace_id = cur_ws() and id = @id;

-- name: ClassHasAssessments :one
select exists (select 1 from assessments
  where workspace_id = cur_ws() and class_id = @class_id)::boolean;

-- name: UpdateClass :one
update classes set
  school_year = coalesce(sqlc.narg('school_year'), school_year),
  name        = coalesce(sqlc.narg('name'), name),
  school_name = case when @set_school_name::boolean then sqlc.narg('school_name')::text else school_name end,
  archived_at = case when sqlc.narg('archived')::boolean is null then archived_at
                     when sqlc.narg('archived')::boolean then coalesce(archived_at, now()) end
 where workspace_id = cur_ws() and id = @id
returning id, school_year, name, school_name, archived_at;

-- name: DeleteClass :execrows
delete from classes where workspace_id = cur_ws() and id = @id;

-- name: UpdateCourse :one
update courses set
  teacher_id      = coalesce(sqlc.narg('teacher_id'), teacher_id),
  subject         = coalesce(sqlc.narg('subject'), subject),
  color           = coalesce(sqlc.narg('color'), color),
  planned_periods = coalesce(sqlc.narg('planned_periods'), planned_periods)
 where workspace_id = cur_ws() and id = @id
returning id, class_id, teacher_id, subject, color, planned_periods;

-- name: DeleteCourse :execrows
delete from courses where workspace_id = cur_ws() and id = @id;

-- name: RenameStudent :one
update students set name = @name where workspace_id = cur_ws() and id = @id returning id, name;

-- name: DeleteStudent :execrows
delete from students where workspace_id = cur_ws() and id = @id;

-- name: StudentHasDiary :one
select (exists (select 1 from scores s where s.workspace_id = cur_ws() and s.student_id = @student_id)
     or exists (select 1 from attendance t where t.workspace_id = cur_ws() and t.student_id = @student_id))::boolean;

-- name: UpdateEnrollment :one
update enrollments set
  roll_number = coalesce(sqlc.narg('roll_number'), roll_number),
  joined_on   = coalesce(sqlc.narg('joined_on'), joined_on),
  left_on     = case when @set_left_on::boolean then sqlc.narg('left_on')::date else left_on end
 where workspace_id = cur_ws() and class_id = @class_id and student_id = @student_id
returning student_id, roll_number, joined_on, left_on;

-- name: CanTransfer :one
-- Para outra turma, aberta e do mesmo ano.
select exists (
  select 1 from classes f join classes t on t.workspace_id = f.workspace_id and t.school_year = f.school_year
   where f.workspace_id = cur_ws() and f.id = @from_class and t.id = @to_class and t.id <> f.id and t.archived_at is null)::boolean;

-- name: LeaveClass :execrows
update enrollments set left_on = @moved_on::date
 where workspace_id = cur_ws() and class_id = @class_id and student_id = @student_id and left_on is null;

-- name: EnterClass :exec
-- Quem volta a uma turma onde já esteve retoma a matrícula, com o número que tinha.
insert into enrollments (workspace_id, class_id, student_id, roll_number, joined_on, transferred_from)
values (cur_ws(), @class_id, @student_id, @roll_number, @moved_on::date, @from_class)
on conflict (workspace_id, class_id, student_id) do update set left_on = null;

-- name: CreateOwnSchool :one
select create_own_school(@name::text)::uuid as id;

-- name: DeleteOwnSchool :many
select delete_own_school()::uuid as id;

-- name: SetMemberRole :one
select e::uuid as user_id from set_member_role(@user_id::uuid, @role::member_role) e;
