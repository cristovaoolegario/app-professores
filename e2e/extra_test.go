//go:build e2e

package e2e

import (
	"slices"
	"testing"

	pw "github.com/mxschmitt/playwright-go"
)

// extras devolve as aulas fora do horário da semana de day.
func (m marina) extras(day string) (out []obj) {
	for _, i := range call[obj](m.client, "GET", m.school+"/week?date="+day, nil, 200)["items"].([]any) {
		if l := i.(obj); l["slot_id"] == nil {
			out = append(out, l)
		}
	}
	return out
}

// Marca uma reposição, muda-a de dia, faz a chamada e por fim apaga-a.
func TestScreenExtraLesson(t *testing.T) {
	t.Parallel()
	for _, s := range []screen{phone, desktop} {
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			m := newMarina(t)
			p := newTab(t, s, m.client)
			p.at("2027-06-08 12:00")
			p.open("/semana")
			p.click("button", "Marcar aula extra")
			p.value(p.field("Dia"), "2027-06-08")
			p.choose("Turma", "7º A, Matemática, Colégio Exemplo")
			p.fill("Dia", "2027-06-16")
			p.fill("Começa", "10:00")
			p.fill("Horas-aula", "2")
			p.fill("Assunto", "Reposição")
			p.click("button", "Marcar")
			p.closed()

			// A Semana salta para o dia da aula.
			p.atPath("/semana?data=2027-06-16")
			if got := m.extras("2027-06-16"); len(got) != 1 || got[0]["periods"] != 2.0 || got[0]["topic"] != "Reposição" {
				t.Fatalf("aulas extra: %v", got)
			}
			link := p.Locator("main a[href*='dia=2027-06-16']:visible")
			p.sees(link, "Reposição")
			if s == desktop { // duas horas-aula: 100 minutos na grelha
				box, err := link.BoundingBox()
				must(t, err)
				if box.Height < 108 || box.Height > 112 {
					t.Errorf("altura: %v", box.Height)
				}
			}

			must(t, link.Click())
			p.sees(p.Locator("main"), "Esta aula ainda não aconteceu.")
			p.sees(p.Locator(".lesson"), "Matemática: Reposição, vale 2 horas-aula")
			p.click("button", "Editar aula extra")
			p.fill("Dia", "2027-06-08")
			p.fill("Horas-aula", "1")
			p.click("button", "Salvar") // às 10:00 há 8º B: avisa, e deixa seguir
			p.click("button", "Salvar mesmo assim")
			p.sees(p.Locator(".lesson"), "Hoje, 10:00")
			p.sees(p.Locator(".lesson"), "vale 1 hora-aula")

			// Com marcas por gravar não deixa sair para editar.
			p.click("button", "Caio Ferraz, presente")
			must(t, expectUI.Locator(p.role("button", "Editar aula extra")).ToBeDisabled())
			p.click("button", "Terminar: 1 falta")
			p.click("button", "Editar aula extra")
			p.click("button", "Apagar aula")
			if len(m.extras("2027-06-08")) != 1 {
				t.Fatal("apagou uma aula com chamada ao primeiro toque")
			}
			p.click("button", "Apagar mesmo, com a chamada já feita")
			p.atPath("/semana?data=2027-06-08")
			p.heading("Semana")
			if got := m.extras("2027-06-08"); len(got) != 0 {
				t.Errorf("a aula ficou: %v", got)
			}
		})
	}
}

// Duas aulas da mesma matéria não podem começar à mesma hora.
func TestScreenExtraLessonConflict(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	p := newTab(t, desktop, m.client)
	p.at("2027-06-08 07:10")
	p.open("/semana")
	p.click("button", "Marcar aula extra")
	p.value(p.field("Turma"), "")
	p.choose("Turma", "7º A, Matemática, Colégio Exemplo")
	p.fill("Dia", "2027-06-10") // quinta, 7:30: está no horário
	p.fill("Começa", "07:30")
	p.click("button", "Marcar")
	p.sees(p.Locator("dialog").GetByRole("alert"), "Esta matéria já tem uma aula nesse dia e hora.")
	p.fill("Começa", "11:00")
	p.click("button", "Marcar")
	p.closed()

	// Aparece também em Hoje, no dia dela; as do horário não se editam assim.
	p.at("2027-06-10 10:50")
	p.open("/hoje")
	p.sees(p.role("region", "Próxima aula"), "Em 10 minutos")
	if got := texts(t, p.role("region", "O seu dia").GetByRole("listitem")); !slices.Equal(got, []string{
		"7:30 9:10 7º A Matemática Colégio Exemplo Sem chamada", "11:00 7º A Matemática Colégio Exemplo",
	}) {
		t.Errorf("o dia: %q", got)
	}
	p.click("link", "Fazer a chamada")
	must(t, expectUI.Locator(p.role("button", "Editar aula extra")).ToBeVisible())
	p.open(m.tuesday())
	p.sees(p.Locator(".lesson"), "7:30 às 9:10")
	must(t, expectUI.Locator(p.role("button", "Editar aula extra")).ToHaveCount(0))
}

func TestScreenExtraLessonNoClasses(t *testing.T) {
	t.Parallel()
	p := newTab(t, phone, signIn(t, newEmail()))
	p.open("/semana")
	p.click("button", "Marcar aula extra")
	must(t, expectUI.Locator(p.GetByRole("link", pw.PageGetByRoleOptions{Name: "Ir para Turmas"})).ToBeVisible())
}
