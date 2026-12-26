package rules

import "testing"

func p(v int) *int { return &v }

func TestTermAverage(t *testing.T) {
	cases := []struct {
		name     string
		items    []Assessment
		recovery *int
		rule     Recovery
		want     Term
	}{
		{"sem notas", []Assessment{{1, 1000, nil}}, p(900), ReplaceIfHigher, Term{Pending: 1}},
		{"peso 2", []Assessment{{2, 1000, p(700)}, {1, 1000, p(750)}}, nil, ReplaceIfHigher, Term{720, true, 0}},
		{"escala diferente", []Assessment{{1, 500, p(400)}}, nil, ReplaceIfHigher, Term{800, true, 0}},
		{"meio para cima", []Assessment{{1, 1000, p(590)}, {1, 1000, p(600)}}, nil, ReplaceIfHigher, Term{600, true, 0}},
		{"pendente fica fora", []Assessment{{1, 1000, p(800)}, {5, 1000, nil}}, nil, ReplaceIfHigher, Term{800, true, 1}},
		{"zero conta", []Assessment{{1, 1000, p(800)}, {1, 1000, p(0)}}, nil, ReplaceIfHigher, Term{400, true, 0}},
		{"recuperação substitui", []Assessment{{1, 1000, p(500)}}, p(700), ReplaceIfHigher, Term{700, true, 0}},
		{"recuperação menor ignorada", []Assessment{{1, 1000, p(500)}}, p(300), ReplaceIfHigher, Term{500, true, 0}},
		{"média com recuperação", []Assessment{{1, 1000, p(500)}}, p(800), MeanWithTerm, Term{650, true, 0}},
		{"média nunca baixa", []Assessment{{1, 1000, p(500)}}, p(100), MeanWithTerm, Term{500, true, 0}},
	}
	for _, c := range cases {
		if got := TermAverage(c.items, c.recovery, c.rule); got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestProject(t *testing.T) {
	cases := []struct {
		name   string
		closed []int
		want   Outlook
	}{
		{"início do ano", nil, Outlook{Remaining: 4, Needed: 600, Reachable: true}},
		{"arredonda para cima", []int{620}, Outlook{Remaining: 3, Needed: 600, Reachable: true}},
		{"abaixo", []int{500}, Outlook{Remaining: 3, Needed: 640, Reachable: true}},
		{"já garantido", []int{1000, 1000, 1000}, Outlook{Remaining: 1, Reachable: true}},
		{"impossível", []int{100, 100, 100}, Outlook{Remaining: 1, Needed: 2100}},
		{"aprovado", []int{600, 600, 600, 600}, Outlook{Reachable: true, Passed: true}},
		{"reprovado", []int{500, 500, 500, 500}, Outlook{}},
	}
	for _, c := range cases {
		if got := Project(c.closed, 4, 600); got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}

// Quem tira exatamente a nota pedida tem de passar.
func TestNeededIsEnough(t *testing.T) {
	for _, total := range []int{3, 4} {
		for a := 0; a <= Scale; a += 10 {
			for b := 0; b <= Scale; b += 10 {
				closed := []int{a, b}
				o := Project(closed, total, 600)
				if !o.Reachable {
					continue
				}
				for range o.Remaining {
					closed = append(closed, o.Needed)
				}
				if !Project(closed, total, 600).Passed {
					t.Fatalf("total=%d notas=%d,%d precisa=%d não passa", total, a, b, o.Needed)
				}
			}
		}
	}
}

func TestCountAbsences(t *testing.T) {
	pol := AbsencePolicy{LimitPercent: 25, WarnPercent: 80, JustifiedCounts: true}
	cases := []struct {
		u, j, planned int
		counts        bool
		want          Absences
	}{
		{3, 1, 0, true, Absences{4, 0, AbsenceUnknown}},
		{0, 0, 40, true, Absences{0, 10, AbsenceOK}},
		{7, 0, 40, true, Absences{7, 10, AbsenceOK}},
		{6, 2, 40, true, Absences{8, 10, AbsenceNear}},
		{6, 2, 40, false, Absences{6, 10, AbsenceOK}},
		{10, 0, 40, true, Absences{10, 10, AbsenceNear}},
		{11, 0, 40, true, Absences{11, 10, AbsenceOver}},
	}
	for _, c := range cases {
		pol.JustifiedCounts = c.counts
		if got := CountAbsences(c.u, c.j, c.planned, pol); got != c.want {
			t.Errorf("%+v: got %+v", c, got)
		}
	}
}
