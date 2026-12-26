-- Horário semanal: a tabela já existe; faltava impedir horários repetidos.

-- +goose Up
-- +goose StatementBegin
create extension if not exists btree_gist;

alter table timetable_slots
  add constraint timetable_valid_range check (valid_until >= valid_from),
  -- A mesma matéria não tem duas aulas ao mesmo tempo: a semana mostraria a
  -- aula em dobro. Aulas seguidas (uma acaba quando a outra começa) podem.
  -- Matérias diferentes podem coincidir: há turmas divididas em grupos.
  add constraint timetable_no_overlap exclude using gist (
    course_id with =,
    weekday with =,
    daterange(valid_from, valid_until, '[]') with &&,
    int4range(extract(epoch from starts_at)::int, extract(epoch from ends_at)::int) with &&
  );
-- +goose StatementEnd
