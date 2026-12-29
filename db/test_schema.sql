-- Testes do esquema. Correm em scripts/test-db.sh, numa base vazia, depois das migrações.
-- Termina em rollback: não deixa dados.

begin;

-- Falha se o comando NÃO for recusado com o erro esperado.
create function refuses(sql text, state text) returns void language plpgsql as $$
begin
  begin
    execute sql;
  exception when others then
    if sqlstate = state then return; end if;
    raise exception 'erro inesperado % (%) em: %', sqlstate, sqlerrm, sql;
  end;
  raise exception 'deveria ter sido recusado: %', sql;
end $$;
-- Falha se o comando não afetar/devolver exatamente n linhas.
create function rows_are(sql text, n int) returns void language plpgsql as $$
declare got int;
begin
  execute sql; get diagnostics got = row_count;
  if got <> n then raise exception 'esperava % linhas, veio %: %', n, got, sql; end if;
end $$;

-- Dados fictícios: escola com coordenação e dois professores; um professor individual.
insert into users (id, email, name) values
  ('00000000-0000-0000-0000-0000000000c0', 'coord@exemplo.com', 'Coordenação'),
  ('00000000-0000-0000-0000-0000000000a1', 'ana@exemplo.com',   'Ana'),
  ('00000000-0000-0000-0000-0000000000b1', 'bruno@exemplo.com', 'Bruno');
insert into workspaces (id, kind, name) values
  ('10000000-0000-0000-0000-000000000001', 'school',   'Colégio Exemplo'),
  ('10000000-0000-0000-0000-000000000002', 'personal', 'Particulares da Ana');
insert into memberships values
  ('10000000-0000-0000-0000-000000000001', '00000000-0000-0000-0000-0000000000c0', 'coordinator'),
  ('10000000-0000-0000-0000-000000000001', '00000000-0000-0000-0000-0000000000a1', 'teacher'),
  ('10000000-0000-0000-0000-000000000001', '00000000-0000-0000-0000-0000000000b1', 'teacher'),
  ('10000000-0000-0000-0000-000000000002', '00000000-0000-0000-0000-0000000000a1', 'admin');
insert into terms (id, workspace_id, school_year, number, starts_on, ends_on) values
  ('20000000-0000-0000-0000-000000000001', '10000000-0000-0000-0000-000000000001', 2027, 1, '2027-02-01', '2027-04-15');
insert into classes (id, workspace_id, school_year, name) values
  ('30000000-0000-0000-0000-00000000007a', '10000000-0000-0000-0000-000000000001', 2027, '7º A'),
  ('30000000-0000-0000-0000-00000000008a', '10000000-0000-0000-0000-000000000001', 2027, '8º A');
insert into courses (id, workspace_id, class_id, teacher_id, subject) values
  ('40000000-0000-0000-0000-0000000000a1', '10000000-0000-0000-0000-000000000001',
   '30000000-0000-0000-0000-00000000007a', '00000000-0000-0000-0000-0000000000a1', 'Matemática'),
  ('40000000-0000-0000-0000-0000000000b1', '10000000-0000-0000-0000-000000000001',
   '30000000-0000-0000-0000-00000000008a', '00000000-0000-0000-0000-0000000000b1', 'História');
insert into students (id, workspace_id, name) values
  ('50000000-0000-0000-0000-000000000001', '10000000-0000-0000-0000-000000000001', 'Aluno Um'),
  ('50000000-0000-0000-0000-000000000002', '10000000-0000-0000-0000-000000000001', 'Aluno Dois');
insert into enrollments (workspace_id, class_id, student_id, roll_number) values
  ('10000000-0000-0000-0000-000000000001', '30000000-0000-0000-0000-00000000007a', '50000000-0000-0000-0000-000000000001', 1),
  ('10000000-0000-0000-0000-000000000001', '30000000-0000-0000-0000-00000000008a', '50000000-0000-0000-0000-000000000002', 1);

-- Códigos para a IA são sequenciais por espaço.
select rows_are($$ select 1 from students where code in (1, 2) $$, 2);

set local role app_user;

-- Tokens e sessões: nem com a aplicação comprometida se leem ou inventam.
select refuses($$ select 1 from sessions $$, '42501');
select refuses($$ select 1 from login_tokens $$, '42501');
select refuses($$ insert into sessions (token_hash, user_id)
  values ('x', '00000000-0000-0000-0000-0000000000a1') $$, '42501');
select refuses($$ select start_session('00000000-0000-0000-0000-0000000000a1', 'x') $$, '42501');
select refuses($$ insert into memberships values ('10000000-0000-0000-0000-000000000001',
  '00000000-0000-0000-0000-0000000000a1', 'admin') $$, '42501');

select refuses($$ update memberships set ended_at = null $$, '42501');

-- Sem sessão definida não se vê nada.
select rows_are($$ select 1 from students $$, 0);
select rows_are($$ select 1 from classes $$, 0);

-- Ana, na escola: só a turma e o aluno dela.
select set_config('app.user_id', '00000000-0000-0000-0000-0000000000a1', true),
       set_config('app.workspace_id', '10000000-0000-0000-0000-000000000001', true);
select rows_are($$ select 1 from classes $$, 1);
select rows_are($$ select 1 from students $$, 1);
select rows_are($$ select 1 from courses $$, 1);

-- Professor de escola não altera o cadastro.
select refuses($$ insert into students (workspace_id, name)
  values ('10000000-0000-0000-0000-000000000001', 'Intruso') $$, '42501');
select rows_are($$ delete from classes $$, 0);
select rows_are($$ update workspaces set pass_mark = 100 $$, 0);

-- Ana faz a chamada e lança nota na matéria dela.
insert into lessons (id, workspace_id, course_id, class_id, held_on, starts_at, attendance_taken_at) values
  ('60000000-0000-0000-0000-000000000001', '10000000-0000-0000-0000-000000000001',
   '40000000-0000-0000-0000-0000000000a1', '30000000-0000-0000-0000-00000000007a', '2027-02-02', '07:30', now());
insert into attendance values
  ('10000000-0000-0000-0000-000000000001', '60000000-0000-0000-0000-000000000001',
   '30000000-0000-0000-0000-00000000007a', '50000000-0000-0000-0000-000000000001', 'absent');
insert into assessments (id, workspace_id, course_id, class_id, term_id, title) values
  ('70000000-0000-0000-0000-000000000001', '10000000-0000-0000-0000-000000000001',
   '40000000-0000-0000-0000-0000000000a1', '30000000-0000-0000-0000-00000000007a',
   '20000000-0000-0000-0000-000000000001', 'Prova 1');
insert into scores (workspace_id, assessment_id, class_id, student_id, value) values
  ('10000000-0000-0000-0000-000000000001', '70000000-0000-0000-0000-000000000001',
   '30000000-0000-0000-0000-00000000007a', '50000000-0000-0000-0000-000000000001', 750);
update scores set value = 800;
select rows_are($$ select 1 from scores where version = 2 and value = 800 $$, 1);
select refuses($$ update scores set value = 1001 $$, '23514');

-- Aluno de outra turma não entra na chamada desta.
select refuses($$ insert into attendance values
  ('10000000-0000-0000-0000-000000000001', '60000000-0000-0000-0000-000000000001',
   '30000000-0000-0000-0000-00000000007a', '50000000-0000-0000-0000-000000000002', 'absent') $$, '23503');

-- Planos: a Ana escreve os da matéria dela; o plano vai atrás do horário e da aula.
insert into timetable_slots (id, workspace_id, course_id, weekday, starts_at, ends_at, valid_from) values
  ('61000000-0000-0000-0000-000000000001', cur_ws(), '40000000-0000-0000-0000-0000000000a1', 2, '10:00', '10:50', '2027-02-01');
insert into lesson_plans (workspace_id, course_id, held_on, starts_at, theme) values
  (cur_ws(), '40000000-0000-0000-0000-0000000000a1', '2027-02-02', '07:30', 'Frações'),
  (cur_ws(), '40000000-0000-0000-0000-0000000000a1', '2027-02-09', '10:00', 'Decimais');
select refuses($$ insert into lesson_plans (workspace_id, course_id, held_on, starts_at, theme)
  values (cur_ws(), '40000000-0000-0000-0000-0000000000b1', '2027-02-02', '07:30', 'Intrusa') $$, '42501');
update lessons set held_on = '2027-02-03', starts_at = '08:20' where held_on = '2027-02-02';
select rows_are($$ select 1 from lesson_plans where held_on = '2027-02-03' and starts_at = '08:20' and theme = 'Frações' $$, 1);
update lessons set held_on = '2027-02-02', starts_at = '07:30' where held_on = '2027-02-03';

-- Anotações: a Ana escreve sobre o aluno dela, e só ela as lê.
insert into student_notes (id, workspace_id, student_id, author_id, held_on, kind, body) values
  ('80000000-0000-0000-0000-000000000001', cur_ws(), '50000000-0000-0000-0000-000000000001', cur_user(), '2027-02-02', 'well', 'Ajudou a dupla.');
select refuses($$ insert into student_notes values (gen_random_uuid(), cur_ws(), '50000000-0000-0000-0000-000000000002', cur_user(), '2027-02-02', 'well', 'x') $$, '42501'); -- aluno de outra turma
select refuses($$ insert into student_notes values (gen_random_uuid(), cur_ws(), '50000000-0000-0000-0000-000000000001', '00000000-0000-0000-0000-0000000000b1', '2027-02-02', 'well', 'x') $$, '42501'); -- em nome de outro
select refuses($$ update student_notes set author_id = '00000000-0000-0000-0000-0000000000b1' $$, '42501');
select rows_are($$ select 1 from student_notes $$, 1);
select rows_are($$ select 1 where student_has_notes('50000000-0000-0000-0000-000000000001') $$, 0); -- só o admin o pergunta

-- Provas: a Ana escreve as da matéria dela, e só as liga a uma avaliação dessa matéria.
insert into exams (id, workspace_id, course_id, topic, max_score, assessment_id) values
  ('90000000-0000-0000-0000-000000000001', cur_ws(), '40000000-0000-0000-0000-0000000000a1', 'Frações', 1000, '70000000-0000-0000-0000-000000000001');
select refuses($$ insert into exams (id, workspace_id, course_id, topic, max_score)
  values (gen_random_uuid(), cur_ws(), '40000000-0000-0000-0000-0000000000b1', 'Intrusa', 1000) $$, '42501');
select refuses($$ update exams set assessment_id = '70000000-0000-0000-0000-000000000099' $$, '23503');
savepoint before_delete;
delete from assessments;
select rows_are($$ select 1 from exams where assessment_id is null and course_id is not null $$, 1);
rollback to before_delete;

-- Pareceres: a Ana escreve os da matéria dela, um por aluno e período.
insert into reports (workspace_id, course_id, class_id, term_id, student_id, author_id, body) values
  (cur_ws(), '40000000-0000-0000-0000-0000000000a1', '30000000-0000-0000-0000-00000000007a', '20000000-0000-0000-0000-000000000001',
   '50000000-0000-0000-0000-000000000001', cur_user(), 'Participa.');
select refuses($$ insert into reports (workspace_id, course_id, class_id, term_id, student_id, author_id, body)
  select workspace_id, course_id, class_id, term_id, student_id, author_id, body from reports $$, '23505');
select refuses($$ insert into reports (workspace_id, course_id, class_id, term_id, student_id, author_id, body)
  select workspace_id, course_id, class_id, term_id, '50000000-0000-0000-0000-000000000002', author_id, body from reports $$, '23503'); -- aluno de outra turma
select refuses($$ insert into reports (workspace_id, course_id, class_id, term_id, student_id, author_id, body)
  values (cur_ws(), '40000000-0000-0000-0000-0000000000b1', '30000000-0000-0000-0000-00000000008a', '20000000-0000-0000-0000-000000000001',
          '50000000-0000-0000-0000-000000000002', cur_user(), 'x') $$, '42501'); -- matéria de outro
select refuses($$ update reports set author_id = '00000000-0000-0000-0000-0000000000b1' $$, '42501');
select refuses($$ update reports set body = '', ready = true $$, '23514');

-- Bruno não vê nem altera o diário da Ana, mesmo sabendo os IDs.
select set_config('app.user_id', '00000000-0000-0000-0000-0000000000b1', true);
select rows_are($$ select 1 from lesson_plans $$, 0);
select rows_are($$ select 1 from exams $$, 0);
select rows_are($$ delete from exams $$, 0);
select rows_are($$ select 1 from reports $$, 0);
select rows_are($$ update reports set body = 'x' $$, 0);
select rows_are($$ delete from reports $$, 0);
select rows_are($$ select 1 from student_notes $$, 0);
select rows_are($$ delete from student_notes $$, 0);
select rows_are($$ delete from lesson_plans $$, 0);
select rows_are($$ select 1 from lessons $$, 0);
select rows_are($$ select 1 from attendance $$, 0);
select rows_are($$ select 1 from scores $$, 0);
select rows_are($$ update scores set value = 0 $$, 0);
select refuses($$ insert into scores (workspace_id, assessment_id, class_id, student_id, value)
  values ('10000000-0000-0000-0000-000000000001', '70000000-0000-0000-0000-000000000001',
          '30000000-0000-0000-0000-00000000007a', '50000000-0000-0000-0000-000000000001', 0) $$, '42501');

-- Coordenação lê os diários, gere o cadastro, mas não mexe em notas.
select set_config('app.user_id', '00000000-0000-0000-0000-0000000000c0', true);
select rows_are($$ select 1 from classes $$, 2);
select rows_are($$ select 1 from scores $$, 1);
select rows_are($$ update scores set value = 1000 $$, 0);
select rows_are($$ delete from attendance $$, 0);
select rows_are($$ select 1 from lesson_plans $$, 2);
select rows_are($$ select 1 from student_notes $$, 0);
select rows_are($$ update student_notes set body = 'x' $$, 0);
select rows_are($$ delete from student_notes $$, 0);
select rows_are($$ select 1 where student_has_notes('50000000-0000-0000-0000-000000000001') $$, 0);
select rows_are($$ update lesson_plans set theme = 'x' $$, 0);
select rows_are($$ delete from lesson_plans $$, 0);
select rows_are($$ select 1 from exams $$, 1);
select rows_are($$ update exams set topic = 'x' $$, 0);
select rows_are($$ delete from exams $$, 0);
-- Um rascunho não o vê; um pronto lê, mas não o muda.
select rows_are($$ select 1 from reports $$, 0);
select set_config('app.user_id', '00000000-0000-0000-0000-0000000000a1', true);
select rows_are($$ update reports set ready = true $$, 1);
select rows_are($$ delete from reports $$, 0);
select set_config('app.user_id', '00000000-0000-0000-0000-0000000000b1', true);
select rows_are($$ select 1 from reports $$, 0);
select set_config('app.user_id', '00000000-0000-0000-0000-0000000000c0', true);
select rows_are($$ select 1 from reports where ready $$, 1);
select rows_are($$ update reports set body = 'x' $$, 0);
select rows_are($$ delete from reports $$, 0);
select rows_are($$ select 1 where student_has_reports('50000000-0000-0000-0000-000000000001') $$, 0); -- só o admin o pergunta
select rows_are($$ select 1 where class_has_reports('30000000-0000-0000-0000-00000000007a') $$, 1);
-- Corrige o horário: o plano, que não pode escrever, muda com ele.
update timetable_slots set weekday = 4, starts_at = '09:00' where id = '61000000-0000-0000-0000-000000000001';
select rows_are($$ select 1 from lesson_plans where held_on = '2027-02-11' and starts_at = '09:00' and theme = 'Decimais' $$, 1);
insert into students (workspace_id, name) values ('10000000-0000-0000-0000-000000000001', 'Aluno Três');
-- Nem apaga, em cascata, o que não pode editar.
select rows_are($$ delete from classes $$, 0);
select rows_are($$ delete from courses $$, 0);
select rows_are($$ delete from enrollments $$, 0);
select rows_are($$ delete from students $$, 0);
select rows_are($$ select 1 from scores $$, 1);
select refuses($$ update workspaces set next_student_code = 1 $$, '42501');

-- O espaço pessoal da Ana não mostra nada da escola.
select set_config('app.user_id', '00000000-0000-0000-0000-0000000000a1', true),
       set_config('app.workspace_id', '10000000-0000-0000-0000-000000000002', true);
select rows_are($$ select 1 from students $$, 0);
select rows_are($$ select 1 from scores $$, 0);
select rows_are($$ select 1 from workspaces $$, 1);

-- Quem não é membro não entra só por indicar o espaço.
select set_config('app.user_id', '00000000-0000-0000-0000-0000000000b1', true);
select rows_are($$ select 1 from workspaces $$, 0);
select rows_are($$ select 1 from memberships $$, 0);
select rows_are($$ select 1 from terms $$, 0);

-- Professor individual (admin e professor do próprio espaço) faz o percurso todo.
select set_config('app.user_id', '00000000-0000-0000-0000-0000000000a1', true);
insert into classes (id, workspace_id, school_year, name) values
  ('30000000-0000-0000-0000-000000000099', '10000000-0000-0000-0000-000000000002', 2027, 'Reforço');
insert into courses (id, workspace_id, class_id, teacher_id, subject) values
  ('40000000-0000-0000-0000-000000000099', '10000000-0000-0000-0000-000000000002',
   '30000000-0000-0000-0000-000000000099', '00000000-0000-0000-0000-0000000000a1', 'Matemática');
insert into students (id, workspace_id, name) values
  ('50000000-0000-0000-0000-000000000099', '10000000-0000-0000-0000-000000000002', 'Aluno Particular');
insert into enrollments (workspace_id, class_id, student_id, roll_number) values
  ('10000000-0000-0000-0000-000000000002', '30000000-0000-0000-0000-000000000099', '50000000-0000-0000-0000-000000000099', 1);
insert into lessons (workspace_id, course_id, class_id, held_on, starts_at) values
  ('10000000-0000-0000-0000-000000000002', '40000000-0000-0000-0000-000000000099',
   '30000000-0000-0000-0000-000000000099', '2027-02-03', '17:30');
select rows_are($$ select 1 from students where code = 1 $$, 1);
select rows_are($$ select 1 from lessons $$, 1);

-- Dias sem aula: a professora lê os da escola, mas só mexe nos dela.
insert into days_off (workspace_id, name, starts_on, ends_on) values
  ('10000000-0000-0000-0000-000000000002', 'Carnaval', '2027-02-08', '2027-02-09');
select refuses($$ insert into days_off (workspace_id, name, starts_on, ends_on) values
  ('10000000-0000-0000-0000-000000000002', 'x', '2027-02-09', '2027-02-08') $$, '23514');
select refuses($$ insert into days_off (workspace_id, name, starts_on, ends_on) values
  ('10000000-0000-0000-0000-000000000001', 'x', '2027-02-08', '2027-02-08') $$, '42501');
select set_config('app.user_id', '00000000-0000-0000-0000-0000000000b1', true);
select rows_are($$ select 1 from days_off $$, 0);
select set_config('app.workspace_id', '10000000-0000-0000-0000-000000000001', true);
select set_config('app.user_id', '00000000-0000-0000-0000-0000000000c0', true);
insert into days_off (workspace_id, name, starts_on, ends_on) values
  ('10000000-0000-0000-0000-000000000001', 'Recesso', '2027-07-05', '2027-07-23');
select set_config('app.user_id', '00000000-0000-0000-0000-0000000000a1', true);
select rows_are($$ select 1 from days_off $$, 1);
select rows_are($$ update days_off set name = 'x' $$, 0);
select rows_are($$ delete from days_off $$, 0);

-- Uma aula ou aconteceu ou não.
select set_config('app.workspace_id', '10000000-0000-0000-0000-000000000002', true);
select refuses($$ update lessons set cancelled_at = now(), attendance_taken_at = now() $$, '23514');
select rows_are($$ update lessons set cancelled_at = now() $$, 1);

-- Escola própria: só de quem a cria, sem convites, e só se apaga vazia.
select set_config('app.workspace_id', create_own_school('Escola da Ana')::text, true);
select refuses($$ select create_own_school('escola DA ana') $$, '23505');
select rows_are($$ select 1 from workspaces where id = cur_ws() and kind = 'own_school' $$, 1);
select refuses($$ insert into invites (workspace_id, email, role) values (cur_ws(), 'x@exemplo.com', 'teacher') $$, '42501');
select set_config('app.user_id', '00000000-0000-0000-0000-0000000000b1', true);
select rows_are($$ select 1 from workspaces where id = cur_ws() $$, 0);
select refuses($$ select delete_own_school() $$, '42501');
select set_config('app.user_id', '00000000-0000-0000-0000-0000000000a1', true);
insert into classes (workspace_id, school_year, name) values (cur_ws(), 2027, 'x');
select rows_are($$ select delete_own_school() $$, 0);
delete from classes where workspace_id = cur_ws();
select rows_are($$ select delete_own_school() $$, 1);
select set_config('app.workspace_id', '10000000-0000-0000-0000-000000000002', true);
select rows_are($$ select delete_own_school() $$, 0);

-- Papéis: só o admin os muda, e a escola não fica sem admin.
select set_config('app.user_id', '00000000-0000-0000-0000-0000000000c0', true),
       set_config('app.workspace_id', '10000000-0000-0000-0000-000000000001', true);
select refuses($$ select set_member_role(cur_user(), 'admin') $$, '42501');
select refuses($$ update memberships set role = 'admin' $$, '42501');
reset role;
update memberships set role = 'admin' where user_id = '00000000-0000-0000-0000-0000000000c0';
set local role app_user;
select refuses($$ select set_member_role(cur_user(), 'coordinator') $$, '55000');
select rows_are($$ select set_member_role('00000000-0000-0000-0000-0000000000ff', 'admin') $$, 0);
select rows_are($$ select set_member_role('00000000-0000-0000-0000-0000000000b1', 'admin') $$, 1);
select rows_are($$ select set_member_role(cur_user(), 'coordinator') $$, 1);
select refuses($$ select set_member_role('00000000-0000-0000-0000-0000000000b1', 'teacher') $$, '42501');

-- O histórico regista-as, só a administração o lê e ninguém o altera.
select rows_are($$ select 1 from history $$, 0);
select set_config('app.user_id', '00000000-0000-0000-0000-0000000000b1', true);
select rows_are($$ select 1 from history where action = 'role_changed' $$, 3);
-- O admin sabe que há anotações, mas não as lê.
select rows_are($$ select 1 where student_has_notes('50000000-0000-0000-0000-000000000001') $$, 1);
select rows_are($$ select 1 from student_notes $$, 0);
select rows_are($$ select 1 where student_has_reports('50000000-0000-0000-0000-000000000001') $$, 1);
select refuses($$ delete from history $$, '42501');
select refuses($$ update history set action = 'x' $$, '42501');
select refuses($$ insert into history (workspace_id, action) values (cur_ws(), 'x') $$, '42501');
select refuses($$ select add_history(null) $$, '42501');
select set_config('app.user_id', '00000000-0000-0000-0000-0000000000a1', true);

-- Ana sai da escola: perde o acesso aos dados de lá, o histórico fica.
reset role;
update memberships set ended_at = now()
 where user_id = '00000000-0000-0000-0000-0000000000a1'
   and workspace_id = '10000000-0000-0000-0000-000000000001';
set local role app_user;
select set_config('app.workspace_id', '10000000-0000-0000-0000-000000000001', true);
select rows_are($$ select 1 from classes $$, 0);
select rows_are($$ select 1 from students $$, 0);
select rows_are($$ select 1 from scores $$, 0);
select rows_are($$ update lessons set topic = 'x' $$, 0);
select rows_are($$ select 1 from reports $$, 0);
select rows_are($$ select 1 from student_notes $$, 0);
select set_config('app.workspace_id', '10000000-0000-0000-0000-000000000002', true);
select rows_are($$ select 1 from classes $$, 1);
-- Cobrança: só no espaço das particulares, e só de quem é dono dele.
insert into lesson_prices (workspace_id, course_id, valid_from, cents) values (cur_ws(), '40000000-0000-0000-0000-000000000099', '2027-01-01', 8000);
insert into payments (workspace_id, course_id, month, cents, paid_on) values (cur_ws(), '40000000-0000-0000-0000-000000000099', '2027-02-01', 8000, '2027-02-28');
select refuses($$ update payments set month = '2027-02-02' $$, '23514');
select rows_are($$ select 1 from billing where paid = 8000 $$, 1);
-- Sem nada guardado vence a 10; depois, no dia escolhido.
select rows_are($$ select 1 where due_on('2027-01-01') = '2027-02-10' $$, 1);
insert into billing_settings values (cur_ws(), 'cpf', '00000000000', 'Ana', 'São Paulo', 28);
select rows_are($$ select 1 where due_on('2027-01-01') = '2027-02-28' $$, 1);
select refuses($$ update billing_settings set due_day = 29 $$, '23514');
select refuses($$ update billing_settings set pix_kind = 'outra' $$, '23514');
select refuses($$ update billing_settings set pix_kind = 'email' $$, '23514');
select set_config('app.user_id', '00000000-0000-0000-0000-0000000000b1', true);
select rows_are($$ select 1 from billing $$, 0);
select rows_are($$ select 1 from lesson_prices $$, 0);
select rows_are($$ select 1 from billing_settings $$, 0);
select rows_are($$ select 1 where due_on('2027-01-01') = '2027-02-10' $$, 1);
select set_config('app.user_id', '00000000-0000-0000-0000-0000000000c0', true);
select set_config('app.workspace_id', '10000000-0000-0000-0000-000000000001', true);
select refuses($$ insert into lesson_prices (workspace_id, course_id, valid_from, cents) select workspace_id, id, '2027-01-01', 1 from courses limit 1 $$, '42501');
select refuses($$ insert into billing_settings values (cur_ws(), 'cpf', '00000000000', 'Escola', 'São Paulo', 10) $$, '42501');
select set_config('app.user_id', '00000000-0000-0000-0000-0000000000a1', true);
select set_config('app.workspace_id', '10000000-0000-0000-0000-000000000002', true);

-- Só apaga a conta quem escreve o próprio e-mail; o histórico da escola fica, sem nome.
select rows_are($$ select 1 where delete_account('outra@exemplo.com') $$, 0);
select rows_are($$ select 1 where delete_account((select email from users where id = cur_user())) $$, 1);
reset role;
select rows_are($$ select 1 from workspaces where id = '10000000-0000-0000-0000-000000000002' $$, 0);
select rows_are($$ select 1 from billing_settings $$, 0);
select rows_are($$ select 1 from users where id = '00000000-0000-0000-0000-0000000000a1' and name = 'Conta excluída' $$, 1);
select rows_are($$ select 1 from scores $$, 1);
select rows_are($$ select 1 from student_notes $$, 0); -- as anotações eram da Ana

\echo OK: esquema e isolamento
rollback;
