package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"app-professores/internal/exam"
	"app-professores/internal/store"
)

func listExams(r *request) (any, error) {
	course, err := r.course()
	if err != nil {
		return nil, err
	}
	return r.q.ListExams(r.Context(), course.ID)
}

// myExams lista as provas de todas as matérias que a pessoa dá, para copiar questões.
func myExams(r *request) (any, error) { return r.q.ListExams(r.Context(), pgtype.UUID{}) }

func getExam(r *request) (any, error) {
	id, err := r.id("id")
	if err != nil {
		return nil, err
	}
	return r.q.GetExam(r.Context(), id)
}

// putExam cria ou muda uma prova. O ID é de quem envia; base é o rev que tinha,
// null numa nova. Se já for outro, 412.
func putExam(r *request) (any, error) {
	course, err := r.course()
	if err != nil {
		return nil, err
	}
	id, err := r.id("exam")
	if err != nil {
		return nil, err
	}
	var in struct {
		Topic     string          `json:"topic"`
		HeldOn    pgtype.Date     `json:"held_on"`
		MaxScore  int32           `json:"max_score"`
		Questions []exam.Question `json:"questions"`
		Base      pgtype.UUID     `json:"base"`
	}
	if err := r.decode(&in); err != nil {
		return nil, err
	}
	topic, err := text("topic", in.Topic)
	if err != nil {
		return nil, err
	}
	clean, err := exam.Clean(in.Questions)
	if err != nil {
		return nil, invalid(err.Error())
	}
	questions, err := json.Marshal(clean)
	if err != nil {
		return nil, err
	}
	rev, err := r.q.PutExam(r.Context(), store.PutExamParams{
		ID: id, CourseID: course.ID, Topic: topic, HeldOn: in.HeldOn, MaxScore: in.MaxScore, Questions: questions, Base: in.Base,
	})
	if errors.Is(err, pgx.ErrNoRows) { // já existe: ou é esta, repetida, ou mudou
		rev, err = r.q.SameExam(r.Context(), store.SameExamParams{
			ID: id, CourseID: course.ID, Topic: topic, HeldOn: in.HeldOn, MaxScore: in.MaxScore, Questions: questions,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apiError{http.StatusPreconditionFailed, "a prova mudou noutro aparelho"}
		}
	}
	return map[string]any{"rev": rev}, err
}

func deleteExam(r *request) (any, error) {
	id, err := r.id("id")
	if err != nil {
		return nil, err
	}
	n, err := r.q.DeleteExam(r.Context(), id)
	if err != nil || n > 0 {
		return nil, err
	}
	if _, err := r.q.GetExam(r.Context(), id); err != nil {
		return nil, err
	}
	return nil, errForbidden // vê a prova, mas não é o professor da matéria
}

// gradeExam cria a coluna da prova nas notas. Repetir devolve a que já existe.
func gradeExam(r *request) (any, error) {
	id, err := r.id("id")
	if err != nil {
		return nil, err
	}
	var in struct {
		TermID pgtype.UUID `json:"term_id"`
		Weight int32       `json:"weight"`
	}
	if err := r.decode(&in); err != nil {
		return nil, err
	}
	seen, err := r.q.GetExam(r.Context(), id)
	if err != nil {
		return nil, err
	}
	e, err := r.q.LockExam(r.Context(), id)
	if err != nil {
		return nil, ownOnly(err)
	}
	if e.AssessmentID.Valid {
		return map[string]any{"assessment_id": e.AssessmentID}, nil
	}
	course, err := r.q.GetCourse(r.Context(), seen.CourseID)
	if err != nil {
		return nil, err
	}
	if err := r.termOfYear(in.TermID, course.SchoolYear); err != nil {
		return nil, err
	}
	a, err := r.q.CreateAssessment(r.Context(), store.CreateAssessmentParams{
		CourseID: course.ID, ClassID: course.ClassID, TermID: in.TermID, Kind: store.AssessmentKindRegular,
		Title: e.Topic, HeldOn: e.HeldOn, Weight: in.Weight, MaxScore: e.MaxScore,
	})
	if err != nil {
		return nil, err
	}
	err = r.q.SetExamAssessment(r.Context(), store.SetExamAssessmentParams{ID: id, AssessmentID: a.ID})
	return map[string]any{"assessment_id": a.ID}, err
}

// O que não pode ir no nome de um ficheiro, no Windows ou noutro sistema.
var notInName = regexp.MustCompile(`[\x00-\x1f<>:"/\\|?*]+`)

// downloadExam devolve um dos três documentos do Word.
func downloadExam(r *request) (any, error) {
	id, err := r.id("id")
	if err != nil {
		return nil, err
	}
	e, err := r.q.ExamPaper(r.Context(), id)
	if err != nil {
		return nil, err
	}
	var questions []exam.Question
	if err := json.Unmarshal(e.Questions, &questions); err != nil {
		return nil, err
	}
	about := []string{e.Subject, e.ClassName}
	if e.HeldOn.Valid {
		about = append(about, e.HeldOn.Time.Format("02/01/2006"))
	}
	paper := exam.Paper{School: e.School, About: strings.Join(about, ", "), Topic: e.Topic}
	var data []byte
	var name string
	switch r.PathValue("file") {
	case "prova.docx":
		name = "Prova"
		data, err = exam.Student(paper, questions, "A")
	case "versao-b.docx":
		name = "Versão B"
		data, err = exam.Student(paper, questions, "B")
	case "gabarito.docx":
		name = "Gabarito"
		data, err = exam.Key(paper, questions)
	default:
		return nil, errNotFound
	}
	return wordFile(name+" - "+e.Topic+" - "+e.ClassName, data), err
}

func wordFile(name string, data []byte) file {
	name = strings.TrimSpace(notInName.ReplaceAllString(name, " ")) + ".docx"
	return file{name, "application/vnd.openxmlformats-officedocument.wordprocessingml.document", data}
}
