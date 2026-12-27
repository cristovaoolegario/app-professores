//go:build e2e

package e2e

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	pw "github.com/mxschmitt/playwright-go"
)

// Quatro bimestres de 2026 e uma turma de quatro: o 1.º com média, o 2.º com
// trabalho (peso 2) e prova (peso 3), por lançar para a Beatriz.
type gradebook struct {
	*client
	admin              *client
	space, course      string // caminhos na API
	screen             string
	work, exam         string
	class              string
	terms, studentsIDs []string
}

func newGradebook(t *testing.T) gradebook {
	t.Helper()
	admin, ws := createSchool(t, "Colégio Exemplo")
	c := invite(t, admin, ws, newEmail(), "teacher")
	g := gradebook{client: c, admin: admin, space: ws}
	g.class = id(call[obj](admin, "POST", ws+"/classes", obj{"school_year": 2026, "name": "7º A"}, 201))
	for _, s := range call[[]obj](admin, "POST", ws+"/classes/"+g.class+"/students",
		obj{"names": []string{"Alice Moreira", "Beatriz Nunes", "Caio Ferraz", "Davi Rocha"}}, 201) {
		g.studentsIDs = append(g.studentsIDs, id(s))
	}
	courseID := id(call[obj](admin, "POST", ws+"/courses",
		obj{"class_id": g.class, "teacher_id": c.me().ID, "subject": "Matemática"}, 201))
	g.course = ws + "/courses/" + courseID
	g.screen = "/espacos/" + strings.TrimPrefix(ws, "/api/workspaces/") + "/materias/" + courseID + "/notas"
	for i, dates := range [][2]string{{"2026-02-02", "2026-04-17"}, {"2026-04-20", "2026-07-03"},
		{"2026-07-27", "2026-09-25"}, {"2026-09-28", "2026-12-11"}} {
		g.terms = append(g.terms, id(call[obj](admin, "POST", ws+"/terms",
			obj{"school_year": 2026, "number": i + 1, "starts_on": dates[0], "ends_on": dates[1]}, 201)))
	}
	first := g.assessment(obj{"term_id": g.terms[0], "title": "Prova 1", "held_on": "2026-04-01"})
	g.work = g.assessment(obj{"term_id": g.terms[1], "title": "Trabalho", "held_on": "2026-05-15", "weight": 2})
	g.exam = g.assessment(obj{"term_id": g.terms[1], "title": "Prova bimestral", "held_on": "2026-06-02", "weight": 3})
	for i, values := range [][3]int{{780, 800, 750}, {700, 750, -1}, {520, 500, 550}, {610, 600, 600}} {
		for a, assessment := range []string{first, g.work, g.exam} {
			if values[a] >= 0 {
				g.score(assessment, i, values[a])
			}
		}
	}
	return g
}

func (g gradebook) assessment(in obj) string {
	g.t.Helper()
	return id(call[obj](g.client, "POST", g.course+"/assessments", in, 201))
}

func (g gradebook) score(assessment string, student, value int) {
	g.t.Helper()
	call[obj](g.client, "PUT", g.space+"/assessments/"+assessment+"/scores/"+g.studentsIDs[student], obj{"value": value}, 200)
}

// saved devolve a nota no servidor, ou -1 se estiver por lançar.
func (g gradebook) saved(assessment string, student int) int {
	g.t.Helper()
	for _, s := range call[[]obj](g.client, "GET", g.course+"/scores", nil, 200) {
		if s["assessment_id"] == assessment && s["student_id"] == g.studentsIDs[student] {
			return int(s["value"].(float64))
		}
	}
	return -1
}

func (p *tab) field(name string) pw.Locator {
	return p.GetByLabel(name, pw.PageGetByLabelOptions{Exact: pw.Bool(true)})
}

func (p *tab) student(name string) pw.Locator {
	return p.Locator("tbody tr").Filter(pw.LocatorFilterOptions{HasText: name})
}

func (p *tab) value(l pw.Locator, want string) {
	p.t.Helper()
	if err := expectUI.Locator(l).ToHaveValue(want); err != nil {
		p.t.Error(err)
	}
}

// As notas lançadas e a previsão do ano, pela API.
func TestScoresAndForecast(t *testing.T) {
	t.Parallel()
	g := newGradebook(t)
	if n := len(call[[]obj](g.client, "GET", g.course+"/scores", nil, 200)); n != 11 {
		t.Errorf("notas: %d", n)
	}
	call[[]obj](g.admin, "GET", g.course+"/scores", nil, 200) // a coordenação lê
	call[obj](signIn(t, newEmail()), "GET", g.course+"/scores", nil, 404)
	colleague := invite(t, g.admin, g.space, newEmail(), "teacher")
	call[obj](colleague, "GET", g.course+"/scores", nil, 404)

	type forecast struct {
		Average           *int
		Remaining, Needed int
		Reachable, Passed bool
	}
	got := []string{}
	for _, s := range call[[]struct{ Forecast forecast }](g.client, "GET", g.course+"/summary", nil, 200) {
		f := s.Forecast
		got = append(got, fmt.Sprint(*f.Average, f.Remaining, f.Needed, f.Reachable, f.Passed))
	}
	// Alice 7,8 e 7,7; Beatriz 7,0 e 7,5; Caio 5,2 e 5,3; Davi 6,1 e 6,0.
	want := []string{"780 2 430 true false", "730 2 480 true false", "530 2 680 true false", "610 2 600 true false"}
	if !slices.Equal(got, want) {
		t.Errorf("previsão: %q", got)
	}
}

// O fluxo no celular: lançar, corrigir, apagar e ver quanto falta.
func TestScreenScoresPhone(t *testing.T) {
	t.Parallel()
	g := newGradebook(t)
	p := newTab(t, phone, g.client)
	p.at("2026-06-09 10:00")
	p.open(g.screen)
	p.heading("Notas: 7º A")
	must(t, expectUI.Locator(p.role("button", "2º bimestre")).ToHaveAttribute("aria-pressed", "true"))
	// Abre na avaliação onde falta uma nota, e no aluno a quem ela falta.
	must(t, expectUI.Locator(p.Locator(".assessments [aria-pressed=true]")).ToContainText("Prova bimestral"))
	p.sees(p.Locator("thead"), "Falta 1 nota")
	p.sees(p.Locator("footer"), "Beatriz Nunes")
	p.sees(p.Locator("footer"), "1º bimestre 7,0, agora 7,5 (parcial). Precisa de 4,8 em cada um dos 2 bimestres que faltam para fechar com 6,0.")
	p.sees(p.Locator("footer"), "1 aluno abaixo de 6,0")

	exam := p.field("Prova bimestral, Beatriz Nunes")
	must(t, exam.Fill("8,5"))
	must(t, exam.Press("Enter")) // grava e passa ao seguinte
	must(t, expectUI.Locator(p.field("Prova bimestral, Caio Ferraz")).ToBeFocused())
	p.sees(p.Locator("thead"), "Tudo lançado")
	p.sees(p.student("Beatriz Nunes"), "8,1") // (7,5×2 + 8,5×3) / 5
	p.sees(p.Locator(".save-status"), "Salvo.")
	p.sees(p.Locator("footer"), "Caio Ferraz")
	if v := g.saved(g.exam, 1); v != 850 {
		t.Errorf("nota da Beatriz: %d", v)
	}

	// Fora da escala não grava, e diz porquê.
	caio := p.field("Prova bimestral, Caio Ferraz")
	must(t, caio.Fill("75"))
	p.sees(p.Locator("footer"), "Use uma nota de 0 a 10, como 7,5.")
	must(t, caio.Blur())
	must(t, expectUI.Locator(caio).ToHaveAttribute("aria-invalid", "true"))
	if v := g.saved(g.exam, 2); v != 550 {
		t.Errorf("nota do Caio: %d", v)
	}
	must(t, caio.Fill("7.5")) // o ponto também serve
	must(t, caio.Blur())
	p.value(caio, "7,5")
	p.sees(p.student("Caio Ferraz"), "6,5")

	// Zero é uma nota; vazio é por lançar.
	davi := p.field("Prova bimestral, Davi Rocha")
	must(t, davi.Fill("0"))
	must(t, davi.Blur())
	p.sees(p.student("Davi Rocha"), "2,4")
	p.sees(p.Locator("thead"), "Tudo lançado")
	must(t, davi.Fill(""))
	must(t, davi.Blur())
	p.sees(p.student("Davi Rocha"), "6,0parcial")
	p.sees(p.Locator("thead"), "Falta 1 nota")
	if v := g.saved(g.exam, 3); v != -1 {
		t.Errorf("nota apagada: %d", v)
	}

	// A última nota não se perde ao sair logo a seguir.
	must(t, davi.Fill("9"))
	p.click("link", "Voltar para Hoje")
	p.atPath("/hoje")
	// O pedido segue com a página já a mudar: pode chegar depois da leitura seguinte.
	for i := 0; i < 50 && g.saved(g.exam, 3) != 900; i++ {
		time.Sleep(100 * time.Millisecond)
	}
	if v := g.saved(g.exam, 3); v != 900 {
		t.Fatalf("a última nota perdeu-se: %d", v)
	}
	p.open(g.screen + "?avaliacao=" + g.work)
	must(t, expectUI.Locator(p.Locator(".assessments [aria-pressed=true]")).ToContainText("Trabalho"))
	must(t, p.Locator(".assessments button", pw.PageLocatorOptions{HasText: "Prova bimestral"}).Click())
	p.value(davi, "9")

	p.click("button", "Ano")
	p.sees(p.student("Caio Ferraz"), "Precisa de 6,2 por bimestre")
	_, err := p.Reload() // o período fica no endereço
	must(t, err)
	must(t, expectUI.Locator(p.role("button", "Ano")).ToHaveAttribute("aria-pressed", "true"))
}

// No computador: a tabela inteira, o teclado e o ano.
func TestScreenScoresDesktop(t *testing.T) {
	t.Parallel()
	g := newGradebook(t)
	p := newTab(t, desktop, g.client)
	p.at("2026-06-09 10:00")
	p.open(g.screen)
	p.heading("7º A")
	p.sees(p.Locator(".bar"), "Falta 1 nota")
	if got, want := texts(t, p.GetByRole("columnheader")), []string{"Nº", "Aluno", "Trabalho 15/05, peso 2",
		"Prova bimestral 02/06, peso 3", "Média do bimestre", "Média do ano até agora", "Situação"}; !slices.Equal(got, want) {
		t.Errorf("colunas: %q", got)
	}
	if got, want := texts(t, p.Locator("tbody tr")), []string{
		"1 Alice Moreira 7,7 7,8 Precisa de 4,3 por bimestre", "2 Beatriz Nunes 7,5 parcial 7,3 Precisa de 4,8 por bimestre",
		"3 Caio Ferraz 5,3 5,3 Precisa de 6,8 por bimestre", "4 Davi Rocha 6,0 6,1 Precisa de 6,0 por bimestre",
	}; !slices.Equal(got, want) {
		t.Errorf("linhas: %q", got)
	}
	p.sees(p.Locator("tfoot"), "Média da turma")
	p.sees(p.Locator("tfoot"), "6,6")
	p.sees(p.Locator("tfoot"), "1 aluno abaixo de 6,0")

	p.click("button", "Digitar uma por uma")
	must(t, expectUI.Locator(p.field("Prova bimestral, Beatriz Nunes")).ToBeFocused())
	must(t, p.Keyboard().Type("6"))
	must(t, p.Keyboard().Press("ArrowUp"))
	must(t, expectUI.Locator(p.field("Prova bimestral, Alice Moreira")).ToBeFocused())
	must(t, p.Keyboard().Press("Shift+Tab"))
	must(t, expectUI.Locator(p.field("Trabalho, Alice Moreira")).ToBeFocused())
	p.sees(p.Locator(".bar"), "Tudo lançado")
	p.sees(p.student("Beatriz Nunes"), "6,6")

	p.click("button", "1º bimestre")
	p.sees(p.Locator("thead"), "Prova 1")
	p.click("button", "3º bimestre")
	p.sees(p.Locator(".hint"), "Ainda não há avaliações neste bimestre.")
	p.click("button", "Ano")
	p.sees(p.student("Caio Ferraz"), "5,2")
	if got := texts(t, p.student("Caio Ferraz").Locator("td")); !slices.Equal(got, []string{"3", "5,2", "5,3", "–", "–", "5,3", "Precisa de 6,8 por bimestre"}) {
		t.Errorf("ano do Caio: %q", got)
	}
}

func TestScreenAssessmentForm(t *testing.T) {
	t.Parallel()
	g := newGradebook(t)
	p := newTab(t, desktop, g.client)
	p.allowErrors = true // o Chromium regista a resposta 422
	p.at("2026-06-09 10:00")
	p.open(g.screen)
	p.click("button", "Nova avaliação")
	dialog := p.GetByRole("dialog")
	p.sees(dialog, "Nova avaliação do 2º bimestre")
	p.value(p.field("Data"), "2026-06-09")
	must(t, p.field("Nome").Fill("Simulado"))
	must(t, p.field("Vale até").Fill("zero"))
	p.click("button", "Criar")
	p.sees(dialog.GetByRole("alert"), "use um número maior que zero")
	must(t, p.field("Vale até").Fill("20"))
	p.click("button", "Criar")
	must(t, expectUI.Locator(dialog).ToHaveCount(0))
	p.sees(p.Locator("thead"), "09/06, peso 1, vale 20")
	p.sees(p.Locator(".bar"), "Faltam 5 notas")
	score := p.field("Simulado, Alice Moreira")
	must(t, score.Fill("15"))
	must(t, score.Blur())
	p.sees(p.student("Alice Moreira"), "7,7")
	p.sees(p.Locator(".save-status"), "Salvo.")

	// Já com notas: não deixa apagar, nem baixar o máximo além delas; o resto corrige-se.
	p.click("button", "Editar Simulado")
	must(t, expectUI.Locator(p.role("button", "Apagar avaliação")).ToHaveCount(0))
	must(t, p.field("Vale até").Fill("10"))
	p.click("button", "Salvar")
	p.sees(dialog.GetByRole("alert"), "Já há notas lançadas acima desse valor.")
	must(t, p.field("Vale até").Fill("30"))
	must(t, p.field("Nome").Fill("Simulado geral"))
	p.click("button", "Salvar")
	p.sees(p.Locator("thead"), "09/06, peso 1, vale 30")
	p.sees(p.student("Alice Moreira"), "7,3") // (8×2 + 7,5×3 + 5×1) / 6 = 7,25

	// A recuperação não tem peso, não conta como nota em falta e só pode haver uma.
	p.click("button", "Nova avaliação")
	must(t, p.field("Nome").Fill("Recuperação"))
	must(t, p.field("É a recuperação do bimestre").Check())
	p.hidden(p.field("Peso"))
	p.click("button", "Criar")
	p.sees(p.Locator("thead"), "09/06, recuperação")
	p.sees(p.Locator(".bar"), "Faltam 4 notas")
	p.click("button", "Nova avaliação")
	must(t, expectUI.Locator(p.field("É a recuperação do bimestre")).ToHaveCount(0))
	p.click("button", "Fechar")
	p.click("button", "Editar Recuperação")
	p.click("button", "Apagar avaliação")
	must(t, expectUI.Locator(p.role("button", "Editar Recuperação")).ToHaveCount(0))
	if n := len(call[[]obj](g.client, "GET", g.course+"/assessments", nil, 200)); n != 4 {
		t.Errorf("avaliações: %d", n)
	}
}

// Copiar para o sistema da escola: a ordem e as linhas têm de bater certo.
func TestScreenCopyScores(t *testing.T) {
	t.Parallel()
	g := newGradebook(t)
	call[obj](g.admin, "PATCH", g.space+"/classes/"+g.class+"/students/"+g.studentsIDs[2], obj{"left_on": "2026-06-01"}, 200)
	p := newTab(t, desktop, g.client)
	must(t, p.Context().GrantPermissions([]string{"clipboard-read", "clipboard-write"}))
	p.at("2026-06-09 10:00")
	p.open(g.screen)
	p.sees(p.student("Caio Ferraz"), "Saiu da turma")
	must(t, expectUI.Locator(p.student("Caio Ferraz").Locator("input")).ToHaveCount(0))
	p.sees(p.Locator("tfoot"), "Ninguém abaixo de 6,0")

	p.click("button", "Copiar notas")
	text := p.field("Notas para copiar")
	p.value(text, "7,7\n7,5\n\n6,0")
	p.click("button", "Copiar")
	must(t, expectUI.Locator(p.role("button", "Copiado")).ToBeVisible())
	got, err := p.Evaluate("navigator.clipboard.readText()")
	must(t, err)
	if strings.ReplaceAll(got.(string), "\r", "") != "7,7\n7,5\n\n6,0" {
		t.Errorf("copiado: %q", got)
	}
	choose := func(label, option string) {
		t.Helper()
		_, err := p.field(label).SelectOption(pw.SelectOptionValues{Labels: &[]string{option}})
		must(t, err)
	}
	choose("O que copiar", "Prova bimestral")
	choose("Como", "Nome e nota")
	p.value(text, "Alice Moreira\t7,5\nBeatriz Nunes\t\nCaio Ferraz\t\nDavi Rocha\t6,0")
}

// Sem rede: avisa, guarda o que foi digitado e envia quando se pede.
func TestScreenScoresRetry(t *testing.T) {
	t.Parallel()
	g := newGradebook(t)
	p := newTab(t, phone, g.client)
	p.allowErrors = true
	p.at("2026-06-09 10:00")
	p.open(g.screen)
	must(t, p.Route("**/scores/*", func(r pw.Route) { _ = r.Abort() }))
	for name, value := range map[string]string{"Beatriz Nunes": "8", "Davi Rocha": "7"} {
		f := p.field("Prova bimestral, " + name)
		must(t, f.Fill(value))
		must(t, f.Blur())
	}
	p.sees(p.GetByRole("alert"), "2 notas por salvar. Verifique a internet.")
	asked := make(chan string, 1)
	p.OnDialog(func(d pw.Dialog) {
		asked <- d.Type()
		_ = d.Dismiss()
	})
	p.click("link", "Voltar para Hoje") // pede confirmação; ao recusar, fica
	select {
	case <-asked:
	default:
		t.Error("saiu sem avisar das notas por salvar")
	}
	must(t, p.Unroute("**/scores/*"))
	p.click("button", "Tentar de novo")
	p.sees(p.Locator(".save-status"), "Salvo.")
	p.hidden(p.role("button", "Tentar de novo"))
	if a, b := g.saved(g.exam, 1), g.saved(g.exam, 3); a != 800 || b != 700 {
		t.Errorf("notas: %d e %d", a, b)
	}
}

// A coordenação lê; e sem bimestres a tela explica o que falta.
func TestScreenScoresReadOnly(t *testing.T) {
	t.Parallel()
	g := newGradebook(t)
	p := newTab(t, desktop, g.admin)
	p.at("2026-06-09 10:00")
	p.open(g.screen)
	p.sees(p.Locator(".tip"), "Só quem dá a matéria lança notas.")
	must(t, expectUI.Locator(p.field("Trabalho, Alice Moreira")).ToBeDisabled())
	for _, name := range []string{"Nova avaliação", "Editar Trabalho", "Digitar uma por uma"} {
		must(t, expectUI.Locator(p.role("button", name)).ToHaveCount(0))
	}
	must(t, expectUI.Locator(p.role("button", "Copiar notas")).ToBeVisible())

	m := newMarina(t)
	lia := call[[]obj](m.client, "GET", m.personal+"/courses", nil, 200)[0]
	q := newTab(t, phone, m.client)
	q.at("2027-06-08 10:00")
	q.open("/espacos/" + strings.TrimPrefix(m.personal, "/api/workspaces/") + "/materias/" + id(lia) + "/notas")
	q.sees(q.Locator(".hint"), "Ainda não há bimestres nem trimestres em 2027.")

	// De Hoje, "Lançar" abre a avaliação certa.
	q.open("/hoje")
	must(t, q.Locator(`a[href*="/notas?avaliacao="]`).Click())
	q.heading("Notas: 7º A")
	q.sees(q.Locator("thead"), "Faltam 2 notas")
}
