-- Mudança de turma: a matrícula nova diz de que turma o aluno veio.

-- +goose Up
-- +goose StatementBegin

-- Com transferred_from, joined_on é o dia da mudança: antes dele o aluno não
-- entra na chamada nem tem notas por lançar. Sem ele, joined_on é só o dia em
-- que a lista foi colada, e não quer dizer nada.
alter table enrollments
  add column transferred_from uuid,
  add foreign key (workspace_id, transferred_from) references classes (workspace_id, id)
    on delete set null (transferred_from);
-- +goose StatementEnd
