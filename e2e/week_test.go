//go:build e2e

package e2e

import (
	"slices"
	"testing"

	pw "github.com/mxschmitt/playwright-go"
)

func labels(t *testing.T, l pw.Locator) []string {
	t.Helper()
	all, err := l.All()
	must(t, err)
	out := make([]string, 0, len(all))
	for _, one := range all {
		label, err := one.GetAttribute("aria-label")
		must(t, err)
		out = append(out, label)
	}
	return out
}

func TestScreenWeekPhone(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	p := newTab(t, phone, m.client)
	p.at("2027-06-08 07:10")
	p.open("/semana")
	p.sees(p.Locator(".week-head"), "7 a 11 de junho, 5 aulas")
	if got := labels(t, p.Locator(".days button")); !slices.Equal(got, []string{
		"Segunda, 7 de junho, 1 aula sem chamada", "Terça, 8 de junho, hoje", "Quarta, 9 de junho", "Quinta, 10 de junho", "Sexta, 11 de junho",
	}) {
		t.Errorf("dias: %q", got)
	}
	p.heading("Hoje, 8 de junho")
	list := p.Locator(".day-list li")
	if got := texts(t, list); !slices.Equal(got, []string{
		"7:30 9:10 7º A Em 20 minutos Matemática Colégio Exemplo",
		"9:30 11:10 8º B Álgebra Colégio Exemplo",
		"16:30 17:30 Lia Reforço Aula particular",
	}) {
		t.Errorf("hoje: %q", got)
	}
	p.hidden(p.Locator(".week-grid"))

	p.click("button", "Quarta, 9 de junho")
	p.heading("Quarta, 9 de junho")
	p.sees(p.Locator(".day-list"), "Sem aulas")
	p.click("button", "Segunda, 7 de junho, 1 aula sem chamada")
	p.sees(list, "Sem chamada")
	must(t, expectUI.Locator(p.role("button", "Segunda, 7 de junho, 1 aula sem chamada")).ToBeFocused())

	// Faz a chamada e, ao voltar, está no mesmo dia, já feita.
	must(t, list.GetByRole("link").Click())
	p.heading("Chamada: 8º B")
	p.click("button", "Todo mundo veio")
	p.sees(p.Locator(".done"), "Chamada feita")
	_, err := p.GoBack()
	must(t, err)
	p.heading("Segunda, 7 de junho")
	p.sees(list, "Chamada feita")
}

func TestScreenWeekDesktop(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	call[obj](m.client, "POST", m.maths+"/lessons", obj{"held_on": "2027-06-08", "starts_at": "07:30", "topic": "Frações equivalentes"}, 201)
	p := newTab(t, desktop, m.client)
	p.at("2027-06-08 09:20")
	p.open("/semana")
	p.sees(p.Locator(".week-head"), "5 aulas, 2 sem chamada")
	p.sees(p.Locator(".arrows"), "7 a 11 de junho")
	want := []string{
		"8º B, 9:30 às 11:10, Álgebra, Colégio Exemplo, Sem chamada",
		"7º A, 7:30 às 9:10, Frações equivalentes, Colégio Exemplo, Sem chamada",
		"8º B, 9:30 às 11:10, Álgebra, Colégio Exemplo, Em 10 minutos",
		"Lia, 16:30 às 17:30, Reforço, Aula particular",
		"7º A, 7:30 às 9:10, Matemática, Colégio Exemplo",
	}
	if got := labels(t, p.Locator(".week-grid a")); !slices.Equal(got, want) {
		t.Errorf("grelha: %q", got)
	}
	p.hidden(p.Locator(".day-list"))
	// A altura é a duração: 100 minutos contra 60.
	long, err := p.role("link", want[0]).BoundingBox()
	must(t, err)
	short, err := p.role("link", want[3]).BoundingBox()
	must(t, err)
	if ratio := long.Height / short.Height; ratio < 1.6 || ratio > 1.72 {
		t.Errorf("alturas: %v e %v", long.Height, short.Height)
	}

	// Para trás: a semana vazia e a das aulas dadas fora do horário.
	p.click("link", "Semana anterior")
	p.atPath("/semana?data=2027-05-31")
	p.sees(p.Locator(".arrows"), "31 de maio a 4 de junho")
	p.sees(p.Locator(".week-head"), "sem aulas")
	p.click("link", "Semana anterior")
	p.sees(p.Locator(".arrows"), "24 a 28 de maio")
	if got := labels(t, p.Locator(".week-grid a")); !slices.Equal(got, []string{
		"7º A, 7:30, Matemática, Colégio Exemplo, Chamada feita", "7º A, 7:30, Matemática, Colégio Exemplo, Chamada feita",
	}) {
		t.Errorf("semana de maio: %q", got)
	}
	p.click("link", "Voltar a esta semana")
	p.atPath("/semana")
	p.click("link", want[1])
	p.sees(p.Locator("main"), "Hoje, 7:30 às 9:10")

	// Um endereço estragado mostra a semana de hoje.
	p.open("/semana?data=amanha")
	p.sees(p.Locator(".arrows"), "7 a 11 de junho")
}

// O horário muda-se sem sair da Semana, em todos os espaços.
func TestScreenWeekTimetable(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	p := newTab(t, desktop, m.client)
	p.allowErrors = true // o 409 fica na consola
	p.at("2027-06-08 07:10")
	p.open("/semana")
	p.click("button", "Mudar o horário")
	p.heading("Mudar o horário")
	if got := texts(t, p.Locator("dialog li")); len(got) != 5 || got[0] != "Segunda, 9:30 às 11:10 8º B, Álgebra, Colégio Exemplo Editar" {
		t.Errorf("horários: %q", got)
	}
	p.click("button", "Editar Terça, 16:30 às 17:30: Lia, Reforço, Aula particular")
	p.choose("Dia", "Sexta")
	p.click("button", "Salvar")
	p.closed()
	must(t, expectUI.Locator(p.role("region", "Sexta, 11 de junho").GetByRole("link")).ToHaveCount(1))

	add := func(course, day, from, to string) {
		p.click("button", "Mudar o horário")
		p.click("button", "Adicionar horário")
		p.choose("Turma", course)
		p.choose("Dia", day)
		p.fill("Começa", from)
		p.fill("Acaba", to)
		p.click("button", "Adicionar")
	}
	// Num sábado, e ao mesmo tempo que outra: aparecem as duas, lado a lado.
	add("7º A, Matemática, Colégio Exemplo", "Sábado", "08:00", "09:00")
	p.closed()
	p.sees(p.Locator(".arrows"), "7 a 12 de junho")
	add("Lia, Reforço, Aula particular", "Sábado", "08:30", "09:30")
	p.click("button", "Adicionar mesmo assim") // avisa do choque
	p.closed()
	saturday := p.role("region", "Sábado, 12 de junho").GetByRole("link")
	must(t, expectUI.Locator(saturday).ToHaveCount(2))
	a, err := saturday.Nth(0).BoundingBox()
	must(t, err)
	b, err := saturday.Nth(1).BoundingBox()
	must(t, err)
	if a.X+a.Width > b.X {
		t.Errorf("as aulas tapam-se: %v e %v", a, b)
	}
	add("7º A, Matemática, Colégio Exemplo", "Sábado", "08:00", "08:50")
	p.sees(p.Locator("dialog").GetByRole("alert"), "Esta matéria já tem uma aula nessa hora.")
}

func TestScreenWeekEmpty(t *testing.T) {
	t.Parallel()
	p := newTab(t, phone, signIn(t, newEmail()))
	p.at("2027-06-12 10:00") // sábado
	p.open("/semana")
	p.heading("Hoje, 12 de junho")
	p.sees(p.Locator(".week-head"), "7 a 12 de junho, sem aulas")
	p.click("button", "Mudar o horário")
	p.click("link", "Ir para Turmas")
	p.atPath("/turmas")
}

// Aberta na mesa, a página acompanha a hora.
func TestScreenWeekKeepsUp(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	p := newTab(t, desktop, m.client)
	must(t, p.Clock().Install(pw.ClockInstallOptions{Time: clock(t, "2027-06-08 09:05")}))
	p.open("/semana")
	p.sees(p.Locator(".week-head"), "1 sem chamada")
	must(t, p.Clock().FastForward("06:00"))
	p.sees(p.Locator(".week-head"), "2 sem chamada")
}
