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
select u.id, u.name, u.email, m.role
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
select id, school_year, name, school_name from classes
 where workspace_id = cur_ws() and archived_at is null order by school_year desc, name;

-- name: CreateClass :one
insert into classes (workspace_id, school_year, name, school_name)
values (cur_ws(), @school_year, @name, @school_name)
returning id, school_year, name, school_name;

-- name: ListStudents :many
select s.id, s.name, e.roll_number, e.joined_on, e.left_on
  from enrollments e join students s on s.workspace_id = e.workspace_id and s.id = e.student_id
 where e.workspace_id = cur_ws() and e.class_id = @class_id
 order by e.roll_number;

-- name: LastRollNumber :one
select coalesce(max(roll_number), 0)::int from enrollments
 where workspace_id = cur_ws() and class_id = @class_id;

-- name: CreateStudent :one
insert into students (workspace_id, name) values (cur_ws(), @name) returning id;

-- name: Enroll :exec
insert into enrollments (workspace_id, class_id, student_id, roll_number)
values (cur_ws(), @class_id, @student_id, @roll_number);

-- name: ListCourses :many
select id, class_id, teacher_id, subject, color, planned_periods from courses
 where workspace_id = cur_ws() order by subject;

-- name: CreateCourse :one
insert into courses (workspace_id, class_id, teacher_id, subject, planned_periods)
values (cur_ws(), @class_id, @teacher_id, @subject, @planned_periods)
returning id, class_id, teacher_id, subject, color, planned_periods;
