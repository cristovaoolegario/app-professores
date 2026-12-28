//go:build e2e

package e2e

import (
	"testing"
)

// roster devolve os alunos de uma turma, pelo nome.
func roster(c *client, class string) map[string]obj {
	out := map[string]obj{}
	for _, s := range call[[]obj](c, "GET", class+"/students", nil, 200) {
		out[s["name"].(string)] = s
	}
	return out
}

func TestTransfer(t *testing.T) {
	t.Parallel()
	admin, ws := createSchool(t, "Colégio Exemplo")
	coord := invite(t, admin, ws, newEmail(), "coordinator")
	ana := invite(t, admin, ws, newEmail(), "teacher")
	bruno := invite(t, admin, ws, newEmail(), "teacher")
	d := newDiary(coord, ana, ws) // prova de 10/03/2025: o Aluno Um tem 8,0 e uma falta
	newClass := func(name string, year int) string {
		return id(call[obj](coord, "POST", ws+"/classes", obj{"school_year": year, "name": name}, 201))
	}
	other := newClass("7º B", 2025)
	course := ws + "/courses/" + id(call[obj](coord, "POST", ws+"/courses",
		obj{"class_id": other, "teacher_id": bruno.me().ID, "subject": "Matemática"}, 201))
	for title, day := range map[string]string{"Antes": "2025-03-12", "Depois": "2025-03-25"} {
		call[obj](bruno, "POST", course+"/assessments", obj{"term_id": d.termID, "title": title, "held_on": day}, 201)
	}
	call[[]obj](coord, "POST", ws+"/classes/"+other+"/students", obj{"names": []string{"Aluno Três"}}, 201)
	one := id(d.students[0])
	move := d.class + "/students/" + one + "/transfer"
	to := obj{"class_id": other, "moved_on": "2025-03-20"}

	// Só a gestão, e só para outra turma aberta do mesmo ano.
	call[obj](ana, "POST", move, to, 403)
	call[obj](signIn(t, newEmail()), "POST", move, to, 404)
	archived := newClass("7º C", 2025)
	call[obj](coord, "PATCH", ws+"/classes/"+archived, obj{"archived": true}, 200)
	for _, class := range []string{d.classID, archived, newClass("7º A", 2026)} {
		call[obj](coord, "POST", move, obj{"class_id": class, "moved_on": "2025-03-20"}, 422)
	}
	call[obj](coord, "POST", move, obj{"class_id": other}, 422)
	if s := roster(coord, d.class)["Aluno Um"]; s["left_on"] != nil {
		t.Fatalf("uma mudança recusada mexeu no aluno: %v", s)
	}

	call[obj](coord, "POST", move, to, 204)
	call[obj](coord, "POST", move, to, 409)
	expect(t, roster(coord, d.class)["Aluno Um"], obj{"left_on": "2025-03-20", "to_class": "7º B", "roll_number": 1.0})
	expect(t, roster(coord, ws+"/classes/"+other)["Aluno Um"],
		obj{"left_on": nil, "joined_on": "2025-03-20", "from_class": "7º A", "transferred": true, "roll_number": 2.0})
	// Cada professor só vê o nome das turmas que dá.
	expect(t, roster(bruno, ws+"/classes/"+other)["Aluno Um"], obj{"from_class": nil, "transferred": true})
	expect(t, roster(ana, d.class)["Aluno Um"], obj{"to_class": ""})

	// A nota fica na turma antiga; na nova só falta a prova depois da mudança.
	if s := call[[]student](ana, "GET", d.course+"/summary", nil, 200)[0]; s.Terms[0].Average == nil || *s.Terms[0].Average != 800 {
		t.Errorf("turma antiga: %+v", s)
	}
	if got, want := bruno.pending(ws, ""), "[{Antes 1} {Depois 2}] []"; got != want {
		t.Errorf("pendências: %s, esperava %s", got, want)
	}

	// Voltar retoma a matrícula antiga, com o mesmo número.
	call[obj](coord, "POST", ws+"/classes/"+other+"/students/"+one+"/transfer", obj{"class_id": d.classID, "moved_on": "2025-03-27"}, 204)
	expect(t, roster(coord, d.class)["Aluno Um"], obj{"left_on": nil, "roll_number": 1.0, "transferred": false})
	expect(t, roster(coord, ws+"/classes/"+other)["Aluno Um"], obj{"left_on": "2025-03-27"})
}

// Muda o Caio do 7º A para o 8º B e vê-o nas duas turmas.
func TestScreenTransfer(t *testing.T) {
	t.Parallel()
	for _, s := range []screen{phone, desktop} {
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			m := newMarina(t)
			p := newTab(t, s, m.admin)
			p.at("2027-06-08 12:00")
			p.open(m.screen("alunos"))
			p.editStudent("Caio Ferraz")
			p.click("button", "Mudar de turma")
			p.sees(p.Locator("dialog[open]"), "As notas e as faltas ficam guardadas em 7º A.")
			p.value(p.field("A partir de"), "2027-06-08")
			p.choose("Turma nova", "8º B")
			p.click("button", "Mudar de turma")
			p.closed()
			p.sees(p.Locator(".student-head"), "Passou para 8º B em 08/06")
			p.click("button", "Editar")
			p.sees(p.Locator("dialog[open]"), "Para voltar, mude-o de turma a partir de 8º B.")
			p.fill("Nome", "Caio Ferraz Lima")
			p.click("button", "Salvar")
			p.closed()
			p.heading("Caio Ferraz Lima")
			p.click("link", "Voltar para os alunos: 7º A")
			p.sees(p.role("region", "Alunos"), "Passou para 8º B")

			// A professora faz a chamada: ontem ainda não estava no 8º B, hoje já.
			q := newTab(t, s, m.client)
			q.at("2027-06-08 12:00")
			algebra := "/espacos/" + m.school[len("/api/workspaces/"):] + "/materias/" + m.algebra[len(m.school+"/courses/"):]
			q.open(algebra + "/alunos")
			q.sees(q.role("region", "Alunos"), "Veio de 7º A em 08/06")
			q.open(algebra + "/chamada?dia=2027-06-08&hora=09:30")
			must(t, expectUI.Locator(q.role("button", "Caio Ferraz Lima, presente")).ToBeVisible())
			q.open(algebra + "/chamada?dia=2027-06-07&hora=09:30")
			must(t, expectUI.Locator(q.role("button", "Todo mundo veio")).ToBeVisible())
			must(t, expectUI.Locator(q.row("Caio Ferraz Lima")).ToHaveCount(0))
			q.open(m.tuesday())
			must(t, expectUI.Locator(q.role("button", "Todo mundo veio")).ToBeVisible())
			must(t, expectUI.Locator(q.row("Caio Ferraz Lima")).ToHaveCount(0))
		})
	}
}

func TestScreenTransferNowhere(t *testing.T) {
	t.Parallel()
	c := signIn(t, newEmail())
	d := newDiary(c, c, c.personal())
	p := newTab(t, phone, c)
	p.open("/espacos/" + d.ws[len("/api/workspaces/"):] + "/materias/" + d.course[len(d.ws+"/courses/"):] + "/alunos")
	p.editStudent("Aluno Um")
	p.click("button", "Mudar de turma")
	p.sees(p.Locator("dialog[open]").GetByRole("alert"), "Não há outra turma de 2025.")
}
