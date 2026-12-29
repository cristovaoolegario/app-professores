//go:build e2e

package e2e

import (
	"slices"
	"strings"
	"testing"

	pw "github.com/mxschmitt/playwright-go"
)

// none é como a lista de alunos mostra quem não tem faltas, em cada tamanho.
var none = map[screen]string{phone: "Sem faltas", desktop: "Nenhuma"}

// roster devolve a lista de alunos de uma turma: linhas no celular, tabela no computador.
func (p *tab) roster() []string {
	p.t.Helper()
	return texts(p.t, p.Locator(".students-card :is(li, tbody tr):visible"))
}

// openStudent entra na página de um aluno pela lista da turma.
func (p *tab) openStudent(name string) {
	p.t.Helper()
	must(p.t, p.role("region", "Alunos").GetByRole("link").Filter(pw.LocatorFilterOptions{HasText: name}).Click())
	p.heading(name)
}

func (p *tab) editStudent(name string) {
	p.t.Helper()
	p.openStudent(name)
	p.click("button", "Editar")
}

type noteRow struct {
	ID, Kind, Body, Rev string
	HeldOn              string `json:"held_on"`
}

// notesOf é o caminho das anotações sobre um aluno do 7º A.
func (m marina) notesOf(name string) string {
	m.t.Helper()
	for _, s := range call[[]student](m.client, "GET", m.maths+"/summary", nil, 200) {
		if s.Name == name {
			return m.school + "/students/" + s.StudentID + "/notes"
		}
	}
	m.t.Fatalf("aluno desconhecido: %s", name)
	return ""
}

func (c *client) notes(path string) []noteRow {
	c.t.Helper()
	return call[[]noteRow](c, "GET", path, nil, 200)
}

func (c *client) note(path, day, kind, body string) string {
	c.t.Helper()
	note := randomID()
	call[obj](c, "PUT", path+"/"+note, obj{"held_on": day, "kind": kind, "body": body}, 200)
	return note
}

func TestNotes(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	path := m.notesOf("Caio Ferraz")
	note := path + "/" + randomID()
	in := func(body string, base any) obj {
		return obj{"held_on": "2027-06-08", "kind": "well", "body": body, "base": base}
	}
	rev := call[obj](m.client, "PUT", note, in(" Ajudou a dupla. ", nil), 200)["rev"]
	if again := call[obj](m.client, "PUT", note, in("Ajudou a dupla.", nil), 200)["rev"]; again != rev { // o pedido repetiu-se
		t.Errorf("repetir mudou a anotação: %v, %v", rev, again)
	}

	// Só grava por cima do que viu.
	call[obj](m.client, "PUT", note, in("Outra coisa", nil), 412)
	next := call[obj](m.client, "PUT", note, in("Ajudou o Enzo.", rev), 200)["rev"]
	call[obj](m.client, "PUT", note, in("Velha", rev), 412)
	if n := m.notes(path); len(n) != 1 || n[0].Body != "Ajudou o Enzo." || n[0].Rev != next || n[0].Kind != "well" {
		t.Errorf("anotações: %+v", n)
	}
	call[obj](m.client, "PUT", strings.Replace(note, path, m.notesOf("Enzo Cardoso"), 1), in("Noutro aluno", next), 412)

	// As mais recentes primeiro.
	m.note(path, "2027-05-20", "talk", "Conversa")
	m.note(path, "2027-06-09", "other", "Depois")
	days := []string{}
	for _, n := range m.notes(path) {
		days = append(days, n.HeldOn)
	}
	if !slices.Equal(days, []string{"2027-06-09", "2027-06-08", "2027-05-20"}) {
		t.Errorf("ordem: %v", days)
	}
	if n := call[[]obj](m.client, "GET", m.maths+"/notes", nil, 200); len(n) != 1 || n[0]["notes"] != 3.0 || len(n[0]) != 2 {
		t.Errorf("contagem: %v", n)
	}

	call[obj](m.client, "PUT", path+"/"+randomID(), in(strings.Repeat("ã", 2000), nil), 200)
	for name, bad := range map[string]obj{
		"sem texto": in(" ", nil), "texto longo": in(strings.Repeat("a", 2001), nil),
		"sem tipo":  {"held_on": "2027-06-08", "body": "a"},
		"tipo novo": {"held_on": "2027-06-08", "body": "a", "kind": "saude"},
		"sem dia":   {"kind": "well", "body": "a"},
	} {
		t.Run(name, func(t *testing.T) { call[obj](m.client, "PUT", path+"/"+randomID(), bad, 422) })
	}
	call[obj](m.client, "PUT", path+"/"+randomID(), obj{"held_on": "2027-02-30", "kind": "well", "body": "a"}, 400)
	call[obj](m.client, "DELETE", note, nil, 204)
	call[obj](m.client, "DELETE", note, nil, 404)
}

// Só quem escreveu a anotação a lê: nem a coordenação, nem o admin, nem um colega da mesma turma.
func TestNotesArePrivate(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	path := m.notesOf("Caio Ferraz")
	note := m.note(path, "2027-06-08", "difficulty", "Segredo da Marina")
	in := obj{"held_on": "2027-06-08", "kind": "well", "body": "Por cima"}

	coord := invite(t, m.admin, m.school, newEmail(), "coordinator")
	colleague := invite(t, m.admin, m.school, newEmail(), "teacher")
	class := call[[]obj](m.client, "GET", m.school+"/courses", nil, 200)
	i := slices.IndexFunc(class, func(c obj) bool { return id(c) == m.mathsID })
	call[obj](m.admin, "POST", m.school+"/courses", obj{"class_id": class[i]["class_id"], "teacher_id": colleague.me().ID, "subject": "Ciências"}, 201)
	stranger := invite(t, m.admin, m.school, newEmail(), "teacher") // não dá aulas ao Caio

	for name, c := range map[string]*client{"admin": m.admin, "coordenação": coord, "colega": colleague} {
		if n := c.notes(path); len(n) != 0 {
			t.Errorf("%s lê %v", name, n)
		}
		call[obj](c, "PUT", path+"/"+note, in, 403)
		call[obj](c, "DELETE", path+"/"+note, nil, 404)
	}
	for name, c := range map[string]*client{"admin": m.admin, "coordenação": coord} {
		call[obj](c, "PUT", path+"/"+randomID(), in, 403)
		if n := call[[]obj](c, "GET", m.maths+"/notes", nil, 200); len(n) != 0 {
			t.Errorf("%s conta %v", name, n)
		}
	}
	colleague.note(path, "2027-06-08", "well", "Do colega")
	call[obj](stranger, "GET", path, nil, 404)
	call[obj](stranger, "PUT", path+"/"+randomID(), in, 404)
	call[obj](signIn(t, newEmail()), "GET", path, nil, 404)
	if n := m.notes(path); len(n) != 1 || n[0].Body != "Segredo da Marina" {
		t.Errorf("a Marina lê %v", n)
	}

	// Quem sai da escola deixa de as ver; se voltar, estão lá.
	call[obj](m.admin, "DELETE", m.school+"/members/"+m.me().ID, nil, 200)
	call[obj](m.client, "GET", path, nil, 404)
	if n := countRows(t, "select count(*) from student_notes where body = 'Segredo da Marina' and id = $1", note); n != 1 {
		t.Error("a anotação perdeu-se")
	}
}

// Cada pessoa leva as suas anotações, também as de uma escola em que só dá aulas.
func TestNotesExportAndDeletion(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	path := m.notesOf("Caio Ferraz")
	m.note(path, "2027-06-08", "talk", "Combinamos\nsentar à frente")
	colleague := invite(t, m.admin, m.school, newEmail(), "teacher")

	files := m.export()
	has(t, files, "Colégio Exemplo/anotacoes.csv", "7º A|Caio Ferraz|08/06/2027|Conversa|Combinamos\nsentar à frente")
	if files["Colégio Exemplo/alunos.csv"] != nil {
		t.Error("levou também o diário da escola")
	}
	for name, c := range map[string]*client{"admin": m.admin, "colega": colleague} {
		if f := c.export()["Colégio Exemplo/anotacoes.csv"]; f != nil {
			t.Errorf("%s levou %q", name, f)
		}
	}

	// O admin sabe que existem antes de apagar o aluno; o aviso não traz o texto.
	julia := strings.TrimSuffix(m.notesOf("Júlia Sampaio"), "/notes")
	if r := call[obj](m.admin, "GET", julia+"/records", nil, 200); r["diary"] != false || r["notes"] != false {
		t.Errorf("Júlia: %v", r)
	}
	m.note(julia+"/notes", "2027-06-08", "well", "Da Júlia")
	if r := call[obj](m.admin, "GET", julia+"/records", nil, 200); len(r) != 3 || r["reports"] != false || r["diary"] != false || r["notes"] != true {
		t.Errorf("Júlia: %v", r)
	}
	call[obj](m.client, "GET", julia+"/records", nil, 403)
	call[obj](m.admin, "DELETE", julia+"?unused=true", nil, 409)
	call[obj](m.admin, "DELETE", julia, nil, 204)
	author := m.me().ID
	if n := countRows(t, "select count(*) from student_notes where author_id = $1", author); n != 1 {
		t.Errorf("ficaram %d anotações, esperava só a do Caio", n)
	}

	// A conta excluída fica no diário da escola, mas as anotações vão com a pessoa.
	call[obj](m.client, "DELETE", "/api/me", obj{"email": m.email}, 204)
	if n := countRows(t, "select count(*) from student_notes where author_id = $1", author); n != 0 {
		t.Errorf("ficaram %d anotações da conta excluída", n)
	}
}

// write escolhe o tipo e escreve no formulário que está à vista.
func (p *tab) write(kind, text string) {
	p.t.Helper()
	p.click("button", kind)
	must(p.t, p.Locator(".note-form textarea:visible").Fill(text))
}

// O caminho desenhado: acaba a chamada, anota sobre um aluno e abre a página dele.
func TestScreenNoteAfterAttendance(t *testing.T) {
	t.Parallel()
	for _, s := range []screen{phone, desktop} {
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			m := newMarina(t)
			p := newTab(t, s, m.client)
			p.at("2027-06-08 09:00")
			p.open(m.tuesday())
			must(t, expectUI.Locator(p.role("button", "Todo mundo veio")).ToBeVisible())
			p.hidden(p.role("button", "Anotar sobre um aluno"))
			p.click("button", "Júlia Sampaio, presente")
			p.click("button", "Terminar: 1 falta")

			p.click("button", "Anotar sobre um aluno")
			d := p.Locator("dialog[open]")
			p.sees(d, "Anotar sobre quem?")
			if got := texts(t, d.GetByRole("listitem")); !slices.Equal(got, []string{"1 Caio Ferraz", "2 Enzo Cardoso", "3 Júlia Sampaio Faltou hoje"}) {
				t.Errorf("escolher: %q", got)
			}
			p.fill("Procurar pelo nome", "zé")
			p.sees(d, "Ninguém do 7º A com esse nome.")
			p.fill("Procurar pelo nome", "julia") // sem acento
			must(t, expectUI.Locator(d.GetByRole("listitem")).ToHaveCount(1))
			must(t, d.GetByRole("listitem").GetByRole("button").Click())

			// O botão diz o que falta.
			p.sees(d, "Só você vê. Não escreva sobre saúde: fale disso com a coordenação.")
			p.sees(d, "Dia: hoje, 08/06")
			must(t, expectUI.Locator(p.role("button", "Escolha o tipo")).ToBeDisabled())
			p.click("button", "Foi bem")
			must(t, expectUI.Locator(p.role("button", "Foi bem")).ToHaveAttribute("aria-pressed", "true"))
			must(t, expectUI.Locator(p.role("button", "Escreva o que aconteceu")).ToBeDisabled())
			p.fill("O que aconteceu", "Explicou as tiras à dupla.")

			// Era sobre outro aluno: troca sem perder o que escreveu.
			p.click("button", "Trocar")
			must(t, d.GetByRole("button", pw.LocatorGetByRoleOptions{Name: "Caio Ferraz"}).Click())
			p.sees(d.Locator("h2"), "Caio Ferraz")
			p.value(p.field("O que aconteceu"), "Explicou as tiras à dupla.")
			p.click("button", "Salvar a anotação")
			p.closed()
			p.sees(p.Locator(".noting"), "Anotação salva em Caio Ferraz.")
			if n := m.notes(m.notesOf("Caio Ferraz")); len(n) != 1 || n[0].Kind != "well" || n[0].HeldOn != "2027-06-08" {
				t.Errorf("anotações: %+v", n)
			}

			p.click("link", "Ver o aluno")
			p.heading("Caio Ferraz")
			p.heading("1 anotação")
			p.sees(p.Locator(".notes"), "Hoje, 08/06")
			p.click("link", "Voltar para os alunos: 7º A")
			want := []string{"1 Caio Ferraz Média 8,0, 2 faltas 1 anotação", "2 Enzo Cardoso Sem notas, 4 faltas", "3 Júlia Sampaio Sem notas, 2 faltas"}
			if s == desktop {
				want = []string{"1 Caio Ferraz 8,0 2 de 2 1", "2 Enzo Cardoso – 4 de 2", "3 Júlia Sampaio – 2 de 2"}
			}
			p.sees(p.role("region", "Alunos"), "Caio Ferraz")
			if got := p.roster(); !slices.Equal(got, want) {
				t.Errorf("lista: %q", got)
			}
			p.open("/hoje") // aqui e na chamada, nunca
			p.sees(p.Locator("main"), "O seu dia")
			must(t, expectUI.Locator(p.Locator("main")).Not().ToContainText("tiras"))
		})
	}
}

func (p *tab) noteTexts() []string {
	p.t.Helper()
	return texts(p.t, p.Locator(".notes li"))
}

// Na página do aluno: ver como está, anotar, corrigir, mudar o dia, apagar e desfazer.
func TestScreenStudentPage(t *testing.T) {
	t.Parallel()
	for _, s := range []screen{phone, desktop} {
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			m := newMarina(t)
			path := m.notesOf("Caio Ferraz")
			p := newTab(t, s, m.client)
			p.allowErrors = true // o 412 fica na consola
			p.at("2027-06-08 12:00")
			p.open(m.screen("alunos"))
			p.openStudent("Caio Ferraz")
			p.sees(p.Locator(".student-head"), "Número 1 do 7º A")
			p.sees(p.Locator(".student-body"), "Ainda não anotou nada sobre Caio Ferraz.")
			box := p.Locator(map[screen]string{phone: ".standing", desktop: "[aria-labelledby=standing-title]"}[s])
			for _, text := range []string{"2º período", "8,0", "2"} {
				p.sees(box, text)
			}
			must(t, expectUI.Locator(p.role("button", "Editar")).ToHaveCount(0)) // só a coordenação corrige o cadastro

			write := func(kind, text string) {
				if s == phone { // no computador, o formulário está à vista
					p.click("button", "Anotar")
				}
				p.write(kind, text)
			}
			write("Foi bem", "Acertou\ntudo")
			p.click("button", "Salvar a anotação")
			p.closed()
			p.heading("1 anotação")
			write("Conversa", "Sobre a prova")
			p.click("button", "Mudar o dia")
			must(t, p.Locator(".note-day input:visible").Fill("2027-06-02"))
			p.click("button", "Salvar a anotação")
			p.closed()
			p.heading("2 anotações")
			want := []string{"Hoje, 08/06 Foi bem Editar Acertou tudo", "Quarta, 02/06 Conversa Editar Sobre a prova"}
			if got := p.noteTexts(); !slices.Equal(got, want) {
				t.Errorf("anotações: %q", got)
			}

			p.click("button", "Editar a anotação de quarta, 02/06")
			must(t, expectUI.Locator(p.Locator("dialog").GetByRole("button", pw.LocatorGetByRoleOptions{Name: "Conversa"})).ToHaveAttribute("aria-pressed", "true"))
			must(t, p.Locator("dialog").GetByRole("button", pw.LocatorGetByRoleOptions{Name: "Dificuldade"}).Click())
			must(t, p.Locator("dialog textarea").Fill("Trocou os sinais"))
			p.click("button", "Salvar a mudança")
			p.closed()
			p.sees(p.Locator(".notes"), "Trocou os sinais")

			// Noutro aparelho mudou: não grava por cima, e a lista mostra a de lá.
			n := m.notes(path)[1]
			p.click("button", "Editar a anotação de quarta, 02/06")
			call[obj](m.client, "PUT", path+"/"+n.ID, obj{"held_on": n.HeldOn, "kind": n.Kind, "body": "Do outro aparelho", "base": n.Rev}, 200)
			must(t, p.Locator("dialog textarea").Fill("Deste aparelho"))
			p.click("button", "Salvar a mudança")
			p.sees(p.Locator("dialog").GetByRole("alert"), "Esta anotação mudou noutro aparelho.")
			must(t, expectUI.Locator(p.Locator("dialog textarea")).ToHaveValue("Deste aparelho"))
			p.click("button", "Fechar")
			p.sees(p.Locator(".notes"), "Do outro aparelho")

			p.click("button", "Editar a anotação de quarta, 02/06")
			p.click("button", "Apagar")
			p.closed()
			p.heading("1 anotação")
			if n := len(m.notes(path)); n != 1 {
				t.Errorf("ficaram %d", n)
			}
			p.sees(p.Locator(".gone"), "Anotação apagada.")
			p.click("button", "Desfazer")
			p.heading("2 anotações")
			must(t, expectUI.Locator(p.Locator(".gone")).ToHaveCount(0))
			p.open(m.screen("alunos/" + strings.Split(path, "/")[5])) // ficou tudo no servidor
			p.heading("2 anotações")
			if got := p.noteTexts(); len(got) != 2 || !strings.Contains(got[1], "Dificuldade Editar Do outro aparelho") {
				t.Errorf("anotações: %q", got)
			}
		})
	}
}

// Se a resposta se perde a meio, tentar outra vez não faz duas anotações nem perde o texto.
func TestScreenNoteLostAnswer(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	path := m.notesOf("Caio Ferraz")
	p := newTab(t, desktop, m.client)
	p.allowErrors = true
	p.at("2027-06-08 12:00")
	p.open(m.screen("alunos/" + strings.Split(path, "/")[5]))
	p.heading("Caio Ferraz")
	lose := true
	must(t, p.Route("**/notes/*", func(r pw.Route) {
		if !lose {
			_ = r.Continue()
			return
		}
		lose = false
		_, _ = r.Fetch() // chega ao servidor
		_ = r.Abort()
	}))
	p.write("Outro", "Primeira versão")
	p.click("button", "Salvar a anotação")
	p.sees(p.role("region", "Anotar").GetByRole("alert"), "A anotação não foi salva")
	p.fill("O que aconteceu", "Segunda versão")
	p.click("button", "Salvar a anotação")
	p.heading("1 anotação")
	if n := m.notes(path); len(n) != 1 || n[0].Body != "Segunda versão" {
		t.Errorf("anotações: %+v", n)
	}
}

// Sem internet não se anota, e nenhum texto fica no aparelho.
func TestOfflineNotes(t *testing.T) {
	t.Parallel()
	for _, s := range []screen{phone, desktop} {
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			m := newMarina(t)
			path := m.notesOf("Caio Ferraz")
			m.note(path, "2027-06-01", "talk", "Texto guardado antes")
			student := m.screen("alunos/" + strings.Split(path, "/")[5])
			p := prepared(t, s, m.client, "2027-06-08 09:00")
			p.open(student)
			p.sees(p.Locator(".notes"), "Texto guardado antes")
			if s == phone {
				p.click("button", "Anotar")
			}
			p.write("Foi bem", "Texto por enviar")
			p.network(false)
			p.click("button", "Salvar a anotação")
			p.sees(p.Locator(".note-form").Last().GetByRole("alert"), "A anotação não foi salva: por segurança, este texto não fica guardado no aparelho.")
			if all := p.onDevice(); strings.Contains(all, "Texto") || strings.Contains(all, "/notes") || !strings.Contains(all, "Caio Ferraz") {
				t.Errorf("guardado: %s", all)
			}
			p.network(true) // o texto continua na tela
			p.click("button", "Salvar a anotação")
			p.heading("2 anotações")

			p.network(false)
			p.open(student)
			p.sees(p.Locator(".student-body"), "Para ver as anotações e escrever outras, é preciso internet.")
			p.hidden(p.role("button", "Anotar"))
			p.open(m.tuesday())
			p.click("button", "Todo mundo veio")
			p.sees(p.Locator(".noting"), "Para anotar sobre um aluno, é preciso internet.")
			p.hidden(p.role("button", "Anotar sobre um aluno"))
			p.network(true)
			p.back()
			must(t, expectUI.Locator(p.role("button", "Anotar sobre um aluno")).ToBeVisible())
		})
	}
}

// A coordenação abre a mesma página para corrigir o cadastro, sem sinal das anotações;
// o admin só sabe delas ao apagar o aluno.
func TestScreenStudentAdmin(t *testing.T) {
	t.Parallel()
	for _, s := range []screen{phone, desktop} {
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			m := newMarina(t)
			m.note(m.notesOf("Júlia Sampaio"), "2027-06-01", "talk", "Segredo da Marina")
			p := newTab(t, s, m.admin)
			p.allowErrors = true // o 409 fica na consola
			p.at("2027-06-08 12:00")
			p.open(m.screen("alunos"))
			p.openStudent("Júlia Sampaio")
			p.sees(p.Locator(".student-body"), "Ainda sem notas.")
			for _, l := range []pw.Locator{p.Locator("main"), p.Locator("body")} {
				must(t, expectUI.Locator(l).Not().ToContainText("Segredo"))
				must(t, expectUI.Locator(l).Not().ToContainText("notaç"))
			}
			p.click("button", "Editar")
			p.click("button", "Apagar aluno")
			alert := p.Locator("dialog").GetByRole("alert")
			p.sees(alert, "Há anotações de professores sobre este aluno, que só quem as escreveu vê.")
			must(t, expectUI.Locator(alert).Not().ToContainText("Segredo"))
			p.click("button", "Apagar com as anotações")
			p.atPath(m.screen("alunos"))
			p.sees(p.role("region", "Alunos"), "Enzo Cardoso")
			must(t, expectUI.Locator(p.role("region", "Alunos")).Not().ToContainText("Júlia"))

			p.openStudent("Enzo Cardoso") // com faltas e com anotações
			m.note(m.notesOf("Enzo Cardoso"), "2027-06-01", "talk", "Outro segredo")
			p.click("button", "Editar")
			p.click("button", "Apagar aluno")
			p.sees(alert, "Este aluno já tem notas ou faltas. Há anotações de professores")
			p.click("button", "Apagar com tudo")
			p.atPath(m.screen("alunos"))
			if n := countRows(t, "select count(*) from student_notes where author_id = $1", m.me().ID); n != 0 {
				t.Errorf("ficaram %d anotações", n)
			}
			p.open(m.screen("alunos/" + randomID()))
			p.sees(p.Locator("main"), "Este aluno não está nesta turma.")
		})
	}
}
