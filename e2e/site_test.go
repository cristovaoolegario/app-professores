//go:build e2e

package e2e

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	pw "github.com/mxschmitt/playwright-go"

	"app-professores/internal/rules"
	"app-professores/site"
)

// siteURL serve o site numa subpasta, como o GitHub Pages.
func siteURL(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	must(t, site.Build(dir))
	s := httptest.NewServer(http.StripPrefix("/app-professores/", http.FileServer(http.Dir(dir))))
	t.Cleanup(s.Close)
	return s.URL + "/app-professores/"
}

func (p *tab) step(n string) {
	p.t.Helper()
	p.sees(p.Locator(".tour header"), n)
}

// O passeio do princípio ao fim, a fazer o que ele pede em cada tela.
func TestDemoTour(t *testing.T) {
	t.Parallel()
	for _, s := range []screen{phone, desktop} {
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			u := siteURL(t)
			p := newTab(t, s, nil)
			var mu sync.Mutex
			var away []string // a demonstração não fala com mais ninguém
			p.OnRequest(func(r pw.Request) {
				if !strings.HasPrefix(r.URL(), u) {
					mu.Lock()
					defer mu.Unlock()
					away = append(away, r.URL())
				}
			})
			p.open(u)
			p.heading("Todas as suas turmas num diário só")
			must(t, p.Locator(".opening").GetByRole("link", pw.LocatorGetByRoleOptions{Name: "Fazer o passeio guiado"}).Click())

			p.step("1 de 7")
			p.sees(p.Locator(".hero"), "7º A")
			p.sees(p.Locator(".hero"), "Em 15 minutos")
			p.click("button", "Ir para a chamada")

			p.step("2 de 7")
			p.click("button", "Bento Sampaio, presente")
			p.sees(p.Locator(".tour"), "Marcada.")
			p.click("button", "Continuar")
			p.step("3 de 7")
			p.click("button", "Terminar: 1 falta")
			p.sees(p.Locator(".tour"), "Feita.")
			p.click("button", "Continuar")

			p.step("4 de 7")
			mark := p.field("Prova bimestral, Davi Rocha")
			must(t, mark.Fill("7,5"))
			must(t, mark.Press("Enter"))
			p.sees(p.Locator(".tour"), "Salva.")
			p.click("button", "Continuar")

			p.step("5 de 7")
			p.click("button", "Continuar")
			p.step("6 de 7")
			p.click("button", "Continuar")
			p.step("7 de 7")
			p.click("button", "Marcar como pago: Lia P., Matemática, abril")
			p.sees(p.Locator(".tour"), "Abril está pago.")
			p.click("button", "Continuar")
			p.step("Fim do passeio")
			p.click("button", "Explorar")

			// O que se fez no passeio ficou, e a faixa volta a abri-lo.
			p.sees(p.Locator(".hero"), "Rever a chamada")
			p.sees(p.Locator("main"), "Falta 1 nota")
			must(t, expectUI.Locator(p.Locator(".tour")).ToBeHidden())
			p.click("button", "Passeio guiado")
			p.step("1 de 7")
			p.click("button", "Sair do passeio")
			must(t, expectUI.Locator(p.Locator(".tour")).ToBeHidden())
			p.click("link", "Sair")
			p.heading("Todas as suas turmas num diário só")
			must(t, p.Locator(".opening").GetByRole("link", pw.LocatorGetByRoleOptions{Name: "Fazer o passeio guiado"}).Click())
			p.step("1 de 7") // o botão recomeça-o, mesmo depois de sair dele
			mu.Lock()
			defer mu.Unlock()
			if len(away) > 0 {
				t.Errorf("pedidos para fora: %v", away)
			}
		})
	}
}

// Fora do passeio: voltar atrás, criar uma turma, mudar regras e o que está desligado.
func TestDemoFree(t *testing.T) {
	t.Parallel()
	u := siteURL(t)
	p := newTab(t, desktop, nil)
	p.open(u + "demo/?livre")
	p.sees(p.Locator("h1"), "Bom dia, Marina")
	must(t, expectUI.Locator(p.Locator(".tour")).ToBeHidden())
	p.sees(p.Locator("main"), "1 aluno perto do limite de faltas")
	p.sees(p.Locator("main"), "Chamada de ontem")

	must(t, p.Locator("nav").First().GetByRole("link", pw.LocatorGetByRoleOptions{Name: "Turmas"}).Click())
	p.sees(p.Locator("h1"), "Turmas")
	p.click("button", "Adicionar turma ou aluno particular")
	d := p.Locator("dialog[open]")
	p.choose("Onde", "Escola do Bairro")
	p.fill("Nome da turma ou do aluno", "9º D")
	p.fill("Matéria", "Física")
	p.fill("Alunos, um por linha", "1. Ana Teste\n2. Beto Teste")
	must(t, d.Locator("button.primary").Click())
	p.sees(p.Locator("main"), "Beto Teste")
	_, err := p.GoBack()
	must(t, err)
	p.sees(p.Locator("h1"), "Turmas") // a página anterior também dizia 9º D
	p.sees(p.Locator("main"), "9º D")
	_, err = p.Reload()
	must(t, err)
	p.sees(p.Locator("main"), "9º D") // fica até fechar o separador

	must(t, p.Locator("nav").First().GetByRole("link", pw.LocatorGetByRoleOptions{Name: "Ajustes"}).Click())
	p.click("button", "Mudar regras: Escola do Bairro")
	p.fill("Média para passar", "7")
	p.click("button", "Salvar regras")
	p.sees(p.Locator("main"), "Média 7,")
	p.click("link", "Baixar os dados")
	p.sees(p.Locator(".demo-notice"), "Isto só funciona no app verdadeiro.")
	p.click("button", "Excluir a conta")
	p.fill("Escreva o seu e-mail para confirmar", "marina@exemplo.com")
	p.click("button", "Excluir para sempre")
	p.sees(d, "Isto está desligado na demonstração.")
	must(t, d.GetByRole("button", pw.LocatorGetByRoleOptions{Name: "Fechar"}).Click())
	must(t, p.Locator("main").GetByRole("button", pw.LocatorGetByRoleOptions{Name: "Sair", Exact: pw.Bool(true)}).Click())
	p.heading("Todas as suas turmas num diário só")
}

// Todas as telas abrem sem erros, e nada passa da largura.
func TestDemoFits(t *testing.T) {
	t.Parallel()
	u := siteURL(t)
	class := "/espacos/colegio/materias/7a-matematica/"
	for _, width := range []int{320, 390, 768, 1024, 1440} {
		p := newTab(t, screen{"", width, 800}, nil)
		fits := func(what string) {
			over, err := p.Evaluate("document.documentElement.scrollWidth - document.documentElement.clientWidth")
			must(t, err)
			if over != 0 {
				t.Errorf("%s a %d px: sobram %v px", what, width, over)
			}
		}
		p.open(u)
		p.heading("Todas as suas turmas num diário só")
		live := p.Locator(".opening .shot:visible iframe").First().ContentFrame()
		must(t, expectUI.Locator(live.Locator(".hero")).ToContainText("7º A"))
		must(t, expectUI.Locator(live.Locator(".demo-bar")).ToHaveCount(0))
		fits("apresentação")
		for i, path := range []string{"/hoje", "/semana", "/turmas", "/turmas?arquivadas", "/cobranca", "/ajustes", "/espacos/colegio/equipe",
			class + "chamada", class + "notas", class + "notas?periodo=ano", class + "alunos", class + "alunos/7a-3", class + "aulas",
			class + "plano?dia=2027-06-08&hora=10:20", class + "plano?dia=2027-06-08&hora=10:20&editar", class + "plano?dia=2027-06-15&hora=10:20",
			class + "provas", class + "provas/prova-1",
			class + "pareceres", class + "pareceres/7a-3", class + "pareceres/7a-1"} {
			p.open(u + "demo/?livre=" + strconv.Itoa(i) + "#" + path) // outra query: abre a página de novo
			must(t, expectUI.Locator(p.Locator("main h1:visible").First()).ToBeVisible())
			fits(path)
			if path == class+"notas" { // o nome não encolhe até uma letra por linha
				name, err := p.Locator("tbody th").First().BoundingBox()
				must(t, err)
				if name.Width < 100 {
					t.Errorf("notas a %d px: a coluna do nome tem %.0f px", width, name.Width)
				}
			}
		}
	}
}

// No celular, em pé e deitado, o rodapé fixo não tapa quem tem o foco do
// teclado, e deitado deixa a maior parte da tela para a lista.
func TestDemoFooterKeepsFocus(t *testing.T) {
	t.Parallel()
	u := siteURL(t)
	class := "/espacos/colegio/materias/"
	for _, s := range []screen{{"em pé", 360, 640}, {"deitado", 740, 360}} {
		p := newTab(t, s, nil)
		for i, path := range []string{
			class + "7a-matematica/chamada?dia=2027-06-08&hora=10:20", // por fazer
			class + "8b-matematica/chamada?dia=2027-06-08&hora=07:30", // feita
			class + "8b-matematica/notas",
			class + "7a-matematica/alunos/7a-3",
			class + "7a-matematica/pareceres/7a-3",
		} {
			p.open(u + "demo/?livre=" + strconv.Itoa(i) + "#" + path)
			must(t, expectUI.Locator(p.Locator("main footer")).ToBeVisible())
			result, err := p.Evaluate(`() => {
				const footer = document.querySelector("main footer");
				const fixed = getComputedStyle(footer).position === "sticky";
				const fields = [...document.querySelectorAll(".student, td.score input, .notes .link, .known button, .known summary")].filter((f) => f.checkVisibility());
				const covered = fields.filter((f) => {
					f.focus();
					return f.getBoundingClientRect().bottom > (fixed ? footer.getBoundingClientRect().top : innerHeight) + 1;
				});
				return [fields.length, covered.length, fixed ? footer.offsetHeight / innerHeight : 0].join(" ");
			}`)
			must(t, err)
			var fields, covered int
			var share float64
			_, err = fmt.Sscan(result.(string), &fields, &covered, &share)
			must(t, err)
			if fields == 0 || covered > 0 {
				t.Errorf("%s, %s: %d de %d tapados pelo rodapé", path, s.name, covered, fields)
			}
			if s.name == "deitado" && share > 0.3 {
				t.Errorf("%s, deitado: o rodapé ocupa %.0f%% da tela", path, share*100)
			}
		}
	}
}

// As contas da demonstração dão o mesmo que as do servidor.
func TestDemoRules(t *testing.T) {
	t.Parallel()
	type item struct {
		Weight int  `json:"weight"`
		Max    int  `json:"max"`
		Value  *int `json:"value"`
	}
	type sample struct {
		Items    []item         `json:"items"`
		Recovery *int           `json:"recovery"`
		Rule     rules.Recovery `json:"rule"`
		Closed   []int          `json:"closed"`
		Terms    int            `json:"terms"`
		Pass     int            `json:"pass"`
		Absent   [3]int         `json:"absent"`
		Percent  [2]int         `json:"percent"`
		Counts   bool           `json:"counts"`
	}
	type result struct {
		Average, Pending, Year, Remaining, Needed, Counted, Limit int
		Graded, HasYear, Reachable, Passed                        bool
		Level                                                     string
	}
	rnd := rand.New(rand.NewPCG(7, 11)) //nolint:gosec // casos de teste repetíveis
	maybe := func(top int) *int {
		if rnd.IntN(4) == 0 {
			return nil
		}
		v := rnd.IntN(top + 1)
		return &v
	}
	samples := make([]sample, 5000)
	want := make([]result, len(samples))
	for i := range samples {
		s := sample{Items: []item{}, Closed: []int{}, Recovery: maybe(1000), Rule: rules.ReplaceIfHigher, Terms: 2 + rnd.IntN(3), Pass: 10 * rnd.IntN(101),
			Absent: [3]int{rnd.IntN(40), rnd.IntN(10), rnd.IntN(160)}, Percent: [2]int{1 + rnd.IntN(100), 1 + rnd.IntN(100)}, Counts: rnd.IntN(2) == 0}
		if rnd.IntN(2) == 0 {
			s.Rule = rules.MeanWithTerm
		}
		var items []rules.Assessment
		for range rnd.IntN(5) {
			top := []int{1000, 1000, 500, 300, 700}[rnd.IntN(5)]
			it := item{1 + rnd.IntN(9), top, maybe(top)}
			s.Items = append(s.Items, it)
			items = append(items, rules.Assessment{Weight: it.Weight, Max: it.Max, Value: it.Value})
		}
		for range rnd.IntN(s.Terms + 1) {
			s.Closed = append(s.Closed, 10*rnd.IntN(101))
		}
		samples[i] = s
		term := rules.TermAverage(items, s.Recovery, s.Rule)
		year, ok := rules.YearAverage(s.Closed)
		o := rules.Project(s.Closed, s.Terms, s.Pass)
		a := rules.CountAbsences(s.Absent[0], s.Absent[1], s.Absent[2], rules.AbsencePolicy{LimitPercent: s.Percent[0], WarnPercent: s.Percent[1], JustifiedCounts: s.Counts})
		want[i] = result{term.Average, term.Pending, year, o.Remaining, o.Needed, a.Counted, a.Limit, term.Graded, ok, o.Reachable, o.Passed, string(a.Level)}
	}
	in, err := json.Marshal(samples)
	must(t, err)
	u := siteURL(t)
	p := newTab(t, desktop, nil)
	p.open(u + "demo/?livre")
	out, err := p.Evaluate(`async (text) => {
		const r = await import(new URL("static/regras.js", location.href));
		return JSON.stringify(JSON.parse(text).map((s) => {
			const t = r.termAverage(s.items, s.recovery, s.rule), y = r.yearAverage(s.closed), o = r.project(s.closed, s.terms, s.pass);
			const a = r.countAbsences(...s.absent, { absence_limit_percent: s.percent[0], absence_warn_percent: s.percent[1], justified_counts: s.counts });
			return { Average: t.average ?? 0, Graded: t.average !== null, Pending: t.pending, Year: y ?? 0, HasYear: y !== null,
				Remaining: o.remaining, Needed: o.needed, Reachable: o.reachable, Passed: o.passed, Counted: a.counted, Limit: a.limit, Level: a.level };
		}));
	}`, string(in))
	must(t, err)
	var got []result
	must(t, json.Unmarshal([]byte(out.(string)), &got))
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("caso %d, %+v:\ndemonstração %+v\nservidor     %+v", i, samples[i], got[i], want[i])
		}
	}
}

// Na demonstração também se escreve uma prova e se põe nas notas.
// O parecer de um aluno, do rascunho ao pronto, sem sair da página.
func TestDemoReport(t *testing.T) {
	t.Parallel()
	p := newTab(t, phone, nil)
	p.open(siteURL(t) + "demo/?livre#/espacos/colegio/materias/7a-matematica/pareceres")
	region := p.role("region", "Pareceres")
	p.sees(region, "3 de 14 prontos")
	p.click("link", "Continuar o parecer de Caio Ferraz")
	must(t, p.Locator(".known li button").First().Click())
	p.sees(p.Locator(".known li").First(), "No texto")
	p.click("button", "Está pronto")
	p.sees(p.Locator(".report-text:visible"), "Está com média")
	p.click("link", "Voltar para os pareceres")
	p.sees(region, "4 de 14 prontos")
	p.click("button", "Baixar em Word")
	p.click("link", "Baixar: Todos seguidos")
	p.sees(p.Locator(".demo-notice"), "Isto só funciona no app verdadeiro.")
}

func TestDemoExam(t *testing.T) {
	t.Parallel()
	p := newTab(t, phone, nil)
	p.open(siteURL(t) + "demo/?livre#/espacos/colegio/materias/7a-matematica/provas")
	p.sees(p.role("region", "Já aplicadas"), "já está nas notas")
	p.click("button", "Criar uma prova")
	must(t, p.field("Assunto").Fill("Revisão"))
	_, err := p.field("Questões").SelectOption(pw.SelectOptionValues{Labels: &[]string{"Copiar de Frações equivalentes, 7º A"}})
	must(t, err)
	p.click("button", "Criar e escrever as questões")
	p.sees(p.Locator(".sum"), "9 de 10 pontos Falta 1 ponto")
	p.click("button", "Mais meio ponto na questão 1")
	p.click("button", "Mais meio ponto na questão 1")
	p.click("button", "Salvar a prova")
	p.click("button", "Pôr nas notas")
	p.click("link", "Abrir notas")
	p.sees(p.Locator("main"), "Revisão")
}
