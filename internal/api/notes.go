package api

import (
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"app-professores/internal/store"
)

const maxNote = 2000 // caracteres

// listNotes devolve as anotações de quem pede sobre um aluno. As dos outros nem
// a gestão as vê: para ela, a lista vem vazia.
func listNotes(r *request) (any, error) {
	student, err := r.student()
	if err != nil {
		return nil, err
	}
	return r.q.ListNotes(r.Context(), student)
}

// student lê o aluno do caminho; 404 se quem pede não o vê.
func (r *request) student() (pgtype.UUID, error) {
	id, err := r.id("student")
	if err != nil {
		return id, err
	}
	return r.q.FindStudent(r.Context(), id)
}

func countNotes(r *request) (any, error) {
	course, err := r.course()
	if err != nil {
		return nil, err
	}
	return r.q.CountNotes(r.Context(), course.ClassID)
}

// putNote cria ou muda uma anotação. base é o rev que quem envia tinha; null
// numa nova. Se já for outro, 412.
func putNote(r *request) (any, error) {
	student, err := r.student()
	if err != nil {
		return nil, err
	}
	id, err := r.id("id")
	if err != nil {
		return nil, err
	}
	var in struct {
		HeldOn pgtype.Date    `json:"held_on"`
		Kind   store.NoteKind `json:"kind"`
		Body   string         `json:"body"`
		Base   pgtype.UUID    `json:"base"`
	}
	if err := r.decode(&in); err != nil {
		return nil, err
	}
	body := strings.TrimSpace(in.Body)
	if body == "" || utf8.RuneCountInString(body) > maxNote {
		return nil, invalid("body: obrigatório, até 2000 caracteres")
	}
	rev, err := r.q.PutNote(r.Context(), store.PutNoteParams{
		ID: id, StudentID: student, HeldOn: in.HeldOn, Kind: in.Kind, Body: body, Base: in.Base,
	})
	if errors.Is(err, pgx.ErrNoRows) { // já existe: ou é esta, repetida, ou mudou
		rev, err = r.q.SameNote(r.Context(), store.SameNoteParams{
			ID: id, StudentID: student, HeldOn: in.HeldOn, Kind: in.Kind, Body: body,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apiError{http.StatusPreconditionFailed, "a anotação mudou noutro aparelho"}
		}
	}
	return map[string]any{"rev": rev}, err
}

func deleteNote(r *request) (any, error) {
	student, err := r.student()
	if err != nil {
		return nil, err
	}
	id, err := r.id("id")
	if err != nil {
		return nil, err
	}
	n, err := r.q.DeleteNote(r.Context(), store.DeleteNoteParams{StudentID: student, ID: id})
	if err == nil && n == 0 {
		err = errNotFound
	}
	return nil, err
}
