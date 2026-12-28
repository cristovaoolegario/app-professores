-- As regras de leitura (RLS) já só mostram a cada pessoa as anotações dela.

-- name: FindStudent :one
select id from students where workspace_id = cur_ws() and id = @id;

-- name: ListNotes :many
select id, held_on, kind, body, rev from student_notes
 where workspace_id = cur_ws() and student_id = @student_id
 order by held_on desc, created_at desc, id;

-- name: CountNotes :many
-- Quantas há de cada aluno da turma, sem os textos.
select n.student_id, count(*)::int as notes
  from student_notes n
  join enrollments e on e.workspace_id = n.workspace_id and e.student_id = n.student_id
 where n.workspace_id = cur_ws() and e.class_id = @class_id
 group by n.student_id;

-- name: PutNote :one
-- Só grava por cima da versão que quem envia viu (base). Sem linhas = já é outra.
insert into student_notes (id, workspace_id, student_id, author_id, held_on, kind, body)
values (@id, cur_ws(), @student_id, cur_user(), @held_on, @kind, @body)
on conflict (id) do update
   set held_on = excluded.held_on, kind = excluded.kind, body = excluded.body, rev = gen_random_uuid()
 where student_notes.rev = sqlc.narg('base')::uuid and student_notes.student_id = excluded.student_id
returning rev;

-- name: SameNote :one
-- A anotação guardada, se já for igual à que se envia (o pedido repetiu-se).
select rev from student_notes
 where workspace_id = cur_ws() and id = @id and student_id = @student_id
   and held_on = @held_on and kind = @kind and body = @body;

-- name: DeleteNote :execrows
delete from student_notes where workspace_id = cur_ws() and student_id = @student_id and id = @id;

-- name: StudentHasNotes :one
select student_has_notes(@student_id::uuid)::boolean;
