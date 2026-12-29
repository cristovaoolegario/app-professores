package api

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"app-professores/internal/report"
	"app-professores/internal/rules"
	"app-professores/internal/store"
)

const maxReport = 5000 // caracteres

// reportRow junta o parecer de um aluno ao que ajuda a escrevê-lo, só deste período.
type reportRow struct {
	StudentID  pgtype.UUID `json:"student_id"`
	Name       string      `json:"name"`
	RollNumber int32       `json:"roll_number"`
	Average    *int        `json:"average"` // null = nenhuma nota lançada
	Missed     int         `json:"missed"`  // em horas-aula, como as faltas do resumo
	Given      int32       `json:"given"`
	Notes      int32       `json:"notes"` // anotações de quem pergunta
	// null = por escrever, ou rascunho de outra pessoa.
	Report *savedReport `json:"report"`
}

type savedReport struct {
	Body  string      `json:"body"`
	Ready bool        `json:"ready"`
	Rev   pgtype.UUID `json:"rev"`
	// Author assina-o no Word. Vazio se a conta já não existe.
	Author string `json:"author"`
}

// courseTerm lê a matéria e o período do caminho.
func (r *request) courseTerm() (course store.GetCourseRow, term store.CourseTermsRow, terms int, err error) {
	if course, err = r.course(); err != nil {
		return
	}
	id, err := r.id("term")
	if err != nil {
		return
	}
	all, err := r.q.CourseTerms(r.Context(), course.SchoolYear)
	if err != nil {
		return
	}
	i := slices.IndexFunc(all, func(t store.CourseTermsRow) bool { return t.ID == id })
	if i < 0 {
		return course, term, 0, errNotFound
	}
	return course, all[i], len(all), nil
}

func listReports(r *request) (any, error) {
	course, term, _, err := r.courseTerm()
	if err != nil {
		return nil, err
	}
	return r.reports(course, term.ID)
}

func (r *request) reports(course store.GetCourseRow, term pgtype.UUID) ([]reportRow, error) {
	ctx := r.Context()
	ws, err := r.q.GetWorkspace(ctx)
	if err != nil {
		return nil, err
	}
	students, err := r.q.ListStudents(ctx, course.ClassID)
	if err != nil {
		return nil, err
	}
	assessments, err := r.q.ListAssessments(ctx, course.ID)
	if err != nil {
		return nil, err
	}
	scoreRows, err := r.q.CourseScores(ctx, course.ID)
	if err != nil {
		return nil, err
	}
	attendance, err := r.q.TermAttendance(ctx, store.TermAttendanceParams{TermID: term, CourseID: course.ID, ClassID: course.ClassID})
	if err != nil {
		return nil, err
	}
	notes, err := r.q.TermNotes(ctx, store.TermNotesParams{TermID: term, ClassID: course.ClassID})
	if err != nil {
		return nil, err
	}
	saved, err := r.q.ListReports(ctx, store.ListReportsParams{CourseID: course.ID, TermID: term})
	if err != nil {
		return nil, err
	}

	scores := map[scoreKey]int{}
	for _, s := range scoreRows {
		scores[scoreKey{s.AssessmentID, s.StudentID}] = int(s.Value)
	}
	out := make([]reportRow, 0, len(students))
	for _, st := range students {
		row := reportRow{StudentID: st.ID, Name: st.Name, RollNumber: st.RollNumber}
		var from pgtype.Date
		if st.Transferred {
			from = st.JoinedOn
		}
		if t := termResult(term, st.ID, from, assessments, scores, rules.Recovery(ws.Recovery)); t.Graded {
			row.Average = &t.Average
		}
		if i := slices.IndexFunc(attendance, func(a store.TermAttendanceRow) bool { return a.StudentID == st.ID }); i >= 0 {
			a := attendance[i]
			row.Given = a.Given
			row.Missed = rules.CountAbsences(int(a.Unjustified), int(a.Justified), int(course.PlannedPeriods), absencePolicy(ws)).Counted
		}
		if i := slices.IndexFunc(notes, func(n store.TermNotesRow) bool { return n.StudentID == st.ID }); i >= 0 {
			row.Notes = notes[i].Notes
		}
		if i := slices.IndexFunc(saved, func(p store.ListReportsRow) bool { return p.StudentID == st.ID }); i >= 0 {
			row.Report = &savedReport{saved[i].Body, saved[i].Ready, saved[i].Rev, saved[i].Author}
		} else if st.LeftOn.Valid {
			continue // já saiu: só aparece se houver parecer
		}
		out = append(out, row)
	}
	return out, nil
}

// putReport cria ou muda um parecer. base é o rev que quem envia tinha; null num
// novo. Se já for outro, 412.
func putReport(r *request) (any, error) {
	course, term, _, err := r.courseTerm()
	if err != nil {
		return nil, err
	}
	student, err := r.student()
	if err != nil {
		return nil, err
	}
	var in struct {
		Body  string      `json:"body"`
		Ready bool        `json:"ready"`
		Base  pgtype.UUID `json:"base"`
	}
	if err := r.decode(&in); err != nil {
		return nil, err
	}
	body := strings.TrimSpace(in.Body)
	if utf8.RuneCountInString(body) > maxReport || (in.Ready && body == "") {
		return nil, invalid("body: até 5000 caracteres, e obrigatório para ficar pronto")
	}
	var rev pgtype.UUID
	if in.Base.Valid {
		if err := r.q.DropOldDraft(r.Context(), store.DropOldDraftParams{
			CourseID: course.ID, TermID: term.ID, StudentID: student, Base: in.Base}); err != nil {
			return nil, err
		}
		rev, err = r.q.UpdateReport(r.Context(), store.UpdateReportParams{
			CourseID: course.ID, TermID: term.ID, StudentID: student, Body: body, Ready: in.Ready, Base: in.Base})
	} else {
		rev, err = r.q.CreateReport(r.Context(), store.CreateReportParams{
			CourseID: course.ID, ClassID: course.ClassID, TermID: term.ID, StudentID: student, Body: body, Ready: in.Ready})
	}
	if errors.Is(err, pgx.ErrNoRows) { // ou é este, repetido, ou mudou
		rev, err = r.q.SameReport(r.Context(), store.SameReportParams{
			CourseID: course.ID, TermID: term.ID, StudentID: student, Body: body, Ready: in.Ready})
		if errors.Is(err, pgx.ErrNoRows) {
			if teaches, e := r.q.TeachesCourse(r.Context(), course.ID); e != nil || !teaches {
				return nil, errors.Join(e, errForbidden)
			}
			return nil, apiError{http.StatusPreconditionFailed, "o parecer mudou noutro aparelho"}
		}
	}
	return map[string]any{"rev": rev}, err
}

// downloadReports devolve num documento do Word os pareceres prontos.
func downloadReports(r *request) (any, error) {
	onePerPage := r.PathValue("file") == "folhas.docx"
	if !onePerPage && r.PathValue("file") != "seguidos.docx" {
		return nil, errNotFound
	}
	course, term, terms, err := r.courseTerm()
	if err != nil {
		return nil, err
	}
	rows, err := r.reports(course, term.ID)
	if err != nil {
		return nil, err
	}
	p, err := r.q.ReportPaper(r.Context(), course.ID)
	if err != nil {
		return nil, err
	}
	var ready []report.Report
	for _, row := range rows {
		if row.Report == nil || !row.Report.Ready {
			continue
		}
		one := report.Report{Student: row.Name, Body: row.Report.Body, Signed: p.Subject}
		if row.Report.Author != "" {
			one.Signed = row.Report.Author + ", " + p.Subject
		}
		if r.URL.Query().Get("numeros") == "sim" {
			one.Numbers = report.Numbers(row.Average, row.Missed, int(row.Given))
		}
		ready = append(ready, one)
	}
	if len(ready) == 0 {
		return nil, errNotFound
	}
	word, ok := map[int]string{2: "semestre", 3: "trimestre", 4: "bimestre"}[terms]
	if !ok {
		word = "período"
	}
	period := fmt.Sprintf("%dº %s de %d", term.Number, word, p.SchoolYear)
	data, err := report.Word(report.Paper{
		School: p.School, About: strings.Join([]string{p.Subject, p.ClassName, period}, ", "),
	}, ready, onePerPage)
	return wordFile("Pareceres - "+p.ClassName+" - "+p.Subject+" - "+period, data), err
}
