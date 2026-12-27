//go:build e2e

package e2e

import (
	"slices"
	"strings"
	"testing"

	pw "github.com/mxschmitt/playwright-go"
)

type planRow struct {
	Day       string
	StartsAt  string `json:"starts_at"`
	Theme     string
	Bring     string
	Rev       string
	HasLesson bool `json:"has_lesson"`
	Steps     []struct {
		Title, Text string
		Minutes     int
	}
}

func (m marina) planPath(day, time string) string { return m.maths + "/plans/" + day + "/" + time }

// plan grava um plano de Matemática e devolve o rev dele.
func (m marina) plan(day, time string, in obj) string {
	m.t.Helper()
	return call[obj](m.client, "PUT", m.planPath(day, time), in, 200)["rev"].(string)
}

func (m marina) plans() []planRow {
	m.t.Helper()
	return call[[]planRow](m.client, "GET", m.maths+"/plans", nil, 200)
}

// themes devolve "dia hora tema" de cada plano, e um * nos que ficaram sem aula.
func (m marina) themes() (out []string) {
	m.t.Helper()
	for _, p := range m.plans() {
		s := p.Day + " " + p.StartsAt[:5] + " " + p.Theme
		if !p.HasLesson {
			s += " *"
		}
		out = append(out, s)
	}
	return out
}

func (m marina) wantThemes(want ...string) {
	m.t.Helper()
	if got := m.themes(); !slices.Equal(got, want) {
		m.t.Errorf("planos %q, esperava %q", got, want)
	}
}

func fractions() obj {
	return obj{"theme": "Frações equivalentes", "bring": "Tiras de papel e tesouras.", "steps": []obj{
		{"title": "Retomada", "minutes": 10, "text": "Corrigir os exercícios 3 e 4."},
		{"title": "Tiras de papel", "minutes": 40, "text": "Em duplas."},
		{"title": "Exercícios", "minutes": 50, "text": ""},
	}}
}

func with(o obj, key string, value any) obj {
	o[key] = value
	return o
}

func TestPlans(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	path := m.planPath("2027-06-08", "07:30")
	rev := m.plan("2027-06-08", "07:30", fractions())
	if again := m.plan("2027-06-08", "07:30", fractions()); again != rev { // o pedido repetiu-se
		t.Errorf("repetir mudou o plano: %s, %s", rev, again)
	}

	// Só grava por cima do que viu.
	call[obj](m.client, "PUT", path, with(fractions(), "theme", "Outro"), 412)
	next := m.plan("2027-06-08", "07:30", with(with(fractions(), "theme", "Outro"), "base", rev))
	call[obj](m.client, "PUT", path, with(with(fractions(), "theme", "Velho"), "base", rev), 412)
	if p := m.plans(); len(p) != 1 || p[0].Theme != "Outro" || p[0].Rev != next || len(p[0].Steps) != 3 || p[0].Steps[1].Minutes != 40 {
		t.Errorf("planos: %+v", p)
	}

	// Escrever o plano não regista a aula: um feriado marcado depois ainda vale.
	if l, _ := m.lessonOn("2027-06-08"); l != nil {
		t.Error("o plano criou uma aula")
	}

	for name, bad := range map[string]obj{
		"sem tema": with(fractions(), "theme", " "), "tema longo": with(fractions(), "theme", strings.Repeat("a", 201)),
		"passo sem nome":   with(fractions(), "steps", []obj{{"title": "", "minutes": 5}}),
		"passo sem tempo":  with(fractions(), "steps", []obj{{"title": "A", "minutes": 0}}),
		"passo sem fim":    with(fractions(), "steps", []obj{{"title": "A", "minutes": 601}}),
		"passos a mais":    with(fractions(), "steps", slices.Repeat([]obj{{"title": "A", "minutes": 1}}, 31)),
		"texto longo":      with(fractions(), "bring", strings.Repeat("a", 4001)),
		"passo muito dito": with(fractions(), "steps", []obj{{"title": "A", "minutes": 1, "text": strings.Repeat("a", 4001)}}),
	} {
		t.Run(name, func(t *testing.T) { call[obj](m.client, "PUT", m.planPath("2027-06-10", "07:30"), bad, 422) })
	}
	call[obj](m.client, "PUT", m.planPath("2027-02-30", "07:30"), fractions(), 422)
	call[obj](m.client, "PUT", m.planPath("2027-06-10", "99:99"), fractions(), 422)

	call[obj](m.client, "DELETE", path, nil, 204)
	call[obj](m.client, "DELETE", path, nil, 404)
	m.wantThemes()
}

// A coordenação lê e não escreve; outro professor nem vê.
func TestPlanPermissions(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	bruno := invite(t, m.admin, m.school, newEmail(), "teacher")
	path := m.planPath("2027-06-08", "07:30")
	rev := m.plan("2027-06-08", "07:30", fractions())

	if p := call[[]planRow](m.admin, "GET", m.maths+"/plans", nil, 200); len(p) != 1 {
		t.Errorf("a gestão vê %d planos", len(p))
	}
	call[obj](m.admin, "PUT", path, with(fractions(), "base", rev), 403)
	call[obj](m.admin, "PUT", m.planPath("2027-06-10", "07:30"), fractions(), 403)
	call[obj](m.admin, "DELETE", path, nil, 403)
	call[obj](bruno, "GET", m.maths+"/plans", nil, 404)
	call[obj](bruno, "PUT", path, fractions(), 404)
	call[obj](bruno, "DELETE", path, nil, 404)
	m.wantThemes("2027-06-08 07:30 Frações equivalentes")

	// Na semana, o plano só vai para quem dá a aula.
	type week struct {
		MakesPlans bool `json:"makes_plans"`
		Items      []struct {
			CourseID string `json:"course_id"`
			Plan     *planRow
		}
	}
	count := func(c *client, ws string) (plans int, makes bool) {
		w := call[week](c, "GET", ws+"/week?date=2027-06-08", nil, 200)
		for _, l := range w.Items {
			if l.Plan != nil {
				plans++
			}
		}
		return plans, w.MakesPlans
	}
	if n, makes := count(m.client, m.school); n != 1 || !makes {
		t.Errorf("a semana da Marina: %d, %v", n, makes)
	}
	if n, makes := count(m.client, m.personal); n != 0 || !makes { // vale em todos os espaços dela
		t.Errorf("a semana das particulares: %d, %v", n, makes)
	}
	if n, makes := count(m.admin, m.school); n != 0 || makes {
		t.Errorf("a semana da gestão: %d, %v", n, makes)
	}
}

// O plano vai atrás da aula, e não se perde quando ela deixa de existir.
func TestPlanFollows(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	m.plan("2027-06-08", "07:30", fractions())
	m.plan("2027-06-15", "07:30", with(fractions(), "theme", "Comparar"))
	lesson := id(call[obj](m.client, "POST", m.maths+"/lessons", obj{"held_on": "2027-06-08", "starts_at": "07:30"}, 201))
	call[obj](m.client, "PATCH", m.school+"/lessons/"+lesson, obj{"held_on": "2027-06-09", "starts_at": "10:00"}, 200)
	m.wantThemes("2027-06-09 10:00 Frações equivalentes", "2027-06-15 07:30 Comparar")

	// A coordenação corrige o horário de terça para sexta; a aula já registada fica.
	for _, s := range call[[]obj](m.admin, "GET", m.school+"/timetable", nil, 200) {
		if s["course_id"] == m.mathsID && s["weekday"] == float64(2) {
			call[obj](m.admin, "PUT", m.school+"/timetable/"+id(s),
				obj{"weekday": 5, "starts_at": "08:20", "ends_at": "10:00", "valid_from": "2027-06-07"}, 200)
		}
	}
	m.wantThemes("2027-06-09 10:00 Frações equivalentes", "2027-06-18 08:20 Comparar")

	// Feriado, e aula que não aconteceu: o plano continua lá, sem aula.
	call[any](m.admin, "POST", m.school+"/days-off", []obj{{"name": "Recesso", "starts_on": "2027-06-18", "ends_on": "2027-06-18"}}, 201)
	call[obj](m.client, "PATCH", m.school+"/lessons/"+lesson, obj{"cancelled": true}, 200)
	m.wantThemes("2027-06-09 10:00 Frações equivalentes *", "2027-06-18 08:20 Comparar *")

	p := newTab(t, phone, m.client)
	p.at("2027-06-08 07:10")
	p.open(m.screen("aulas"))
	p.heading("Planos sem aula")
	if got := texts(t, p.role("region", "Planos sem aula").GetByRole("listitem")); len(got) != 2 || !strings.HasPrefix(got[1], "Sexta, 18/06 8:20 Comparar") {
		t.Errorf("sem aula: %q", got)
	}
	must(t, p.role("region", "Planos sem aula").GetByRole("link").Last().Click())
	p.heading("Comparar")
	p.sees(p.Locator(".plan-off"), "Recesso.")
	p.sees(p.role("button", "Usar em outra aula"), "Usar")
}

// Do separador Aulas ao plano pronto, no celular e no computador.
func TestScreenWritePlan(t *testing.T) {
	t.Parallel()
	for _, s := range []screen{phone, desktop} {
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			m := newMarina(t)
			p := newTab(t, s, m.client)
			p.at("2027-06-08 07:10")

			// Quem ainda não faz planos não vê "Sem plano" em lado nenhum.
			for _, path := range []string{"/hoje", "/semana", m.tuesday()} {
				p.open(path)
				must(t, expectUI.Locator(p.GetByRole("heading").First()).ToBeVisible())
				p.sees(p.Locator("main"), "7º A")
				must(t, expectUI.Locator(p.GetByText("Sem plano")).ToHaveCount(0))
				must(t, expectUI.Locator(p.role("link", "Planejar")).ToHaveCount(0))
			}
			p.open("/turmas")
			must(t, p.role("article", "7º A, Matemática").GetByRole("link", pw.LocatorGetByRoleOptions{Name: "Aulas"}).Click())
			p.heading("Próximas aulas")
			next := p.role("region", "Próximas aulas").GetByRole("listitem")
			if got := texts(t, next.First()); got[0] != "Hoje, 08/06 7:30 às 9:10 Matemática Planejar" {
				t.Errorf("próxima: %q", got)
			}
			must(t, next.First().GetByRole("link").Click())

			p.heading(map[bool]string{true: "Planejar: 7º A", false: "7º A"}[s == phone])
			must(t, expectUI.Locator(p.field("Tema")).ToBeFocused())
			sum := p.Locator(".sum")
			p.sees(sum, "Aula de 100 min")
			p.click("button", "Salvar o plano")
			p.sees(p.GetByRole("alert"), "Escreva o tema da aula.")
			must(t, p.field("Tema").Fill("Frações equivalentes"))

			p.click("button", "Adicionar passo")
			must(t, expectUI.Locator(p.field("Passo 1")).ToBeFocused())
			must(t, p.field("O que fazer no passo 1").Fill("Corrigir os exercícios"))
			p.click("button", "Salvar o plano")
			p.sees(p.GetByRole("alert"), "Dê um nome a este passo.")
			must(t, p.field("Passo 1").Fill("Retomada"))
			p.sees(sum, "20 de 100 min Sobram 80 min")
			p.click("button", "Menos tempo: Retomada")
			p.click("button", "Menos tempo: Retomada")
			p.sees(sum, "10 de 100 min Sobram 90 min")
			for _, name := range []string{"Exercícios", "Tiras de papel"} {
				p.click("button", "Adicionar passo")
				must(t, p.Locator(".step-title input:visible").Last().Fill(name))
			}
			for range 11 {
				p.click("button", "Mais tempo: Tiras de papel")
			}
			p.sees(sum, "105 de 100 min Passa 5 min da aula")
			p.click("button", "Menos tempo: Tiras de papel")
			if got, err := sum.InnerText(); err != nil || strings.TrimSpace(got) != "100 de 100 min" {
				t.Errorf("a aula cheia diz %q (%v)", got, err)
			}
			p.click("button", "Subir: Tiras de papel")
			must(t, expectUI.Locator(p.role("button", "Subir: Tiras de papel")).ToBeFocused())
			p.click("button", "Adicionar passo") // vazio: não vai
			must(t, p.field("Levar").Fill("Tiras e tesouras"))
			p.click("button", "Salvar o plano")

			// O plano, com a aula a decorrer.
			p.heading("Frações equivalentes")
			p.sees(p.Locator(".bring"), "Tiras e tesouras")
			if got := texts(t, p.Locator(".steps li")); !slices.Equal(got, []string{
				"7:30 Retomada 10 min Corrigir os exercícios", "7:40 Tiras de papel 70 min", "8:50 Exercícios 20 min",
			}) {
				t.Errorf("roteiro: %q", got)
			}
			must(t, expectUI.Locator(p.role("img", "Roteiro: 10 min de retomada, 70 de tiras de papel e 20 de exercícios")).ToBeVisible())
			must(t, expectUI.Locator(p.Locator("[aria-current=step]")).ToHaveCount(0))
			p.at("2027-06-08 07:52")
			p.open(m.screen("plano?dia=2027-06-08&hora=07:30"))
			p.sees(p.Locator("[aria-current=step]"), "Agora, faltam 58 min")

			// Editar: tira um passo e muda o tema.
			p.click("link", "Editar o plano")
			must(t, p.field("Tema").Fill("Frações iguais"))
			if s == phone { // no celular só um passo está aberto
				must(t, p.Locator(".step-line").First().Click())
			}
			p.click("button", "Tirar: Retomada")
			p.click("button", "Salvar o plano")
			p.heading("Frações iguais")
			if got := m.plans(); len(got) != 1 || len(got[0].Steps) != 2 || got[0].Bring != "Tiras e tesouras" {
				t.Errorf("gravado: %+v", got)
			}

			// Apagar pede confirmação.
			p.click("link", "Editar o plano")
			p.click("button", "Apagar o plano")
			p.click("button", "Apagar mesmo este plano")
			p.atPath(m.screen("aulas"))
			m.wantThemes()
		})
	}
}

// Hoje, a Semana, a chamada e as aulas da turma mostram o plano e o que falta planejar.
func TestScreenPlansAround(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	m.plan("2027-06-08", "07:30", fractions())
	call[obj](m.client, "PUT", m.maths+"/plans/2027-06-10/07:30", obj{"theme": "Comparar frações"}, 200)
	const summary = "10 min de retomada, 40 de tiras de papel e 50 de exercícios"
	for _, s := range []screen{phone, desktop} {
		t.Run(s.name, func(t *testing.T) {
			p := newTab(t, s, m.client)
			p.at("2027-06-08 07:10")
			p.open("/hoje")
			hero := p.role("region", "Próxima aula")
			p.sees(hero, "7:30 às 9:10, Matemática, Colégio Exemplo")
			p.sees(hero, summary)
			planPath := m.screen("plano?dia=2027-06-08&hora=07:30")
			must(t, expectUI.Locator(p.role("link", "Abrir o plano")).ToHaveAttribute("href", planPath))
			must(t, expectUI.Locator(p.role("link", "Fazer a chamada")).ToBeVisible())
			word := map[bool]string{true: "Sem plano", false: "Planejar"}[s == phone]
			if got := texts(t, p.role("region", "O seu dia").GetByRole("listitem")); !slices.Equal(got, []string{
				"7:30 9:10 7º A Frações equivalentes Colégio Exemplo",
				"9:30 11:10 8º B Álgebra Colégio Exemplo " + word,
				"16:30 17:30 Lia Reforço Aula particular " + word,
			}) {
				t.Errorf("o dia: %q", got)
			}
			// Não ter plano não é estar parado.
			must(t, expectUI.Locator(p.Locator("nav .badge")).ToHaveText("3"))
			p.click("link", "Sem plano, planejar: Lia, 16:30")
			p.sees(p.Locator("h1"), "Lia")
			p.sees(p.Locator(".sum"), "Aula de 60 min")

			p.open("/semana")
			if s == phone {
				p.sees(p.Locator(".week-head"), "2 sem plano")
				if got := texts(t, p.Locator(".week-head > div > p")); got[0] != "7 a 11 de junho, 2 sem plano" {
					t.Errorf("semana: %q", got)
				}
				if got := texts(t, p.Locator(".day-list li")); got[2] != "16:30 17:30 Lia Sem plano Reforço Aula particular" {
					t.Errorf("terça: %q", got)
				}
				p.click("button", "Quinta, 10 de junho")
				must(t, p.Locator(".day-list li").GetByRole("link").Click())
			} else {
				p.sees(p.Locator(".week-head"), "5 aulas, 1 sem chamada, 2 sem plano")
				if got := labels(t, p.Locator(".week-grid a")); got[2] != "8º B, 9:30 às 11:10, Álgebra, Colégio Exemplo, Sem plano" {
					t.Errorf("grelha: %q", got)
				}
				p.click("link", "7º A, 7:30 às 9:10, Comparar frações, Colégio Exemplo")
			}
			p.heading("Comparar frações") // uma aula futura abre o plano
			p.sees(p.Locator("main"), "Sem roteiro.")
			must(t, expectUI.Locator(p.role("link", "Abrir a aula")).ToBeVisible())

			p.open(m.tuesday()) // a chamada mostra o tema e leva ao plano
			p.sees(p.Locator(".lesson"), "Matemática: Frações equivalentes")
			p.click("link", "Abrir o plano")
			p.heading("Frações equivalentes")
			p.click("link", "Fazer a chamada")
			must(t, expectUI.Locator(p.Locator(".students")).ToBeVisible())

			p.open(m.screen("aulas"))
			p.heading("Próximas aulas")
			next := p.role("region", "Próximas aulas")
			got := texts(t, next.GetByRole("listitem"))
			if len(got) < 4 || got[0] != "Hoje, 08/06 7:30 às 9:10 Frações equivalentes "+summary+" Abrir" ||
				got[1] != "Quinta, 10/06 7:30 às 9:10 Comparar frações Abrir" || got[2] != "Terça, 15/06 7:30 às 9:10 Sem plano Planejar" {
				t.Errorf("próximas: %q", got)
			}
			p.sees(next.Locator("header"), "6 sem plano")
			p.click("button", "Ver mais semanas")
			must(t, expectUI.Locator(next.GetByRole("listitem")).ToHaveCount(16))
			if got := texts(t, p.role("region", "Já dadas").GetByRole("listitem")); !slices.Equal(got, []string{
				"Quinta, 27/05 7:30 Matemática Não ficou escrito o que foi dado Ver", "Terça, 25/05 7:30 Matemática Não ficou escrito o que foi dado Ver",
			}) {
				t.Errorf("dadas: %q", got)
			}
			must(t, expectUI.Locator(p.Locator("nav[aria-label=Turma] a[aria-current=page]")).ToHaveText("Aulas"))
		})
	}
}

// Usar o plano noutras aulas, também de outra escola e mais curtas.
func TestScreenCopyPlan(t *testing.T) {
	t.Parallel()
	for _, s := range []screen{phone, desktop} {
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			m := newMarina(t)
			m.plan("2027-06-08", "07:30", fractions())
			call[obj](m.client, "PUT", m.maths+"/plans/2027-06-10/07:30", obj{"theme": "Comparar frações"}, 200)
			p := newTab(t, s, m.client)
			p.allowErrors = true // o 412 fica na consola
			p.at("2027-06-08 07:10")
			p.open(m.screen("plano?dia=2027-06-08&hora=07:30"))
			p.click("button", "Usar em outra aula")
			d := p.Locator("dialog[open]")
			p.sees(d, "Cada aula fica com a sua cópia. Mudar uma não muda as outras.")
			pick := func(text string) pw.Locator {
				return d.Locator(".targets button").Filter(pw.LocatorFilterOptions{HasText: text})
			}
			must(t, expectUI.Locator(p.role("button", "Escolha uma aula")).ToBeDisabled())
			must(t, expectUI.Locator(pick("Já tem plano: Comparar frações")).ToBeDisabled())
			p.sees(pick("Terça, 15/06, 7:30"), "100 min, sem plano")
			must(t, pick("Terça, 15/06, 7:30").Click())
			must(t, pick("Hoje, 08/06, 16:30").Click())
			p.sees(d, "A aula de terça tem 60 min e o plano, 100. Depois de copiar, ajuste os tempos.")
			must(t, pick("Quinta, 17/06, 7:30").Click())

			// Entretanto, noutro aparelho, uma delas ganhou um plano: as outras vão na mesma.
			m.plan("2027-06-15", "07:30", obj{"theme": "Outro"})
			p.click("button", "Copiar para 3 aulas")
			p.sees(d.GetByRole("alert"), "7º A, Terça, 15/06, 7:30, já tem outro plano.")
			must(t, pick("Terça, 15/06, 7:30").Click())
			p.click("button", "Copiar para 2 aulas")
			p.closed()
			p.sees(p.GetByRole("status"), "Copiado para 2 aulas.")
			m.wantThemes("2027-06-08 07:30 Frações equivalentes", "2027-06-10 07:30 Comparar frações", "2027-06-15 07:30 Outro", "2027-06-17 07:30 Frações equivalentes")

			// A cópia é outra: mudar uma não muda a outra.
			p.open(m.screen("plano?dia=2027-06-17&hora=07:30&editar"))
			must(t, p.field("Tema").Fill("Só esta"))
			p.click("button", "Salvar o plano")
			p.heading("Só esta")
			if got := m.plans(); got[0].Theme != "Frações equivalentes" || len(got[0].Steps) != 3 {
				t.Errorf("o original mudou: %+v", got[0])
			}
		})
	}
}

// Outro aparelho mudou o plano enquanto este escrevia.
func TestScreenPlanConflict(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	rev := m.plan("2027-06-08", "07:30", fractions())
	p := newTab(t, phone, m.client)
	p.allowErrors = true // o 412 fica na consola
	p.at("2027-06-08 07:10")
	p.open(m.screen("plano?dia=2027-06-08&hora=07:30&editar"))
	must(t, p.field("Tema").Fill("Daqui"))
	m.plan("2027-06-08", "07:30", with(with(fractions(), "theme", "Do outro"), "base", rev))
	p.click("button", "Salvar o plano")
	p.sees(p.GetByRole("alert"), "Este plano mudou em outro aparelho.")
	m.wantThemes("2027-06-08 07:30 Do outro") // não se apaga sem avisar
	must(t, expectUI.Locator(p.field("Tema")).ToHaveValue("Daqui"))
	p.click("button", "Salvar o plano")
	p.heading("Daqui")
	m.wantThemes("2027-06-08 07:30 Daqui")
}

// Depois da chamada, o tema do plano fica a um toque de ser o que foi dado.
func TestScreenPlanTaught(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	m.plan("2027-06-08", "07:30", fractions())
	p := newTab(t, phone, m.client)
	p.at("2027-06-08 08:00")
	p.open(m.tuesday())
	p.click("button", "Todo mundo veio")
	use := p.role("button", "Usar o tema do plano: Frações equivalentes")
	must(t, use.Click())
	p.hidden(use)
	p.sees(p.Locator(".content"), "Salvo")
	if l, _ := m.lessonOn("2027-06-08"); l == nil || l.ContentTaught == nil || *l.ContentTaught != "Frações equivalentes" {
		t.Errorf("aula: %+v", l)
	}
	p.at("2027-06-08 12:00")
	p.open(m.screen("aulas"))
	p.sees(p.role("region", "Já dadas").GetByRole("listitem").First(), "Frações equivalentes")
}

// A coordenação abre o plano e não o pode mudar.
func TestScreenPlanReadOnly(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	m.plan("2027-06-08", "07:30", fractions())
	p := newTab(t, desktop, m.admin)
	p.at("2027-06-08 07:10")
	p.open(m.screen("aulas"))
	p.sees(p.role("region", "Próximas aulas").GetByRole("listitem").Nth(1), "Sem plano")
	must(t, expectUI.Locator(p.GetByText("Planejar")).ToHaveCount(0))
	must(t, p.role("region", "Próximas aulas").GetByRole("link").Click())
	p.heading("Frações equivalentes")
	for _, l := range []pw.Locator{p.role("link", "Editar o plano"), p.role("button", "Usar em outra aula"), p.role("link", "Fazer a chamada")} {
		must(t, expectUI.Locator(l).ToHaveCount(0))
	}
	p.open(m.screen("plano?dia=2027-06-08&hora=07:30&editar"))
	p.heading("Frações equivalentes") // o endereço de editar não abre o formulário
	p.open(m.screen("plano?dia=2027-06-10&hora=07:30"))
	p.sees(p.Locator("main"), "Esta aula ainda não tem plano.")
}

// Sem internet o plano lê-se; mudá-lo avisa, e o que se escreveu não se perde.
func TestOfflinePlan(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	m.plan("2027-06-08", "07:30", fractions())
	p := prepared(t, phone, m.client, "2027-06-07 20:00")
	p.network(false)
	p.at("2027-06-08 07:35")
	p.open("/hoje")
	p.click("link", "Abrir o plano")
	p.heading("Frações equivalentes")
	p.sees(p.Locator("[aria-current=step]"), "Agora, faltam 5 min")
	p.click("link", "Editar o plano")
	p.sees(p.GetByRole("alert"), "Sem internet.")
	must(t, p.field("Tema").Fill("Mudado"))
	p.click("button", "Salvar o plano")
	p.sees(p.GetByRole("alert"), "Sem conexão")
	must(t, expectUI.Locator(p.field("Tema")).ToHaveValue("Mudado"))
	p.network(true)
	p.click("button", "Salvar o plano")
	p.heading("Mudado")
	m.wantThemes("2027-06-08 07:30 Mudado")
}
