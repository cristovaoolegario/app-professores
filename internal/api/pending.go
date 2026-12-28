package api

import (
	"github.com/jackc/pgx/v5/pgtype"

	"app-professores/internal/rules"
	"app-professores/internal/store"
)

type absenceWarning struct {
	StudentID pgtype.UUID        `json:"student_id"`
	Name      string             `json:"name"`
	CourseID  pgtype.UUID        `json:"course_id"`
	Subject   string             `json:"subject"`
	ClassID   pgtype.UUID        `json:"class_id"`
	ClassName string             `json:"class_name"`
	Counted   int                `json:"counted"`
	Limit     int                `json:"limit"`
	Level     rules.AbsenceLevel `json:"level"`
}

// getPending é o que ficou por fazer nas matérias de quem pergunta: notas por
// lançar, alunos perto do limite de faltas e particulares por receber. As chamadas em falta vêm da semana.
func getPending(r *request) (any, error) {
	ctx := r.Context()
	date, err := r.date()
	if err != nil {
		return nil, err
	}
	ws, err := r.q.GetWorkspace(ctx)
	if err != nil {
		return nil, err
	}
	assessments, err := r.q.PendingAssessments(ctx, date)
	if err != nil {
		return nil, err
	}
	rows, err := r.q.MyAbsences(ctx)
	if err != nil {
		return nil, err
	}
	bills, err := r.q.LateBills(ctx, date)
	if err != nil {
		return nil, err
	}
	warnings := []absenceWarning{}
	for _, a := range rows {
		count := rules.CountAbsences(int(a.Unjustified), int(a.Justified), int(a.PlannedPeriods), absencePolicy(ws))
		if count.Level != rules.AbsenceNear && count.Level != rules.AbsenceOver {
			continue
		}
		warnings = append(warnings, absenceWarning{
			StudentID: a.StudentID, Name: a.Name, CourseID: a.CourseID, Subject: a.Subject,
			ClassID: a.ClassID, ClassName: a.ClassName,
			Counted: count.Counted, Limit: count.Limit, Level: count.Level,
		})
	}
	return struct {
		Assessments []store.PendingAssessmentsRow `json:"assessments"`
		Absences    []absenceWarning              `json:"absences"`
		Bills       []store.LateBillsRow          `json:"bills"`
	}{assessments, warnings, bills}, nil
}

func absencePolicy(ws store.GetWorkspaceRow) rules.AbsencePolicy {
	return rules.AbsencePolicy{
		LimitPercent: int(ws.AbsenceLimitPercent), WarnPercent: int(ws.AbsenceWarnPercent),
		JustifiedCounts: ws.JustifiedCounts,
	}
}

// date lê ?date=AAAA-MM-DD; sem ele fica por preencher e a consulta usa hoje.
func (r *request) date() (date pgtype.Date, err error) {
	if s := r.URL.Query().Get("date"); s != "" {
		if err := date.Scan(s); err != nil || date.InfinityModifier != pgtype.Finite {
			return date, invalid("date: use AAAA-MM-DD")
		}
	}
	return date, nil
}
