package rules

// AbsenceLevel é um aviso preventivo. A reprovação oficial por frequência é
// apurada pela escola sobre o total de horas letivas, não por matéria.
type AbsenceLevel string

const (
	AbsenceUnknown AbsenceLevel = "unknown" // sem carga horária definida
	AbsenceOK      AbsenceLevel = "ok"
	AbsenceNear    AbsenceLevel = "near"
	AbsenceOver    AbsenceLevel = "over"
)

// AbsencePolicy vem das definições da escola.
type AbsencePolicy struct {
	LimitPercent    int // 25 = pode faltar a 25% das horas-aula
	WarnPercent     int // 80 = avisa ao chegar a 80% do limite
	JustifiedCounts bool
}

// Absences é o total de um aluno numa matéria, em horas-aula.
type Absences struct {
	Counted int
	Limit   int
	Level   AbsenceLevel
}

// CountAbsences soma as faltas e classifica face ao limite.
func CountAbsences(unjustified, justified, plannedPeriods int, p AbsencePolicy) Absences {
	a := Absences{Counted: unjustified, Level: AbsenceUnknown}
	if p.JustifiedCounts {
		a.Counted += justified
	}
	if plannedPeriods <= 0 {
		return a
	}
	a.Limit = plannedPeriods * p.LimitPercent / 100
	switch {
	case a.Counted > a.Limit:
		a.Level = AbsenceOver
	case a.Counted > 0 && a.Counted*100 >= a.Limit*p.WarnPercent:
		a.Level = AbsenceNear
	default:
		a.Level = AbsenceOK
	}
	return a
}
