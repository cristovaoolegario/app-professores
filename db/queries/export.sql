-- Cada linha sai já em texto, como vai para o ficheiro. As regras de leitura
-- são as de sempre: só sai o que a pessoa pode ver no espaço atual.

-- name: ExportStudents :many
select array[k.name, k.school_year::text, coalesce(k.school_name, ''), e.roll_number::text, s.name,
             to_char(e.joined_on, 'DD/MM/YYYY'), coalesce(to_char(e.left_on, 'DD/MM/YYYY'), ''),
             case when k.archived_at is null then '' else 'Sim' end]::text[] as line
  from enrollments e
  join classes k on k.workspace_id = e.workspace_id and k.id = e.class_id
  join students s on s.workspace_id = e.workspace_id and s.id = e.student_id
 where e.workspace_id = cur_ws() order by k.school_year, k.name, k.id, e.roll_number;

-- name: ExportLessons :many
select array[k.name, k.school_year::text, c.subject, to_char(l.held_on, 'DD/MM/YYYY'), to_char(l.starts_at, 'HH24:MI'),
             l.periods::text, coalesce(l.topic, ''), coalesce(l.content_taught, ''),
             case when l.cancelled_at is not null then 'Não houve aula' when l.attendance_taken_at is null then 'Sem chamada' else 'Chamada feita' end,
             coalesce(l.cancel_reason, '')]::text[] as line
  from lessons l
  join courses c on c.workspace_id = l.workspace_id and c.id = l.course_id
  join classes k on k.workspace_id = l.workspace_id and k.id = l.class_id
 where l.workspace_id = cur_ws() order by k.school_year, k.name, k.id, c.subject, c.id, l.held_on, l.starts_at;

-- name: ExportAbsences :many
select array[k.name, k.school_year::text, c.subject, to_char(l.held_on, 'DD/MM/YYYY'), to_char(l.starts_at, 'HH24:MI'),
             s.name, case t.mark when 'justified' then 'Justificada' else 'Falta' end, l.periods::text]::text[] as line
  from attendance t
  join lessons l on l.workspace_id = t.workspace_id and l.id = t.lesson_id
  join courses c on c.workspace_id = l.workspace_id and c.id = l.course_id
  join classes k on k.workspace_id = l.workspace_id and k.id = l.class_id
  join students s on s.workspace_id = t.workspace_id and s.id = t.student_id
 where t.workspace_id = cur_ws() order by k.school_year, k.name, k.id, c.subject, c.id, l.held_on, l.starts_at, s.name;

-- name: ExportScores :many
-- Também as avaliações sem nenhuma nota, com o aluno vazio.
select array[k.name, k.school_year::text, c.subject, t.number::text, a.title,
             case a.kind when 'recovery' then 'Recuperação' else 'Avaliação' end,
             coalesce(to_char(a.held_on, 'DD/MM/YYYY'), ''), a.weight::text,
             replace(to_char(a.max_score / 100.0, 'FM99990.00'), '.', ','), coalesce(s.name, ''),
             coalesce(replace(to_char(g.value / 100.0, 'FM99990.00'), '.', ','), '')]::text[] as line
  from assessments a
  join terms t on t.workspace_id = a.workspace_id and t.id = a.term_id
  join courses c on c.workspace_id = a.workspace_id and c.id = a.course_id
  join classes k on k.workspace_id = a.workspace_id and k.id = a.class_id
  left join scores g on g.workspace_id = a.workspace_id and g.assessment_id = a.id
  left join students s on s.workspace_id = g.workspace_id and s.id = g.student_id
 where a.workspace_id = cur_ws() order by k.school_year, k.name, k.id, c.subject, c.id, t.number, a.held_on, a.id, s.name;

-- name: ExportTimetable :many
select array[k.name, k.school_year::text, c.subject,
             (array['Segunda', 'Terça', 'Quarta', 'Quinta', 'Sexta', 'Sábado', 'Domingo'])[s.weekday],
             to_char(s.starts_at, 'HH24:MI'), to_char(s.ends_at, 'HH24:MI'),
             to_char(s.valid_from, 'DD/MM/YYYY'), coalesce(to_char(s.valid_until, 'DD/MM/YYYY'), '')]::text[] as line
  from timetable_slots s
  join courses c on c.workspace_id = s.workspace_id and c.id = s.course_id
  join classes k on k.workspace_id = c.workspace_id and k.id = c.class_id
 where s.workspace_id = cur_ws() order by k.school_year, k.name, k.id, c.subject, s.weekday, s.starts_at;

-- name: ExportCalendar :many
select line from (
  select starts_on, array[number::text || 'º período de ' || school_year,
                          to_char(starts_on, 'DD/MM/YYYY'), to_char(ends_on, 'DD/MM/YYYY')]::text[] as line
    from terms where workspace_id = cur_ws()
  union all
  select starts_on, array['Sem aula: ' || name, to_char(starts_on, 'DD/MM/YYYY'), to_char(ends_on, 'DD/MM/YYYY')]::text[]
    from days_off where workspace_id = cur_ws()) x
 order by starts_on, line;

-- name: ExportMembers :many
select array[u.name, u.email,
             case m.role when 'admin' then 'Administração' when 'coordinator' then 'Coordenação' else 'Professor' end,
             case when m.ended_at is null then '' else 'Sim' end]::text[] as line
  from memberships m join users u on u.id = m.user_id
 where m.workspace_id = cur_ws() order by u.name, u.email;

-- name: ExportBilling :many
select array[k.name, c.subject, to_char(b.month, 'MM/YYYY'), coalesce(array_length(b.days, 1), 0)::text,
             replace(to_char(b.total / 100.0, 'FM99999990.00'), '.', ','), replace(to_char(b.paid / 100.0, 'FM99999990.00'), '.', ','),
             coalesce(to_char(b.paid_on, 'DD/MM/YYYY'), '')]::text[] as line
  from billing b
  join courses c on c.workspace_id = b.workspace_id and c.id = b.course_id
  join classes k on k.workspace_id = c.workspace_id and k.id = c.class_id
 where b.workspace_id = cur_ws() and k.school_name is null order by b.month, k.name, c.subject, c.id;

-- name: ExportPrices :many
select array[k.name, c.subject, to_char(p.valid_from, 'DD/MM/YYYY'), replace(to_char(p.cents / 100.0, 'FM99999990.00'), '.', ',')]::text[] as line
  from lesson_prices p
  join courses c on c.workspace_id = p.workspace_id and c.id = p.course_id
  join classes k on k.workspace_id = c.workspace_id and k.id = c.class_id
 where p.workspace_id = cur_ws() order by k.name, c.subject, c.id, p.valid_from;

-- name: ExportBillingSettings :many
select array[case pix_kind when 'email' then 'E-mail' when 'phone' then 'Celular' when 'random' then 'Chave aleatória' else upper(pix_kind) end,
             pix_key, pix_name, pix_city, due_day::text]::text[] as line
  from billing_settings where workspace_id = cur_ws();

-- name: ExportPlans :many
select array[k.name, k.school_year::text, c.subject, to_char(p.held_on, 'DD/MM/YYYY'), to_char(p.starts_at, 'HH24:MI'), p.theme,
             coalesce((select string_agg((s->>'minutes') || ' min: ' || (s->>'title') || case when s->>'text' = '' then '' else ' (' || (s->>'text') || ')' end, E'\n' order by n)
                         from jsonb_array_elements(p.steps) with ordinality as e(s, n)), ''), p.bring]::text[] as line
  from lesson_plans p
  join courses c on c.workspace_id = p.workspace_id and c.id = p.course_id
  join classes k on k.workspace_id = c.workspace_id and k.id = c.class_id
 where p.workspace_id = cur_ws() order by k.school_year, k.name, k.id, c.subject, c.id, p.held_on, p.starts_at;

-- name: ExportNotes :many
-- As anotações da própria pessoa. O nome falta se já não der aulas a esse aluno.
select array[coalesce((select string_agg(k.name, ', ' order by k.school_year, k.name)
                         from enrollments e join classes k on k.workspace_id = e.workspace_id and k.id = e.class_id
                        where e.workspace_id = n.workspace_id and e.student_id = n.student_id), ''),
             coalesce(s.name, ''), to_char(n.held_on, 'DD/MM/YYYY'),
             case n.kind when 'well' then 'Foi bem' when 'difficulty' then 'Dificuldade' when 'talk' then 'Conversa' else 'Outro' end,
             n.body]::text[] as line
  from student_notes n
  left join students s on s.workspace_id = n.workspace_id and s.id = n.student_id
 where n.workspace_id = cur_ws() order by s.name, n.student_id, n.held_on, n.created_at;

-- name: ExportExams :many
-- Uma linha por questão, com as respostas; também as provas ainda sem nenhuma.
select array[k.name, k.school_year::text, c.subject, coalesce(to_char(e.held_on, 'DD/MM/YYYY'), ''), e.topic,
             replace(to_char(e.max_score / 100.0, 'FM99990.00'), '.', ','), coalesce(n::text, ''),
             coalesce(case q->>'kind' when 'choice' then 'Múltipla escolha' when 'open' then 'Aberta' when 'tf' then 'Verdadeiro ou falso'
                                      when 'fill' then 'Completar' else 'Associar' end, ''),
             coalesce(replace(to_char((q->>'points')::int / 100.0, 'FM99990.00'), '.', ','), ''), coalesce(q->>'text', ''),
             coalesce((select string_agg(case q->>'kind' when 'match' then (o->>'text') || ' com ' || coalesce(o->>'pair', '')
                                           when 'tf' then (o->>'text') || case when (o->>'right')::boolean then ' (V)' else ' (F)' end
                                           else (o->>'text') || case when (o->>'right')::boolean then ' (certa)' else '' end
                                                || coalesce(' [erro: ' || (o->>'mistake') || ']', '') end, E'\n' order by i)
                         from jsonb_array_elements(q->'options') with ordinality as x(o, i)), q->>'answer', ''),
             coalesce(q->>'solution', '')]::text[] as line
  from exams e
  join courses c on c.workspace_id = e.workspace_id and c.id = e.course_id
  join classes k on k.workspace_id = c.workspace_id and k.id = c.class_id
  left join lateral jsonb_array_elements(e.questions) with ordinality as y(q, n) on true
 where e.workspace_id = cur_ws() order by k.school_year, k.name, k.id, c.subject, c.id, e.held_on, e.created_at, e.id, n;

-- name: ExportReports :many
select array[k.name, k.school_year::text, c.subject, t.number::text, s.name,
             case when r.ready then 'Pronto' else 'Rascunho' end, r.body]::text[] as line
  from reports r
  join terms t on t.workspace_id = r.workspace_id and t.id = r.term_id
  join courses c on c.workspace_id = r.workspace_id and c.id = r.course_id
  join classes k on k.workspace_id = r.workspace_id and k.id = r.class_id
  join students s on s.workspace_id = r.workspace_id and s.id = r.student_id
 where r.workspace_id = cur_ws() and r.body <> '' order by k.school_year, k.name, k.id, c.subject, c.id, t.number, s.name, s.id;
