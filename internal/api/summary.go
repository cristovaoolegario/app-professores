package api

import (
	"github.com/jackc/pgx/v5/pgtype"

	"app-professores/internal/rules"
	"app-professores/internal/store"
)

type termSummary struct {
	Number  int32 `json:"number"`
	Closed  bool  `json:"closed"`
	Average *int  `json:"average"` // null = nenhuma nota lançada
	Pending int   `json:"pending"` // avaliações por lançar
}

type outlook struct {
	Remaining int  `json:"remaining"`
	Needed    int  `json:"needed"`
	Reachable bool `json:"reachable"`
	Passed    bool `json:"passed"`
}

type studentSummary struct {
	StudentID  pgtype.UUID `json:"student_id"`
	Name       string      `json:"name"`
	RollNumber int32       `json:"roll_number"`
	LeftOn     pgtype.Date `json:"left_on"`
	// Só para quem mudou de turma: as avaliações anteriores não estão por lançar.
	CountsFrom pgtype.Date   `json:"counts_from"`
	Terms      []termSummary `json:"terms"`
	// Só com os períodos já terminados e com nota.
	YearAverage *int    `json:"year_average"`
	Outlook     outlook `json:"outlook"`
	// O mesmo, contando também os períodos em curso com a média que têm agora.
	Forecast struct {
		Average *int `json:"average"`
		outlook
	} `json:"forecast"`
	Absences struct {
		Counted int                `json:"counted"`
		Limit   int                `json:"limit"`
		Level   rules.AbsenceLevel `json:"level"`
	} `json:"absences"`
}

type scoreKey struct{ assessment, student pgtype.UUID }

// courseSummary junta médias, "quanto precisa" e faltas de cada aluno.
func courseSummary(r *request) (any, error) {
	ctx := r.Context()
	course, err := r.course()
	if err != nil {
		return nil, err
	}
	ws, err := r.q.GetWorkspace(ctx)
	if err != nil {
		return nil, err
	}
	terms, err := r.q.CourseTerms(ctx, course.SchoolYear)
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
	absenceRows, err := r.q.CourseAbsences(ctx, course.ID)
	if err != nil {
		return nil, err
	}

	scores := map[scoreKey]int{}
	for _, s := range scoreRows {
		scores[scoreKey{s.AssessmentID, s.StudentID}] = int(s.Value)
	}
	absences := map[pgtype.UUID]store.CourseAbsencesRow{}
	for _, a := range absenceRows {
		absences[a.StudentID] = a
	}
	policy := absencePolicy(ws)

	out := make([]studentSummary, 0, len(students))
	for _, st := range students {
		s := studentSummary{
			StudentID: st.ID, Name: st.Name, RollNumber: st.RollNumber, LeftOn: st.LeftOn,
			Terms: make([]termSummary, 0, len(terms)),
		}
		if st.Transferred {
			s.CountsFrom = st.JoinedOn
		}
		var closed, graded []int
		for _, t := range terms {
			result := termResult(t.ID, st.ID, s.CountsFrom, assessments, scores, rules.Recovery(ws.Recovery))
			ts := termSummary{Number: t.Number, Closed: t.Closed, Pending: result.Pending}
			if result.Graded {
				ts.Average = &result.Average
				graded = append(graded, result.Average)
				if t.Closed {
					closed = append(closed, result.Average)
				}
			}
			s.Terms = append(s.Terms, ts)
		}
		if avg, ok := rules.YearAverage(closed); ok {
			s.YearAverage = &avg
		}
		if avg, ok := rules.YearAverage(graded); ok {
			s.Forecast.Average = &avg
		}
		s.Outlook = outlook(rules.Project(closed, len(terms), int(ws.PassMark)))
		s.Forecast.outlook = outlook(rules.Project(graded, len(terms), int(ws.PassMark)))
		a := rules.CountAbsences(int(absences[st.ID].Unjustified), int(absences[st.ID].Justified),
			int(course.PlannedPeriods), policy)
		s.Absences.Counted, s.Absences.Limit, s.Absences.Level = a.Counted, a.Limit, a.Level
		out = append(out, s)
	}
	return out, nil
}

func termResult(term, student pgtype.UUID, from pgtype.Date, assessments []store.ListAssessmentsRow,
	scores map[scoreKey]int, rule rules.Recovery) rules.Term {
	var items []rules.Assessment
	var recovery *int
	for _, a := range assessments {
		if a.TermID != term {
			continue
		}
		var value *int
		if v, ok := scores[scoreKey{a.ID, student}]; ok {
			value = &v
		}
		if value == nil && from.Valid && a.HeldOn.Valid && a.HeldOn.Time.Before(from.Time) {
			continue
		}
		if a.Kind != store.AssessmentKindRecovery {
			items = append(items, rules.Assessment{Weight: int(a.Weight), Max: int(a.MaxScore), Value: value})
		} else if value != nil {
			// A recuperação entra na escala 0–1000, arredondada ao centésimo.
			maxScore := int(a.MaxScore)
			v := (*value*rules.Scale + maxScore/2) / maxScore
			recovery = &v
		}
	}
	return rules.TermAverage(items, recovery, rule)
}
