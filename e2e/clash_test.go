//go:build e2e

package e2e

import (
	"strings"
	"testing"
)

// slots conta os horários de um espaço que a pessoa vê.
func slots(c *client, ws string) int {
	c.t.Helper()
	return len(call[[]obj](c, "GET", ws+"/timetable", nil, 200))
}

// Terça: 7º A 7:30-9:10 e 8º B 9:30-11:10 no colégio, Lia 16:30-17:30 à parte.
func TestScreenClashSlot(t *testing.T) {
	t.Parallel()
	for _, s := range []screen{phone, desktop} {
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			m := newMarina(t)
			p := newTab(t, s, m.client)
			p.at("2027-06-08 12:00")
			alert := p.Locator("dialog[open]").GetByRole("alert")
			before := slots(m.client, m.personal)

			p.open("/semana")
			must(t, expectUI.Locator(p.role("region", "Choque de horário")).ToHaveCount(0))
			p.click("button", "Mudar o horário")
			p.click("button", "Adicionar horário")
			p.choose("Turma", "Lia, Reforço, Aula particular")
			p.choose("Dia", "Terça")
			p.fill("Começa", "11:00")
			p.fill("Acaba", "12:00")
			p.click("button", "Adicionar")
			p.sees(alert, "Choque de horário com 8º B, Colégio Exemplo, 9:30 às 11:10.")
			if n := slots(m.client, m.personal); n != before {
				t.Fatal("gravou antes de avisar")
			}

			// Mudar a hora tira o aviso e volta a verificar.
			p.fill("Começa", "09:00")
			p.click("button", "Adicionar")
			p.sees(alert, "Choque de horário com 7º A, Colégio Exemplo, 7:30 às 9:10; 8º B, Colégio Exemplo, 9:30 às 11:10.")
			p.fill("Começa", "11:00")
			p.click("button", "Adicionar")
			p.sees(alert, "8º B")
			p.click("button", "Adicionar mesmo assim")
			p.closed()
			if n := slots(m.client, m.personal); n != before+1 {
				t.Fatalf("horários: %d", n)
			}

			// A Semana mostra o choque que ficou, em cima e nas duas aulas.
			p.open("/semana?data=2027-06-15")
			p.sees(p.role("region", "Choque de horário"),
				"Terça, 15 de junho: 8º B (Colégio Exemplo, 9:30 às 11:10) e Lia (Aula particular, 11:00 às 12:00)")
			must(t, expectUI.Locator(p.Locator("main a[href*='dia=2027-06-15']:visible").GetByText("Choque")).ToHaveCount(2))

			// Encurtar não cria choque; aulas seguidas não chocam.
			p.click("button", "Mudar o horário")
			p.click("button", "Editar Terça, 11:00 às 12:00: Lia, Reforço, Aula particular")
			p.fill("Começa", "11:10")
			p.click("button", "Salvar")
			p.closed()
			must(t, expectUI.Locator(p.role("region", "Choque de horário")).ToHaveCount(0))
		})
	}
}

// Só conta o que coincide mesmo: datas, feriados e aulas que não vai haver.
func TestScreenClashDates(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	p := newTab(t, phone, m.client)
	p.at("2027-06-08 12:00")
	alert := p.Locator("dialog[open]").GetByRole("alert")
	extra := func(day, from string) {
		p.open("/semana")
		p.click("button", "Marcar aula extra")
		p.choose("Turma", "Lia, Reforço, Aula particular")
		p.fill("Dia", day)
		p.fill("Começa", from)
		p.click("button", "Marcar")
	}
	extra("2027-06-15", "08:30") // acaba às 9:20, dentro do 7º A
	p.sees(alert, "Choque de horário com 7º A, Colégio Exemplo, 7:30 às 9:10.")
	call[[]obj](m.admin, "POST", m.school+"/days-off", []obj{{"name": "Recesso", "starts_on": "2027-06-15", "ends_on": "2027-06-15"}}, 201)
	extra("2027-06-15", "08:30") // agora é feriado no colégio
	p.closed()
	extra("2027-06-22", "11:10")
	p.closed()

	// Um horário que começa mais tarde choca só a partir daí.
	call[obj](m.admin, "POST", m.maths+"/timetable", obj{"weekday": 5, "starts_at": "14:00", "ends_at": "15:00", "valid_from": "2027-07-01"}, 201)
	slot := func(until string) {
		body := obj{"weekday": 5, "starts_at": "14:30", "ends_at": "15:30", "valid_from": "2027-06-08", "valid_until": until}
		lia := call[[]obj](m.client, "GET", m.personal+"/courses", nil, 200)[0]
		call[obj](m.client, "POST", m.personal+"/courses/"+id(lia)+"/timetable", body, 201)
	}
	slot("2027-06-30") // não se cruzam
	p.open("/semana")
	p.click("button", "Mudar o horário")
	p.click("button", "Editar Sexta, 14:30 às 15:30: Lia, Reforço, Aula particular")
	p.fill("Último dia", "2027-07-01") // 1 de julho é quinta: ainda não há sexta em comum
	p.click("button", "Salvar")
	p.closed()
	p.click("button", "Mudar o horário")
	p.click("button", "Editar Sexta, 14:30 às 15:30: Lia, Reforço, Aula particular")
	p.fill("Último dia", "")
	p.click("button", "Salvar")
	p.sees(alert, "Choque de horário com 7º A, Colégio Exemplo, 14:00 às 15:00, a partir de 02/07.")
}

// Quem coordena vê o choque dentro da escola, nunca o que o professor faz fora.
func TestScreenClashOtherTeacher(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	p := newTab(t, desktop, m.admin)
	p.at("2027-06-08 12:00")
	p.open("/espacos/" + strings.TrimPrefix(m.school, "/api/workspaces/") + "/materias/" + m.mathsID + "/alunos")
	add := func(from, to string) {
		p.click("button", "Adicionar horário")
		p.choose("Dia", "Terça")
		p.fill("Começa", from)
		p.fill("Acaba", to)
		p.click("button", "Adicionar")
	}
	add("16:30", "17:30") // a Lia é às 16:30, mas isso não é da escola
	p.closed()
	add("11:00", "12:00")
	p.sees(p.Locator("dialog[open]").GetByRole("alert"), "Choque de horário com 8º B, Colégio Exemplo, 9:30 às 11:10.")
}
