package api

import (
	"encoding/json"
	"errors"
	"maps"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"app-professores/internal/rules"
	"app-professores/internal/store"
)

func (r *request) course() (store.GetCourseRow, error) {
	id, err := r.id("id")
	if err != nil {
		return store.GetCourseRow{}, err
	}
	return r.q.GetCourse(r.Context(), id)
}

func listLessons(r *request) (any, error) {
	course, err := r.course()
	if err != nil {
		return nil, err
	}
	return r.q.ListLessons(r.Context(), course.ID)
}

func createLesson(r *request) (any, error) {
	course, err := r.course()
	if err != nil {
		return nil, err
	}
	var in struct {
		HeldOn   pgtype.Date `json:"held_on"`
		StartsAt string      `json:"starts_at"`
		Periods  *int32      `json:"periods"`
		Topic    *string     `json:"topic"`
	}
	if err := r.decode(&in); err != nil {
		return nil, err
	}
	lesson, err := r.q.CreateLesson(r.Context(), store.CreateLessonParams{
		CourseID: course.ID, ClassID: course.ClassID, HeldOn: in.HeldOn,
		StartsAt: in.StartsAt, Periods: or(in.Periods, 1), Topic: in.Topic,
	})
	return created{lesson}, err
}

type attendance struct {
	// Só quem faltou, por ID do aluno; os outros estão presentes.
	Marks map[string]store.AttendanceMark `json:"marks"`
	// O que quem envia julgava estar guardado: null = chamada por fazer. Se já for
	// outra coisa, 412: alguém a mudou noutro aparelho. Omitido: grava sempre.
	Base json.RawMessage `json:"base,omitempty"`
}

func getAttendance(r *request) (any, error) {
	id, err := r.id("id")
	if err != nil {
		return nil, err
	}
	if _, err := r.q.GetLesson(r.Context(), id); err != nil {
		return nil, err
	}
	rows, err := r.q.ListAttendance(r.Context(), id)
	if err != nil {
		return nil, err
	}
	out := attendance{Marks: map[string]store.AttendanceMark{}}
	for _, row := range rows {
		out.Marks[row.StudentID.String()] = row.Mark
	}
	return out, nil
}

// putAttendance substitui a chamada toda; repetir o pedido dá o mesmo resultado.
func putAttendance(r *request) (any, error) {
	id, err := r.id("id")
	if err != nil {
		return nil, err
	}
	var in attendance
	if err := r.decode(&in); err != nil {
		return nil, err
	}
	if in.Marks == nil {
		return nil, invalid("marks: obrigatório; {} se ninguém faltou")
	}
	if _, err := r.q.GetLesson(r.Context(), id); err != nil {
		return nil, err
	}
	if err := r.sameAttendance(id, in); err != nil {
		return nil, err
	}
	class, err := r.q.MarkAttendanceTaken(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errForbidden // vê a aula, mas não é o professor dela
	}
	if err != nil {
		return nil, err
	}
	if err := r.q.ClearAttendance(r.Context(), id); err != nil {
		return nil, err
	}
	for student, mark := range in.Marks {
		p := store.AddAttendanceParams{LessonID: id, ClassID: class, Mark: mark}
		if err := p.StudentID.Scan(student); err != nil {
			return nil, invalid("marks: ID de aluno inválido")
		}
		if err := r.q.AddAttendance(r.Context(), p); err != nil {
			return nil, err
		}
	}
	in.Base = nil
	return in, nil
}

// sameAttendance confirma que a chamada ainda é a de in.Base, ou já é a que se
// quer gravar (o pedido repetiu-se). Prende a aula até ao fim da transação.
func (r *request) sameAttendance(lesson pgtype.UUID, in attendance) error {
	if len(in.Base) == 0 {
		return nil
	}
	var base map[string]store.AttendanceMark
	if err := json.Unmarshal(in.Base, &base); err != nil {
		return invalid("base: null ou as marcas de antes")
	}
	taken, err := r.q.LockLesson(r.Context(), lesson)
	if err != nil {
		return ownOnly(err)
	}
	rows, err := r.q.ListAttendance(r.Context(), lesson)
	if err != nil {
		return err
	}
	now := map[string]store.AttendanceMark{}
	for _, row := range rows {
		now[row.StudentID.String()] = row.Mark
	}
	if taken == (base != nil) && maps.Equal(now, base) || taken && maps.Equal(now, in.Marks) {
		return nil
	}
	return apiError{http.StatusPreconditionFailed, "a chamada mudou noutro aparelho"}
}

// deleteAttendance desfaz a chamada: apaga as faltas e deixa-a por fazer. A aula fica.
func deleteAttendance(r *request) (any, error) {
	id, err := r.id("id")
	if err != nil {
		return nil, err
	}
	if _, err := r.q.GetLesson(r.Context(), id); err != nil {
		return nil, err
	}
	if _, err := r.q.UnmarkAttendanceTaken(r.Context(), id); err != nil {
		return nil, ownOnly(err)
	}
	return nil, r.q.ClearAttendance(r.Context(), id)
}

func listAssessments(r *request) (any, error) {
	course, err := r.course()
	if err != nil {
		return nil, err
	}
	return r.q.ListAssessments(r.Context(), course.ID)
}

func createAssessment(r *request) (any, error) {
	course, err := r.course()
	if err != nil {
		return nil, err
	}
	var in struct {
		ID       pgtype.UUID          `json:"id"` // opcional; repetir o pedido não cria outra
		TermID   pgtype.UUID          `json:"term_id"`
		Kind     store.AssessmentKind `json:"kind"`
		Title    string               `json:"title"`
		HeldOn   pgtype.Date          `json:"held_on"`
		Weight   *int32               `json:"weight"`
		MaxScore *int32               `json:"max_score"`
	}
	if err := r.decode(&in); err != nil {
		return nil, err
	}
	title, err := text("title", in.Title)
	if err != nil {
		return nil, err
	}
	if in.Kind == "" {
		in.Kind = store.AssessmentKindRegular
	}
	if err := r.termOfYear(in.TermID, course.SchoolYear); err != nil {
		return nil, err
	}
	p := store.CreateAssessmentParams{
		ID: in.ID, CourseID: course.ID, ClassID: course.ClassID, TermID: in.TermID, Kind: in.Kind,
		Title: title, HeldOn: in.HeldOn, Weight: or(in.Weight, 1), MaxScore: or(in.MaxScore, rules.Scale),
	}
	assessment, err := r.q.CreateAssessment(r.Context(), p)
	if errors.Is(err, pgx.ErrNoRows) { // já há uma com este ID, ou outra recuperação
		return r.sentBefore(p)
	}
	return created{assessment}, err
}

// sentBefore responde a um pedido repetido: a avaliação já cá está. Se entretanto a
// mudaram, 412.
func (r *request) sentBefore(p store.CreateAssessmentParams) (any, error) {
	_, err := r.q.LockAssessment(r.Context(), p.ID)
	if errors.Is(err, pgx.ErrNoRows) { // é outra recuperação, ou de outro espaço
		return nil, errAssessmentTaken
	}
	if err != nil {
		return nil, err
	}
	now, err := r.q.GetAssessment(r.Context(), p.ID)
	if err != nil {
		return nil, err
	}
	if now.CourseID != p.CourseID {
		return nil, errAssessmentTaken
	}
	sent := assessmentData{p.Kind, p.Title, p.HeldOn, p.Weight, p.MaxScore}
	if now.TermID != p.TermID || !dataOf(now).same(sent) {
		return nil, errAssessmentChanged
	}
	return created{now}, nil
}

var (
	errAssessmentTaken   = apiError{http.StatusConflict, "já existe"}
	errAssessmentChanged = apiError{http.StatusPreconditionFailed, "a avaliação mudou noutro aparelho"}
)

// assessmentData é o que se pode corrigir numa avaliação.
type assessmentData struct {
	Kind     store.AssessmentKind `json:"kind"`
	Title    string               `json:"title"`
	HeldOn   pgtype.Date          `json:"held_on"`
	Weight   int32                `json:"weight"`
	MaxScore int32                `json:"max_score"`
}

func dataOf(a store.GetAssessmentRow) assessmentData {
	return assessmentData{a.Kind, a.Title, a.HeldOn, a.Weight, a.MaxScore}
}

func (a assessmentData) same(b assessmentData) bool {
	date := a.HeldOn.Valid == b.HeldOn.Valid && a.HeldOn.Time.Equal(b.HeldOn.Time)
	a.HeldOn, b.HeldOn = pgtype.Date{}, pgtype.Date{}
	return date && a == b
}

// termOfYear exige um período do ano da turma, senão a nota nunca entraria na média.
func (r *request) termOfYear(term pgtype.UUID, year int32) error {
	terms, err := r.q.CourseTerms(r.Context(), year)
	if err != nil {
		return err
	}
	for _, t := range terms {
		if t.ID == term {
			return nil
		}
	}
	return invalid("term_id: não é um período do ano desta turma")
}

// listScores devolve as notas lançadas na matéria; as que faltam não aparecem.
func listScores(r *request) (any, error) {
	course, err := r.course()
	if err != nil {
		return nil, err
	}
	return r.q.CourseScores(r.Context(), course.ID)
}

func putScore(r *request) (any, error) {
	assessment, student, err := r.scoreKey()
	if err != nil {
		return nil, err
	}
	var in struct {
		Value json.RawMessage `json:"value"` // centésimos; null = por lançar
		// O que quem envia julgava estar guardado. Se já for outra nota, 412:
		// alguém a mudou noutro aparelho. Omitido: grava sempre.
		Base json.RawMessage `json:"base"`
	}
	if err := r.decode(&in); err != nil {
		return nil, err
	}
	if len(in.Value) == 0 {
		return nil, invalid("value: obrigatório; null se estiver por lançar")
	}
	var value, base *int32
	if err := json.Unmarshal(in.Value, &value); err != nil {
		return nil, invalid("value: null ou a nota em centésimos")
	}
	// Prende a avaliação até ao fim da transação: nem outra nota nem outro máximo
	// entram a meio.
	if _, err := r.q.LockAssessment(r.Context(), assessment.ID); err != nil {
		return nil, ownOnly(err)
	}
	if len(in.Base) > 0 {
		if err := json.Unmarshal(in.Base, &base); err != nil {
			return nil, invalid("base: null ou a nota de antes")
		}
		if err := r.sameScore(assessment.ID, student, base, value); err != nil {
			return nil, err
		}
	}
	if value == nil {
		_, err := r.q.DeleteScore(r.Context(), store.DeleteScoreParams{AssessmentID: assessment.ID, StudentID: student})
		return nil, err
	}
	return r.q.SetScore(r.Context(), store.SetScoreParams{
		AssessmentID: assessment.ID, ClassID: assessment.ClassID, StudentID: student, Value: *value,
	})
}

// sameScore confirma que a nota ainda é base, ou já é a que se quer gravar (o
// pedido repetiu-se). A avaliação já está presa.
func (r *request) sameScore(assessment, student pgtype.UUID, base, value *int32) error {
	var now *int32
	saved, err := r.q.GetScore(r.Context(), store.GetScoreParams{AssessmentID: assessment, StudentID: student})
	if err == nil {
		now = &saved
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	same := func(a, b *int32) bool { return a == b || a != nil && b != nil && *a == *b }
	if same(now, base) || same(now, value) {
		return nil
	}
	return apiError{http.StatusPreconditionFailed, "a nota mudou noutro aparelho"}
}

// deleteScore volta a nota a "por lançar", que é diferente de zero.
func deleteScore(r *request) (any, error) {
	assessment, student, err := r.scoreKey()
	if err != nil {
		return nil, err
	}
	n, err := r.q.DeleteScore(r.Context(), store.DeleteScoreParams{AssessmentID: assessment.ID, StudentID: student})
	if err == nil && n == 0 {
		err = errNotFound
	}
	return nil, err
}

func (r *request) scoreKey() (a store.GetAssessmentRow, student pgtype.UUID, err error) {
	id, err := r.id("id")
	if err != nil {
		return a, student, err
	}
	if student, err = r.id("student"); err != nil {
		return a, student, err
	}
	a, err = r.q.GetAssessment(r.Context(), id)
	return a, student, err
}

func or[T any](v *T, fallback T) T {
	if v == nil {
		return fallback
	}
	return *v
}
