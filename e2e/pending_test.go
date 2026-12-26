//go:build e2e

package e2e

import (
	"fmt"
	"testing"
)

type pending struct {
	Assessments []struct {
		Title   string
		Missing int
	}
	Absences []struct {
		Name, Level    string
		Counted, Limit int
	}
}

func (c *client) pending(ws, query string) string {
	c.t.Helper()
	p := call[pending](c, "GET", ws+"/pending"+query, nil, 200)
	return fmt.Sprint(p.Assessments, p.Absences)
}

func TestPending(t *testing.T) {
	t.Parallel()
	admin, ws := createSchool(t, "Colégio Exemplo")
	ana := invite(t, admin, ws, newEmail(), "teacher")
	bruno := invite(t, admin, ws, newEmail(), "teacher")
	d := newDiary(admin, ana, ws) // prova de 10/03/2025 com uma nota de duas; um aluno com uma falta

	// Na véspera da prova ainda não falta nada; sem carga horária não há limite.
	for query, want := range map[string]string{
		"?date=2025-03-09": "[] []",
		"?date=2025-03-10": "[{Prova 1}] []",
		"":                 "[{Prova 1}] []",
	} {
		if got := ana.pending(ws, query); got != want {
			t.Errorf("pendências%s: %s, esperava %s", query, got, want)
		}
	}
	call[obj](ana, "GET", ws+"/pending?date=ontem", nil, 422)

	// Com 4 horas-aula no ano o limite é 1: uma falta já avisa, duas passam.
	call[obj](admin, "PATCH", d.course, obj{"planned_periods": 4}, 200)
	if got, want := ana.pending(ws, ""), "[{Prova 1}] [{Aluno Um near 1 1}]"; got != want {
		t.Errorf("perto do limite: %s, esperava %s", got, want)
	}
	call[obj](ana, "PATCH", d.lesson, obj{"periods": 2}, 200)
	if got, want := ana.pending(ws, ""), "[{Prova 1}] [{Aluno Um over 2 1}]"; got != want {
		t.Errorf("acima do limite: %s, esperava %s", got, want)
	}

	// Só para quem dá a matéria: nem a coordenação nem os colegas; de fora, 404.
	for _, c := range []*client{admin, bruno} {
		if got := c.pending(ws, ""); got != "[] []" {
			t.Errorf("pendências de outra pessoa: %s", got)
		}
	}
	call[obj](signIn(t, newEmail()), "GET", ws+"/pending", nil, 404)

	// A recuperação não é de todos, por isso nunca fica por lançar.
	call[obj](ana, "POST", d.course+"/assessments",
		obj{"term_id": d.termID, "title": "Recuperação", "kind": "recovery", "held_on": "2025-04-01"}, 201)
	// Quem saiu não conta, nem nas notas nem nas faltas.
	call[obj](admin, "PATCH", d.class+"/students/"+id(d.students[1]), obj{"left_on": "2025-04-01"}, 200)
	if got, want := ana.pending(ws, ""), "[] [{Aluno Um over 2 1}]"; got != want {
		t.Errorf("depois da saída: %s, esperava %s", got, want)
	}
	call[obj](admin, "PATCH", d.class+"/students/"+id(d.students[0]), obj{"left_on": "2025-04-01"}, 200)
	if got := ana.pending(ws, ""); got != "[] []" {
		t.Errorf("turma vazia: %s", got)
	}
	// Turma arquivada também não.
	call[obj](admin, "PATCH", d.class+"/students/"+id(d.students[1]), obj{"left_on": nil}, 200)
	if got := ana.pending(ws, ""); got != "[{Prova 1}] []" {
		t.Errorf("aluno de volta: %s", got)
	}
	call[obj](admin, "PATCH", d.class, obj{"archived": true}, 200)
	if got := ana.pending(ws, ""); got != "[] []" {
		t.Errorf("turma arquivada: %s", got)
	}
}
