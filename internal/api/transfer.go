package api

import (
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"

	"app-professores/internal/store"
)

// transferStudent passa um aluno para outra turma do mesmo ano. O diário fica
// na turma antiga; na nova o aluno começa sem faltas e sem notas.
func transferStudent(r *request) (any, error) {
	from, err := r.id("id")
	if err != nil {
		return nil, err
	}
	student, err := r.id("student")
	if err != nil {
		return nil, err
	}
	var in struct {
		ClassID pgtype.UUID `json:"class_id"`
		MovedOn pgtype.Date `json:"moved_on"`
	}
	if err := r.decode(&in); err != nil {
		return nil, err
	}
	if !in.MovedOn.Valid {
		return nil, invalid("moved_on: obrigatório")
	}
	if err := r.manager(); err != nil {
		return nil, err
	}
	ctx := r.Context()
	ok, err := r.q.CanTransfer(ctx, store.CanTransferParams{FromClass: from, ToClass: in.ClassID})
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, invalid("a turma nova tem de ser outra, aberta e do mesmo ano")
	}
	n, err := r.q.LeaveClass(ctx, store.LeaveClassParams{ClassID: from, StudentID: student, MovedOn: in.MovedOn})
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, apiError{http.StatusConflict, "o aluno já não está nesta turma"}
	}
	if err := r.q.LockClass(ctx, in.ClassID); err != nil {
		return nil, err
	}
	last, err := r.q.LastRollNumber(ctx, in.ClassID)
	if err != nil {
		return nil, err
	}
	return nil, r.q.EnterClass(ctx, store.EnterClassParams{
		ClassID: in.ClassID, StudentID: student, RollNumber: last + 1, MovedOn: in.MovedOn, FromClass: from,
	})
}
