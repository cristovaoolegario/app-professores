//go:build e2e

package e2e

import (
	"os"
	"slices"
	"strings"
	"testing"

	pw "github.com/mxschmitt/playwright-go"
)

type reportRow struct {
	StudentID            string `json:"student_id"`
	Name                 string
	Average              *int
	Missed, Given, Notes int
	Report               *struct {
		Body, Rev string
		Ready     bool
	}
}

func (m marina) studentID(name string) string {
	return strings.Split(m.notesOf(name), "/")[5]
}

// reportOf é o caminho do parecer de um aluno em Matemática, no 2º período.
func (m marina) reportOf(name string) string {
	return m.maths + "/reports/" + m.terms() + "/" + m.studentID(name)
}

func (c *client) reportsAt(path string) []reportRow {
	c.t.Helper()
	return call[[]reportRow](c, "GET", path, nil, 200)
}

func (m marina) reports() []reportRow { return m.reportsAt(m.maths + "/reports/" + m.terms()) }

// report grava um parecer e devolve o rev.
func (m marina) report(name, body string, ready bool) string {
	m.t.Helper()
	return call[obj](m.client, "PUT", m.reportOf(name), obj{"body": body, "ready": ready}, 200)["rev"].(string)
}

func TestReports(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	caio := m.reportOf("Caio Ferraz")
	m.note(m.notesOf("Caio Ferraz"), "2027-06-08", "well", "Ajudou a dupla.")
	m.note(m.notesOf("Caio Ferraz"), "2027-07-06", "well", "Já depois do período.")

	rows := m.reports()
	if len(rows) != 3 || *rows[0].Average != 800 || rows[0].Missed != 2 || rows[0].Given != 4 || rows[0].Notes != 1 || rows[0].Report != nil {
		t.Fatalf("lista: %+v", rows)
	}
	if e := rows[1]; e.Average != nil || e.Missed != 4 {
		t.Errorf("Enzo: %+v", e)
	}

	rev := m.report("Caio Ferraz", "  Participa bem.  ", false)
	if again := m.report("Caio Ferraz", "Participa bem.", false); again != rev { // o pedido repetiu-se
		t.Error("repetir mudou o parecer")
	}
	call[obj](m.client, "PUT", caio, obj{"body": "Outro"}, 412)
	call[obj](m.client, "PUT", caio, obj{"body": "Outro", "base": randomID()}, 412)
	next := call[obj](m.client, "PUT", caio, obj{"body": "Participa bem.", "ready": true, "base": rev}, 200)["rev"]
	if next == rev {
		t.Error("ficar pronto não mudou o rev")
	}
	if r := m.reports()[0].Report; r == nil || !r.Ready || r.Body != "Participa bem." || r.Rev != next {
		t.Errorf("guardado: %+v", r)
	}
	call[obj](m.client, "PUT", caio, obj{"body": strings.Repeat("ã", 5001), "base": next}, 422)
	call[obj](m.client, "PUT", caio, obj{"body": strings.Repeat("ã", 5000), "base": next}, 200)
	enzo := m.reportOf("Enzo Cardoso")
	call[obj](m.client, "PUT", enzo, obj{"body": " ", "ready": true}, 422)
	call[obj](m.client, "PUT", m.maths+"/reports/"+m.terms()+"/"+randomID(), obj{"body": "x"}, 404)
	call[obj](m.client, "PUT", m.maths+"/reports/"+randomID()+"/"+m.studentID("Caio Ferraz"), obj{"body": "x"}, 404)

	// Outro período é outro parecer. E um período com pareceres não se apaga.
	first := id(call[obj](m.admin, "POST", m.school+"/terms", obj{"school_year": 2027, "number": 1, "starts_on": "2027-02-01", "ends_on": "2027-04-19"}, 201))
	call[obj](m.client, "PUT", m.maths+"/reports/"+first+"/"+m.studentID("Caio Ferraz"), obj{"body": "O primeiro."}, 200)
	if r := m.reportsAt(m.maths + "/reports/" + first)[0]; r.Report.Body != "O primeiro." || r.Average != nil || r.Given != 0 || r.Notes != 0 {
		t.Errorf("1º período: %+v", r)
	}
	call[obj](m.admin, "DELETE", m.school+"/terms/"+first, nil, 409)

	// Quem sai da turma só continua na lista se já tinha parecer.
	class := call[[]obj](m.client, "GET", m.school+"/courses", nil, 200)
	i := slices.IndexFunc(class, func(c obj) bool { return id(c) == m.mathsID })
	students := m.school + "/classes/" + class[i]["class_id"].(string) + "/students/"
	for _, name := range []string{"Caio Ferraz", "Enzo Cardoso"} {
		call[obj](m.admin, "PATCH", students+m.studentID(name), obj{"left_on": "2027-06-20"}, 200)
	}
	if rows := m.reports(); len(rows) != 2 || rows[0].Name != "Caio Ferraz" || rows[1].Name != "Júlia Sampaio" {
		t.Errorf("depois das saídas: %+v", rows)
	}
}

// Um rascunho é só de quem o escreve. Pronto, a gestão também o lê, sem o mudar.
func TestReportPermissions(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	coord := invite(t, m.admin, m.school, newEmail(), "coordinator")
	bruno := invite(t, m.admin, m.school, newEmail(), "teacher")
	list, caio := m.maths+"/reports/"+m.terms(), m.reportOf("Caio Ferraz")
	m.note(m.notesOf("Caio Ferraz"), "2027-06-08", "well", "Segredo da Marina")
	rev := m.report("Caio Ferraz", "Pronto a ler.", true)
	m.report("Enzo Cardoso", "Ainda a meio.", false)
	managers := map[string]*client{"admin": m.admin, "coordenação": coord}
	for name, c := range managers {
		rows := c.reportsAt(list)
		if rows[0].Report == nil || rows[0].Report.Body != "Pronto a ler." || rows[0].Notes != 0 || rows[1].Report != nil {
			t.Errorf("%s: %+v", name, rows)
		}
		if _, got := c.word(list + "/seguidos.docx"); slices.Contains(got, "Ainda a meio.") || !slices.Contains(got, "Pronto a ler.") {
			t.Errorf("%s baixa %q", name, got)
		}
		call[obj](c, "PUT", caio, obj{"body": "Por cima", "base": rev}, 403)
		call[obj](c, "PUT", m.reportOf("Júlia Sampaio"), obj{"body": "Novo"}, 403)
		call[obj](c, "PUT", m.reportOf("Enzo Cardoso"), obj{"body": "Novo"}, 403)
	}
	if got := m.admin.export()["Colégio Exemplo/pareceres.csv"]; len(got) != 2 || !strings.HasSuffix(got[1], "Caio Ferraz|Pronto|Pronto a ler.") {
		t.Errorf("o admin exporta %q", got)
	}
	enzo := strings.TrimSuffix(m.notesOf("Enzo Cardoso"), "/notes")
	if r := call[obj](m.admin, "GET", enzo+"/records", nil, 200); r["reports"] != true {
		t.Errorf("registros: %v", r)
	}
	for _, path := range []string{list, list + "/seguidos.docx"} {
		call[obj](bruno, "GET", path, nil, 404)
		call[obj](signIn(t, newEmail()), "GET", path, nil, 404)
	}
	call[obj](bruno, "PUT", caio, obj{"body": "x", "base": rev}, 404)

	for _, s := range []screen{phone, desktop} { // a tela da coordenação só mostra os prontos
		p := newTab(t, s, coord)
		p.at("2027-06-08 07:10")
		p.open(m.screen("pareceres"))
		must(t, p.role("link", "Ler o parecer de Caio Ferraz").Click())
		p.sees(p.Locator(".report-text"), "Pronto a ler.")
		for _, name := range []string{"Mudar", "Está pronto", "Salvar rascunho"} {
			p.hidden(p.role("button", name))
		}
		p.open(m.screen("pareceres/" + m.studentID("Enzo Cardoso")))
		p.sees(p.Locator("main"), "Este parecer ainda não está pronto.")
	}

	// De volta a rascunho, a gestão deixa de o ver.
	call[obj](m.client, "PUT", caio, obj{"body": "Pronto a ler.", "base": rev}, 200)
	if r := coord.reportsAt(list)[0]; r.Report != nil {
		t.Errorf("a coordenação ainda vê %+v", r.Report)
	}

	// A matéria muda de professor: os rascunhos não passam, os prontos sim. No regresso não encalha.
	m.report("Júlia Sampaio", "Da Marina.", true)
	give := func(to *client) { call[obj](m.admin, "PATCH", m.maths, obj{"teacher_id": to.me().ID}, 200) }
	give(bruno)
	call[obj](m.client, "GET", list, nil, 404)
	rows := bruno.reportsAt(list)
	if rows[0].Report != nil || rows[1].Report != nil || rows[2].Report == nil {
		t.Errorf("Bruno herda %+v", rows)
	}
	if _, got := bruno.word(list + "/seguidos.docx"); got[len(got)-1] != "Marina Alves, Matemática" {
		t.Errorf("assinado por %q", got[len(got)-1])
	}
	brunos := call[obj](bruno, "PUT", caio, obj{"body": "Do Bruno.", "ready": true}, 200)["rev"]
	give(m.client)
	if r := m.reports()[0].Report; r.Body != "Do Bruno." {
		t.Errorf("de volta: %+v", r)
	}
	call[obj](m.client, "PUT", caio, obj{"body": "Do Bruno, revisto.", "base": brunos}, 200)
	if n := countRows(t, "select count(*) from reports where student_id = $1", m.studentID("Caio Ferraz")); n != 1 {
		t.Errorf("ficaram %d pareceres do Caio", n)
	}

	// Com a conta vão os rascunhos; os prontos são da escola.
	user := m.me().ID
	call[obj](m.client, "DELETE", "/api/me", obj{"email": m.email}, 204)
	if n := countRows(t, "select count(*) from reports where author_id = $1 and not ready", user); n != 0 {
		t.Errorf("ficaram %d rascunhos", n)
	}
	if _, got := m.admin.word(list + "/seguidos.docx"); got[len(got)-1] != "Matemática" {
		t.Errorf("com a conta excluída, assinado por %q", got[len(got)-1])
	}
	if r := m.admin.reportsAt(list)[2]; r.Report == nil || r.Report.Body != "Da Marina." {
		t.Errorf("o pronto perdeu-se: %+v", r)
	}
}

func TestReportWord(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	path := m.maths + "/reports/" + m.terms()
	call[obj](m.client, "GET", path+"/folhas.docx", nil, 404) // nenhum pronto
	m.report("Caio Ferraz", "Primeira linha.\nUsa < e \"aspas\".", true)
	m.report("Enzo Cardoso", "Rascunho.", false)
	m.report("Júlia Sampaio", "Muito atenta.", true)

	const about = "Matemática, 7º A, 2º período de 2027"
	name, got := m.word(path + "/folhas.docx?numeros=sim")
	if name != "Pareceres - 7º A - Matemática - 2º período de 2027.docx" {
		t.Errorf("nome: %q", name)
	}
	if want := []string{"Colégio Exemplo", about, "Caio Ferraz", "Média: 8,0. Faltas: 2 de 4 aulas.", "Primeira linha. Usa < e \"aspas\".", "Marina Alves, Matemática",
		"Colégio Exemplo", about, "Júlia Sampaio", "Sem faltas em 4 aulas.", "Muito atenta.", "Marina Alves, Matemática"}; !slices.Equal(got, want) {
		t.Errorf("uma folha por aluno: %q", got)
	}
	if _, got := m.word(path + "/seguidos.docx"); !slices.Equal(got, []string{"Colégio Exemplo", about,
		"Caio Ferraz", "Primeira linha. Usa < e \"aspas\".", "Júlia Sampaio", "Muito atenta.", "Marina Alves, Matemática"}) {
		t.Errorf("todos seguidos: %q", got)
	}
	call[obj](m.client, "GET", path+"/outro.docx", nil, 404)
}

// Do cartão da turma ao texto pronto e ao Word.
func TestScreenReport(t *testing.T) {
	t.Parallel()
	for _, s := range []screen{phone, desktop} {
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			m := newMarina(t)
			m.note(m.notesOf("Caio Ferraz"), "2027-06-01", "well", "Explicou as tiras à dupla")
			m.note(m.notesOf("Caio Ferraz"), "2027-03-01", "well", "De outro período.")
			p := newTab(t, s, m.client)
			p.at("2027-06-08 07:10")
			p.open("/turmas")
			must(t, p.role("article", "7º A, Matemática").GetByRole("link", pw.LocatorGetByRoleOptions{Name: "Pareceres"}).Click())
			region := p.role("region", "Pareceres")
			p.sees(region, "0 de 3 prontos")
			list := region.Locator("ul.people li")
			want := []string{"Caio Ferraz 8,0, 2 faltas, 1 anotação Escrever", "Enzo Cardoso Sem notas, 4 faltas, sem anotações Escrever", "Júlia Sampaio Sem notas, sem faltas, sem anotações Escrever"}
			if s == desktop {
				list = region.Locator("tbody tr")
				want = []string{"1 Caio Ferraz 8,0 2 1 Escrever", "2 Enzo Cardoso – 4 Escrever", "3 Júlia Sampaio – Nenhuma Escrever"}
			}
			if got := texts(t, list); !slices.Equal(got, want) {
				t.Errorf("lista: %q", got)
			}
			p.click("button", "Baixar em Word")
			p.sees(p.Locator("dialog"), "Ainda nenhum parecer está pronto.")
			must(t, p.Keyboard().Press("Escape"))
			p.closed()

			must(t, p.role("link", "Escrever o parecer de Caio Ferraz").Click())
			p.heading("Caio Ferraz")
			status := p.Locator(".report-status")
			p.sees(status, "Só você vê")
			ready, draft := p.role("button", "Está pronto"), p.role("button", "Salvar rascunho")
			must(t, expectUI.Locator(ready).ToBeDisabled())
			must(t, expectUI.Locator(draft).ToBeDisabled())

			// Um toque põe a frase, outro tira-a. O que o professor escreveu fica.
			area := p.field("Parecer do 2º período")
			must(t, area.Fill("Caio é curioso."))
			item := func(text string) pw.Locator {
				return p.Locator(".known li button").Filter(pw.LocatorFilterOptions{HasText: text})
			}
			must(t, expectUI.Locator(p.Locator(".known li")).ToHaveCount(3))
			must(t, item("Está com média 8,0 no 2º período.").Click())
			must(t, item("Explicou as tiras").Click())
			p.value(area, "Caio é curioso. Está com média 8,0 no 2º período. Explicou as tiras à dupla.")
			must(t, expectUI.Locator(item("média 8,0")).ToHaveAttribute("aria-pressed", "true"))
			p.sees(item("Explicou as tiras"), "No texto")
			must(t, item("média 8,0").Click())
			p.value(area, "Caio é curioso. Explicou as tiras à dupla.")
			p.sees(item("média 8,0"), "Pôr no texto")
			p.sees(item("Faltou a 2 das 4 aulas do período."), "Pôr no texto")

			must(t, draft.Click())
			p.sees(status, "Rascunho salvo")
			must(t, ready.Click())
			p.sees(status, "A coordenação também vê")
			must(t, expectUI.Locator(status.GetByRole("status")).ToHaveText("Pronto"))
			p.sees(p.Locator(".report-actions:visible"), "Faltam 2 pareceres.")
			p.click("button", "Mudar") // volta a rascunho, também no servidor
			must(t, expectUI.Locator(area).ToBeFocused())
			if r := m.reports()[0].Report; r.Ready || r.Body != "Caio é curioso. Explicou as tiras à dupla." {
				t.Errorf("a mudar: %+v", r)
			}
			must(t, area.Fill("Caio é muito curioso."))
			must(t, ready.Click())
			p.sees(p.Locator(".report-text:visible"), "Caio é muito curioso.")
			p.click("link", "Escrever o de Enzo Cardoso")
			p.heading("Enzo Cardoso")
			must(t, area.Fill("Só um começo."))
			must(t, draft.Click())
			p.sees(status, "Rascunho salvo")
			p.click("link", "Voltar para os pareceres")

			p.sees(region, "1 de 3 prontos")
			p.sees(list.Filter(pw.LocatorFilterOptions{HasText: "Enzo Cardoso"}), "Rascunho")
			p.click("button", "Prontos (1)")
			must(t, expectUI.Locator(list).ToHaveCount(1))
			p.click("button", "Baixar em Word")
			dialog := p.Locator("dialog")
			p.sees(dialog, "7º A, 2º período. Entra o único pronto; 2 ficam de fora.")
			download, err := p.ExpectDownload(func() error { return p.role("link", "Baixar: Uma folha por aluno").Click() })
			must(t, err)
			file, err := download.Path()
			must(t, err)
			data, err := os.ReadFile(file)
			must(t, err)
			got := wordLines(t, data)
			if !slices.Contains(got, "Média: 8,0. Faltas: 2 de 4 aulas.") || !slices.Contains(got, "Caio é muito curioso.") {
				t.Errorf("no Word: %q", got)
			}
			if s == desktop { // a folha ao lado é o que sai
				if paper := texts(t, dialog.Locator(".paper p")); !slices.Equal(paper, got) {
					t.Errorf("na tela %q\nno Word %q", paper, got)
				}
			}
			must(t, p.field("Pôr a média e as faltas em cada parecer").Uncheck())
			must(t, expectUI.Locator(p.role("link", "Baixar: Todos seguidos")).ToHaveAttribute("href", m.maths+"/reports/"+m.terms()+"/seguidos.docx"))
		})
	}
}

// Mudou noutro aparelho, sem conexão, e um período que já acabou.
func TestScreenReportTrouble(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	rev := m.report("Caio Ferraz", "Do computador.", false)
	caio := m.screen("pareceres/" + m.studentID("Caio Ferraz"))
	p := newTab(t, phone, m.client)
	p.allowErrors = true
	p.at("2027-06-08 07:10")
	p.open(caio)
	area, alert := p.field("Parecer do 2º período"), p.Locator(".report .alert")
	p.value(area, "Do computador.")
	call[obj](m.client, "PUT", m.reportOf("Caio Ferraz"), obj{"body": "Mudou.", "base": rev}, 200)
	must(t, area.Fill("Do celular."))
	p.click("button", "Salvar rascunho")
	p.sees(alert, "Este parecer mudou em outro aparelho.")
	p.value(area, "Do celular.") // não perde o que escreveu
	if r := m.reports()[0].Report; r.Body != "Mudou." {
		t.Errorf("gravou por cima: %+v", r)
	}
	p.click("button", "Salvar rascunho") // agora sabe, e insiste
	p.sees(p.Locator(".report-status"), "Rascunho salvo")

	p.network(false)
	must(t, area.Fill("Segredo sem conexão."))
	p.click("button", "Salvar rascunho")
	p.sees(alert, "Sem conexão. Não foi salvo")
	p.value(area, "Segredo sem conexão.")
	if got := p.onDevice(); strings.Contains(got, "Segredo") || strings.Contains(got, "Do celular") {
		t.Errorf("ficou no aparelho: %s", got)
	}
	p.network(true)
	p.click("button", "Está pronto")
	p.sees(p.Locator(".report-status"), "Pronto")

	// O outro aparelho reabriu-o entretanto.
	call[obj](m.client, "PUT", m.reportOf("Caio Ferraz"), obj{"body": "Reaberto.", "base": m.reports()[0].Report.Rev}, 200)
	p.click("button", "Mudar")
	p.sees(alert, "Já está aqui o mais recente.")
	p.value(area, "Reaberto.")

	p.at("2027-07-20 07:10")
	p.open(caio)
	p.sees(p.Locator(".known"), "Ficou com média 8,0 no 2º período.")
}

// As particulares não têm pareceres, e antes do primeiro período não há o que escrever.
func TestScreenReportWhere(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	p := newTab(t, phone, m.client)
	p.at("2027-06-08 07:10")
	private := id(call[[]obj](m.client, "GET", m.personal+"/courses", nil, 200)[0])
	p.open("/espacos/" + strings.TrimPrefix(m.personal, "/api/workspaces/") + "/materias/" + private + "/provas")
	p.hidden(p.role("link", "Pareceres"))

	p.open(m.screen("pareceres"))
	in, err := p.role("link", "Pareceres").Evaluate("(a) => { const r = a.getBoundingClientRect(); return r.left >= 0 && r.right <= innerWidth }", nil)
	must(t, err)
	if in != true {
		t.Error("a aba desta tela ficou escondida")
	}
	p.at("2027-02-10 07:10")
	p.open(m.screen("pareceres"))
	p.sees(p.Locator("main"), "ainda nenhum começou em 2027")
}
