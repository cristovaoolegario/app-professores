//go:build e2e

package e2e

import (
	"testing"
)

// Marca os feriados do ano, junta um recesso, muda-o e apaga-o.
func TestScreenDaysOff(t *testing.T) {
	t.Parallel()
	for _, s := range []screen{phone, desktop} {
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			c := signIn(t, newEmail())
			p := newTab(t, s, c)
			p.allowErrors = true // o Chromium regista a resposta 422
			ws := "/api/workspaces/" + c.me().Workspaces[0].ID
			class := call[obj](c, "POST", ws+"/classes", obj{"name": "Lia", "school_year": 2027}, 201)["id"].(string)
			course := call[obj](c, "POST", ws+"/courses", obj{"class_id": class, "subject": "Reforço"}, 201)["id"].(string)
			call[obj](c, "POST", ws+"/courses/"+course+"/timetable", obj{
				"weekday": 2, "starts_at": "10:00", "ends_at": "11:00", "valid_from": "2027-01-01"}, 201)

			p.at("2027-09-06 09:00")
			p.open("/turmas")
			p.click("button", "Marcar dias sem aula: Aulas particulares, 2027")
			p.click("button", "Marcar feriados nacionais")
			p.sees(p.Locator("dialog[open]"), "Sexta-feira Santa, sexta, 26/03")
			p.sees(p.Locator("dialog[open]"), "Carnaval, 08/02 a 09/02 (facultativo)")
			p.sees(p.Locator("dialog[open]"), "Corpus Christi, quinta, 27/05 (facultativo)")
			must(t, p.GetByLabel("Carnaval").Check())
			p.click("button", "Marcar feriados")
			p.closed()
			p.sees(p.Locator("main"), "O próximo: Independência, terça, 07/09")
			if n := len(call[[]obj](c, "GET", ws+"/days-off", nil, 200)); n != 11 {
				t.Errorf("feriados: %d", n)
			}

			// A terça é feriado: a aula aparece riscada do dia, sem pedir chamada.
			p.at("2027-09-07 12:00")
			p.open("/hoje")
			p.heading("Boa tarde")
			p.sees(p.role("region", "O seu dia"), "Sem aula: Independência")
			p.sees(p.Locator("main"), "Nenhuma aula hoje")
			p.open("/semana?data=2027-09-07")
			p.sees(p.Locator(".week li a:visible"), "Sem aula: Independência")

			// Um recesso, com os dois dias; depois só um; depois nenhum.
			p.open("/turmas")
			edit := func() { p.click("button", "Alterar dias sem aula: Aulas particulares, 2027") }
			edit()
			p.click("button", "Adicionar outro dia")
			p.fill("Motivo", "Recesso")
			p.fill("Dia", "2027-09-15")
			p.fill("Até", "2027-09-14")
			p.click("button", "Adicionar")
			p.sees(p.Locator("dialog[open]").GetByRole("alert"), "o último dia não pode vir antes do primeiro")
			p.fill("Dia", "2027-09-13")
			p.click("button", "Adicionar")
			p.closed()
			p.sees(p.Locator("main"), "O próximo: Independência")
			edit()
			p.sees(p.Locator("dialog[open]"), "13/09 a 14/09")
			p.click("button", "Editar Recesso")
			p.fill("Até", "")
			p.click("button", "Salvar")
			p.closed()
			week := call[obj](c, "GET", ws+"/week?date=2027-09-14", nil, 200)["items"].([]any)[0].(obj)
			if week["day_off"] != nil {
				t.Errorf("a terça continuou sem aula: %v", week)
			}
			edit()
			p.click("button", "Editar Recesso")
			p.click("button", "Apagar")
			p.closed()
			if n := len(call[[]obj](c, "GET", ws+"/days-off", nil, 200)); n != 11 {
				t.Errorf("depois de apagar: %d", n)
			}
		})
	}
}

// Marca que uma aula não aconteceu, já com a chamada feita, e volta atrás.
func TestScreenLessonCancelled(t *testing.T) {
	t.Parallel()
	for _, s := range []screen{phone, desktop} {
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			m := newMarina(t)
			p := newTab(t, s, m.client)
			p.at("2027-06-08 12:00")
			p.open(m.tuesday())
			p.click("button", "Caio Ferraz, presente")
			p.click("button", "Terminar: 1 falta")
			p.sees(p.Locator(".done"), "Chamada feita")
			p.click("button", "Não houve aula")
			p.sees(p.Locator("dialog[open]"), "A chamada que já fez desta aula é apagada.")
			p.fill("Motivo", "Passeio")
			p.click("button", "Apagar a chamada e marcar")
			p.sees(p.Locator(".lesson"), "Sem aula: Passeio")
			must(t, expectUI.Locator(p.role("list", "Alunos")).ToHaveCount(0))

			// As faltas voltam ao que eram e a aula deixa de estar por fazer.
			lesson := m.lesson("2027-06-08", "07:30:00")
			if lesson["cancel_reason"] != "Passeio" || lesson["attendance_taken_at"] != nil {
				t.Errorf("a aula: %v", lesson)
			}
			for _, st := range call[[]obj](m.client, "GET", m.maths+"/summary", nil, 200) {
				if st["name"] == "Caio Ferraz" && st["absences"].(obj)["counted"] != 2.0 {
					t.Errorf("faltas do Caio: %v", st["absences"])
				}
			}
			p.open("/hoje")
			p.sees(p.role("region", "O seu dia"), "Sem aula: Passeio")

			p.open(m.tuesday())
			p.click("button", "Houve aula")
			must(t, expectUI.Locator(p.role("button", "Todo mundo veio")).ToBeVisible())

			// A de quinta ainda vem aí.
			p.open(m.screen("chamada") + "?dia=2027-06-10&hora=07:30")
			p.click("button", "Não vai haver aula")
			p.click("button", "Marcar sem aula")
			p.sees(p.Locator(".lesson"), "Sem aula")
			p.click("button", "Vai haver aula")
			must(t, expectUI.Locator(p.role("button", "Não vai haver aula")).ToBeVisible())
		})
	}
}

func (m marina) lesson(day, time string) obj {
	for _, i := range call[obj](m.client, "GET", m.school+"/week?date="+day, nil, 200)["items"].([]any) {
		if l := i.(obj); l["day"] == day && l["starts_at"] == time {
			return l
		}
	}
	return nil
}

// Num feriado em que afinal houve aula, a professora diz que sim e faz a chamada.
func TestScreenHolidayWithLesson(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	call[obj](m.client, "POST", m.school+"/days-off", []obj{{"name": "x", "starts_on": "2027-06-08"}}, 403)
	call[[]obj](m.admin, "POST", m.school+"/days-off", []obj{{"name": "Aniversário da cidade", "starts_on": "2027-06-08"}}, 201)
	p := newTab(t, phone, m.client)
	p.at("2027-06-09 12:00")
	p.open("/hoje")
	p.sees(p.role("region", "Está parado"), "Chamada de segunda") // a de terça não
	p.open(m.tuesday())
	p.sees(p.Locator(".lesson"), "Sem aula: Aniversário da cidade")
	p.click("button", "Houve aula")
	p.click("button", "Todo mundo veio")
	p.sees(p.Locator(".done"), "Chamada feita: ninguém faltou")
}
