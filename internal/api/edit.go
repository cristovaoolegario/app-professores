package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"app-professores/internal/store"
)

// Nos PATCH, um campo omitido fica como está. Nos campos que podem ficar
// vazios, null apaga o valor; optional distingue os dois casos.
type optional[T any] struct {
	set   bool
	value T
}

func (o *optional[T]) UnmarshalJSON(b []byte) error {
	o.set = true
	return json.Unmarshal(b, &o.value)
}

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// trimmed aplica text a um campo que pode ter sido omitido.
func trimmed(field string, s *string) error {
	if s == nil {
		return nil
	}
	v, err := text(field, *s)
	*s = v
	return err
}

func (r *request) manager() error {
	if r.role == store.MemberRoleTeacher {
		return errForbidden // a RLS também recusa, mas em silêncio
	}
	return nil
}

func (r *request) admin() error {
	if r.role != store.MemberRoleAdmin {
		return errForbidden
	}
	return nil
}

// ownOnly traduz "nenhuma linha alterada" depois de a linha ter sido lida:
// a pessoa vê a aula ou a avaliação, mas não é o professor da matéria.
func ownOnly(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return errForbidden
	}
	return err
}

type deleteQuery func(context.Context, pgtype.UUID) (int64, error)

func (r *request) remove(q deleteQuery) (any, error) {
	id, err := r.id("id")
	if err != nil {
		return nil, err
	}
	n, err := q(r.Context(), id)
	if err == nil && n == 0 {
		err = errNotFound
	}
	return nil, err
}

// adminRemove apaga o que leva dados do diário em cascata; o normal é arquivar.
func (r *request) adminRemove(q deleteQuery) (any, error) {
	if err := r.admin(); err != nil {
		return nil, err
	}
	return r.remove(q)
}

func deleteClass(r *request) (any, error)  { return r.adminRemove(r.q.DeleteClass) }
func deleteCourse(r *request) (any, error) { return r.adminRemove(r.q.DeleteCourse) }
func deleteInvite(r *request) (any, error) { return r.adminRemove(r.q.DeleteInvite) }
func deleteSlot(r *request) (any, error)   { return r.remove(r.q.DeleteSlot) }

// studentRecords diz ao admin o que se perde ao apagar um aluno. Das anotações dos
// professores, só que existem; dos pareceres, também.
func studentRecords(r *request) (any, error) {
	if err := r.admin(); err != nil {
		return nil, err
	}
	id, err := r.student()
	if err != nil {
		return nil, err
	}
	return r.records(id)
}

type records struct {
	Diary   bool `json:"diary"`   // notas ou faltas
	Notes   bool `json:"notes"`   // anotações de professores
	Reports bool `json:"reports"` // pareceres, também em rascunho
}

func (r *request) records(student pgtype.UUID) (out records, err error) {
	if out.Diary, err = r.q.StudentHasDiary(r.Context(), student); err == nil {
		out.Notes, err = r.q.StudentHasNotes(r.Context(), student)
	}
	if err == nil {
		out.Reports, err = r.q.StudentHasReports(r.Context(), student)
	}
	return out, err
}

// deleteStudent apaga o aluno, o diário dele e as anotações. Com ?unused=true, só se
// ainda não tiver nada disso, em nenhuma matéria: serve para corrigir a lista.
func deleteStudent(r *request) (any, error) {
	if err := r.admin(); err != nil {
		return nil, err
	}
	id, err := r.id("id")
	if err != nil {
		return nil, err
	}
	if r.URL.Query().Get("unused") == "true" {
		has, err := r.records(id)
		if err != nil {
			return nil, err
		}
		if has.Diary || has.Notes || has.Reports {
			return nil, apiError{http.StatusConflict, "o aluno já tem notas, faltas, anotações ou pareceres"}
		}
	}
	return r.remove(r.q.DeleteStudent)
}

func deleteTerm(r *request) (any, error) {
	if err := r.manager(); err != nil {
		return nil, err
	}
	body, err := r.remove(r.q.DeleteTerm)
	return body, termInUse(err)
}

func termInUse(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23503" {
		return apiError{http.StatusConflict, "há avaliações ou pareceres neste período"}
	}
	return err
}

func patchTerm(r *request) (any, error) {
	id, err := r.id("id")
	if err != nil {
		return nil, err
	}
	var in struct {
		StartsOn pgtype.Date `json:"starts_on"`
		EndsOn   pgtype.Date `json:"ends_on"`
	}
	if err := r.decode(&in); err != nil {
		return nil, err
	}
	if err := r.manager(); err != nil {
		return nil, err
	}
	return r.q.UpdateTerm(r.Context(), store.UpdateTermParams{ID: id, StartsOn: in.StartsOn, EndsOn: in.EndsOn})
}

func patchClass(r *request) (any, error) {
	id, err := r.id("id")
	if err != nil {
		return nil, err
	}
	var in struct {
		SchoolYear *int32            `json:"school_year"`
		Name       *string           `json:"name"`
		SchoolName optional[*string] `json:"school_name"`
		Archived   *bool             `json:"archived"`
	}
	if err := r.decode(&in); err != nil {
		return nil, err
	}
	if err := r.manager(); err != nil {
		return nil, err
	}
	if err := errors.Join(trimmed("name", in.Name), trimmed("school_name", in.SchoolName.value)); err != nil {
		return nil, err
	}
	if in.SchoolYear != nil {
		// As avaliações e os pareceres apontam para períodos do ano da turma.
		used, err := r.q.ClassHasAssessments(r.Context(), id)
		if err == nil && !used {
			used, err = r.q.ClassHasReports(r.Context(), id)
		}
		if err != nil {
			return nil, err
		}
		if used {
			return nil, apiError{http.StatusConflict, "a turma já tem avaliações ou pareceres; o ano não pode mudar"}
		}
	}
	return r.q.UpdateClass(r.Context(), store.UpdateClassParams{
		ID: id, SchoolYear: in.SchoolYear, Name: in.Name,
		SetSchoolName: in.SchoolName.set, SchoolName: in.SchoolName.value, Archived: in.Archived,
	})
}

func patchCourse(r *request) (any, error) {
	id, err := r.id("id")
	if err != nil {
		return nil, err
	}
	var in struct {
		TeacherID      pgtype.UUID `json:"teacher_id"`
		Subject        *string     `json:"subject"`
		Color          *string     `json:"color"`
		PlannedPeriods *int32      `json:"planned_periods"`
	}
	if err := r.decode(&in); err != nil {
		return nil, err
	}
	if err := r.manager(); err != nil {
		return nil, err
	}
	if err := trimmed("subject", in.Subject); err != nil {
		return nil, err
	}
	if in.Color != nil && !hexColor.MatchString(*in.Color) {
		return nil, invalid("color: use #RRGGBB")
	}
	if in.TeacherID.Valid {
		if err := r.activeTeacher(in.TeacherID); err != nil {
			return nil, err
		}
	}
	return r.q.UpdateCourse(r.Context(), store.UpdateCourseParams{
		ID: id, TeacherID: in.TeacherID, Subject: in.Subject, Color: in.Color, PlannedPeriods: in.PlannedPeriods,
	})
}

// activeTeacher recusa entregar uma matéria a quem já saiu.
func (r *request) activeTeacher(user pgtype.UUID) error {
	ok, err := r.q.IsMember(r.Context(), user)
	if err == nil && !ok {
		err = invalid("teacher_id: não é membro deste espaço")
	}
	return err
}

func patchStudent(r *request) (any, error) {
	id, err := r.id("id")
	if err != nil {
		return nil, err
	}
	var in struct {
		Name string `json:"name"`
	}
	if err := r.decode(&in); err != nil {
		return nil, err
	}
	if err := r.manager(); err != nil {
		return nil, err
	}
	name, err := text("name", in.Name)
	if err != nil {
		return nil, err
	}
	return r.q.RenameStudent(r.Context(), store.RenameStudentParams{ID: id, Name: name})
}

// patchEnrollment muda o número da chamada e as datas. left_on tira o aluno da
// turma sem apagar nada; null desfaz a saída.
func patchEnrollment(r *request) (any, error) {
	class, err := r.id("id")
	if err != nil {
		return nil, err
	}
	student, err := r.id("student")
	if err != nil {
		return nil, err
	}
	var in struct {
		RollNumber *int32                `json:"roll_number"`
		JoinedOn   pgtype.Date           `json:"joined_on"`
		LeftOn     optional[pgtype.Date] `json:"left_on"`
	}
	if err := r.decode(&in); err != nil {
		return nil, err
	}
	if err := r.manager(); err != nil {
		return nil, err
	}
	return r.q.UpdateEnrollment(r.Context(), store.UpdateEnrollmentParams{
		ClassID: class, StudentID: student, RollNumber: in.RollNumber, JoinedOn: in.JoinedOn,
		SetLeftOn: in.LeftOn.set, LeftOn: in.LeftOn.value,
	})
}

const maxContentTaught = 10_000

func patchLesson(r *request) (any, error) {
	id, err := r.id("id")
	if err != nil {
		return nil, err
	}
	var in struct {
		HeldOn        pgtype.Date       `json:"held_on"`
		StartsAt      *string           `json:"starts_at"`
		Periods       *int32            `json:"periods"`
		Topic         optional[*string] `json:"topic"`
		ContentTaught optional[*string] `json:"content_taught"`
		Cancelled     *bool             `json:"cancelled"`
		CancelReason  *string           `json:"cancel_reason"` // só conta junto com cancelled
		// O conteúdo que quem envia julgava estar guardado. Se já for outro, 412.
		// Omitido: grava sempre.
		Base optional[*string] `json:"base"`
	}
	if err := r.decode(&in); err != nil {
		return nil, err
	}
	if err := errors.Join(trimmed("topic", in.Topic.value), trimmed("cancel_reason", in.CancelReason)); err != nil {
		return nil, err
	}
	if c := in.ContentTaught.value; c != nil && len(*c) > maxContentTaught {
		return nil, invalid("content_taught: texto longo demais")
	}
	if in.Base.set && !in.ContentTaught.set {
		return nil, invalid("base: só com content_taught")
	}
	if _, err := r.q.GetLesson(r.Context(), id); err != nil {
		return nil, err
	}
	if in.Base.set {
		now, err := r.q.LockContent(r.Context(), id)
		if err != nil {
			return nil, ownOnly(err)
		}
		if now != or(in.Base.value, "") && now != or(in.ContentTaught.value, "") {
			return nil, apiError{http.StatusPreconditionFailed, "o conteúdo mudou noutro aparelho"}
		}
	}
	lesson, err := r.q.UpdateLesson(r.Context(), store.UpdateLessonParams{
		ID: id, HeldOn: in.HeldOn, StartsAt: in.StartsAt, Periods: in.Periods,
		SetTopic: in.Topic.set, Topic: in.Topic.value,
		SetContentTaught: in.ContentTaught.set, ContentTaught: in.ContentTaught.value,
		Cancelled: in.Cancelled, CancelReason: in.CancelReason,
	})
	return lesson, ownOnly(err)
}

func deleteLesson(r *request) (any, error) {
	id, err := r.id("id")
	if err != nil {
		return nil, err
	}
	if _, err := r.q.GetLesson(r.Context(), id); err != nil {
		return nil, err
	}
	n, err := r.q.DeleteLesson(r.Context(), id)
	if err == nil && n == 0 {
		err = errForbidden
	}
	return nil, err
}

func patchAssessment(r *request) (any, error) {
	id, err := r.id("id")
	if err != nil {
		return nil, err
	}
	var in struct {
		TermID   pgtype.UUID           `json:"term_id"`
		Kind     *store.AssessmentKind `json:"kind"`
		Title    *string               `json:"title"`
		HeldOn   optional[pgtype.Date] `json:"held_on"`
		Weight   *int32                `json:"weight"`
		MaxScore *int32                `json:"max_score"`
		// O que quem envia julgava estar guardado. Se já for outra coisa, 412.
		// Omitido: grava sempre.
		Base *assessmentData `json:"base"`
	}
	if err := r.decode(&in); err != nil {
		return nil, err
	}
	if err := trimmed("title", in.Title); err != nil {
		return nil, err
	}
	assessment, err := r.q.GetAssessment(r.Context(), id)
	if err != nil {
		return nil, err
	}
	if in.TermID.Valid {
		course, err := r.q.GetCourse(r.Context(), assessment.CourseID)
		if err != nil {
			return nil, err
		}
		if err := r.termOfYear(in.TermID, course.SchoolYear); err != nil {
			return nil, err
		}
	}
	if in.Base != nil {
		if _, err := r.q.LockAssessment(r.Context(), id); err != nil {
			return nil, ownOnly(err)
		}
		if assessment, err = r.q.GetAssessment(r.Context(), id); err != nil {
			return nil, err
		}
		now := dataOf(assessment)
		wanted := assessmentData{or(in.Kind, now.Kind), or(in.Title, now.Title), now.HeldOn, or(in.Weight, now.Weight), or(in.MaxScore, now.MaxScore)}
		if in.HeldOn.set {
			wanted.HeldOn = in.HeldOn.value
		}
		if !now.same(*in.Base) && !now.same(wanted) {
			return nil, errAssessmentChanged
		}
	}
	updated, err := r.q.UpdateAssessment(r.Context(), store.UpdateAssessmentParams{
		ID: id, TermID: in.TermID, Kind: in.Kind, Title: in.Title,
		SetHeldOn: in.HeldOn.set, HeldOn: in.HeldOn.value, Weight: in.Weight, MaxScore: in.MaxScore,
	})
	return updated, ownOnly(err)
}

func deleteAssessment(r *request) (any, error) {
	id, err := r.id("id")
	if err != nil {
		return nil, err
	}
	if _, err := r.q.GetAssessment(r.Context(), id); err != nil {
		return nil, err
	}
	n, err := r.q.DeleteAssessment(r.Context(), id)
	if err == nil && n == 0 {
		err = errForbidden
	}
	return nil, err
}

func listInvites(r *request) (any, error) {
	if err := r.admin(); err != nil {
		return nil, err
	}
	return r.q.ListInvites(r.Context())
}

// endMembership tira um membro, ou deixa a própria pessoa sair. Devolve as
// matérias que ficam sem professor ativo, para a coordenação as entregar.
func endMembership(r *request) (any, error) {
	user, err := r.id("user")
	if err != nil {
		return nil, err
	}
	courses, err := r.q.CoursesTaughtBy(r.Context(), user) // antes: quem sai deixa de as ver
	if err != nil {
		return nil, err
	}
	if _, err = r.q.EndMembership(r.Context(), user); err != nil {
		return nil, lastAdmin(err)
	}
	return map[string]any{"courses_without_teacher": courses}, nil
}

// patchMember muda o papel de um membro.
func patchMember(r *request) (any, error) {
	user, err := r.id("user")
	if err != nil {
		return nil, err
	}
	var in struct {
		Role store.MemberRole `json:"role"`
	}
	if err := r.decode(&in); err != nil {
		return nil, err
	}
	if _, err := r.q.SetMemberRole(r.Context(), store.SetMemberRoleParams{UserID: user, Role: in.Role}); err != nil {
		return nil, lastAdmin(err)
	}
	return map[string]any{"id": user, "role": in.Role}, nil
}

// lastAdmin traduz a recusa de deixar um espaço sem admin.
func lastAdmin(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "55000" {
		return apiError{http.StatusConflict, "é o único admin deste espaço"}
	}
	return err
}
