//go:build e2e

package e2e

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"mime"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	pw "github.com/mxschmitt/playwright-go"
)

type examRow struct {
	ID, Topic, Rev string
	HeldOn         *string `json:"held_on"`
	MaxScore       int     `json:"max_score"`
	AssessmentID   *string `json:"assessment_id"`
	GradedOn       *string `json:"graded_on"`
	GradedMax      *int    `json:"graded_max"`
	Questions      []struct {
		Kind, Text, Answer, Solution string
		Points, Lines                int
		Options                      []struct {
			Text, Pair, Mistake string
			Right               bool
		}
	}
}

type examSummary struct {
	ID, Topic, Subject string
	ClassName          string  `json:"class_name"`
	MaxScore           int     `json:"max_score"`
	AssessmentID       *string `json:"assessment_id"`
	Questions, Points  int
}

func fiveQuestions() []obj {
	return []obj{
		{"kind": "choice", "points": 150, "text": "Qual destas frações é equivalente a 2/3?", "solution": "Multiplicar 2 e 3 por 2.", "options": []obj{
			{"text": "3/4", "mistake": "Somou 1 em cima e embaixo"}, {"text": "4/6", "right": true}, {"text": "2/6", "mistake": "Só multiplicou embaixo"}, {"text": "4/3"}}},
		{"kind": "tf", "points": 150, "text": "Marque V nas frases verdadeiras e F nas falsas.", "options": []obj{
			{"text": "1/2 é igual a 4/8", "right": true}, {"text": "3/5 é igual a 6/15"}, {"text": "10/20 é igual a 1/2", "right": true}}},
		{"kind": "fill", "points": 150, "text": "Três quartos é o mesmo que ___ doze avos.", "answer": "Nove"},
		{"kind": "match", "points": 150, "text": "Ligue cada fração à sua equivalente.", "options": []obj{
			{"text": "1/2", "pair": "5/10"}, {"text": "1/3", "pair": "3/9"}, {"text": "3/4", "pair": "6/8"}}},
		{"kind": "open", "points": 400, "text": "Ana comeu 2/8 de uma pizza e Bruno comeu 1/4.\nQuem comeu mais?", "answer": "Os dois comeram o mesmo.", "lines": 4},
	}
}

func fractionExam() obj {
	return obj{"topic": "Frações equivalentes", "held_on": "2027-06-15", "max_score": 1000, "questions": fiveQuestions()}
}

// exam grava uma prova na matéria do caminho e devolve o ID e o rev.
func (m marina) exam(course string, in obj) (examID, rev string) {
	m.t.Helper()
	examID = randomID()
	return examID, call[obj](m.client, "PUT", course+"/exams/"+examID, in, 200)["rev"].(string)
}

func (m marina) readExam(examID string) examRow {
	m.t.Helper()
	return call[examRow](m.client, "GET", m.school+"/exams/"+examID, nil, 200)
}

func (m marina) terms() string {
	m.t.Helper()
	terms := call[[]obj](m.client, "GET", m.school+"/terms", nil, 200)
	for _, t := range terms {
		if t["number"] == float64(2) {
			return id(t)
		}
	}
	m.t.Fatal("falta o 2º bimestre")
	return ""
}

// question é um campo da questão aberta. As outras continuam na página, escondidas.
func (p *tab) question(label string) pw.Locator {
	return p.Locator(".question-fields:visible").GetByLabel(label, pw.LocatorGetByLabelOptions{Exact: pw.Bool(true)})
}

// word descarrega um documento e devolve o nome dele e os parágrafos com texto.
func (c *client) word(path string) (name string, out []string) {
	c.t.Helper()
	resp, err := c.http.Get(baseURL + path)
	must(c.t, err)
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	must(c.t, err)
	if resp.StatusCode != http.StatusOK {
		c.t.Fatalf("%s: %d", path, resp.StatusCode)
	}
	_, params, err := mime.ParseMediaType(resp.Header.Get("Content-Disposition"))
	must(c.t, err)
	return params["filename"], wordLines(c.t, data)
}

func wordLines(t *testing.T, data []byte) (out []string) {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	must(t, err)
	f, err := z.Open("word/document.xml")
	must(t, err)
	d := xml.NewDecoder(f)
	var line strings.Builder
	for {
		token, err := d.Token()
		if err == io.EOF {
			return out
		}
		must(t, err)
		switch e := token.(type) {
		case xml.CharData:
			line.Write(e)
		case xml.StartElement:
			if e.Name.Local == "tab" || e.Name.Local == "br" {
				line.WriteByte(' ')
			}
		case xml.EndElement:
			switch e.Name.Local {
			case "pPr": // as paragens não são texto
				line.Reset()
			case "p":
				if s := strings.Join(strings.Fields(line.String()), " "); s != "" {
					out = append(out, s)
				}
				line.Reset()
			}
		}
	}
}

func TestExams(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	examID, rev := m.exam(m.maths, fractionExam())
	path := m.maths + "/exams/" + examID
	if again := call[obj](m.client, "PUT", path, fractionExam(), 200)["rev"]; again != rev { // o pedido repetiu-se
		t.Errorf("repetir mudou a prova: %v, %s", again, rev)
	}
	call[obj](m.client, "PUT", path, with(fractionExam(), "topic", "Outro"), 412)
	next := call[obj](m.client, "PUT", path, with(with(fractionExam(), "topic", "Outro"), "base", rev), 200)["rev"]
	call[obj](m.client, "PUT", path, with(with(fractionExam(), "topic", "Velho"), "base", rev), 412)
	call[obj](m.client, "PUT", m.algebra+"/exams/"+examID, with(fractionExam(), "base", next), 412) // não muda de matéria
	e := m.readExam(examID)
	if e.Topic != "Outro" || *e.HeldOn != "2027-06-15" || len(e.Questions) != 5 || !e.Questions[0].Options[1].Right || e.Questions[4].Lines != 4 {
		t.Errorf("prova: %+v", e)
	}
	m.exam(m.algebra, obj{"topic": "Sem dia", "held_on": nil, "max_score": 500, "questions": []obj{}})

	if l := call[[]examSummary](m.client, "GET", m.maths+"/exams", nil, 200); len(l) != 1 || l[0].Questions != 5 || l[0].Points != 1000 || l[0].ClassName != "7º A" {
		t.Errorf("provas da matéria: %+v", l)
	}
	if l := call[[]examSummary](m.client, "GET", m.school+"/exams", nil, 200); len(l) != 2 || l[0].Topic != "Sem dia" || l[0].Points != 0 {
		t.Errorf("provas da professora: %+v", l)
	}

	for name, bad := range map[string]obj{
		"sem assunto": with(fractionExam(), "topic", " "), "sem valor": with(fractionExam(), "max_score", 0),
		"tipo": with(fractionExam(), "questions", []obj{{"kind": "x", "points": 100}}), "sem pontos": with(fractionExam(), "questions", []obj{{"kind": "fill"}}),
		"duas certas": with(fractionExam(), "questions", []obj{{"kind": "choice", "points": 100, "options": []obj{{"text": "a", "right": true}, {"text": "b", "right": true}}}}),
	} {
		t.Run(name, func(t *testing.T) { call[obj](m.client, "PUT", m.maths+"/exams/"+randomID(), bad, 422) })
	}

	call[obj](m.client, "GET", m.school+"/exams/"+examID+"/outro.docx", nil, 404)
	call[obj](m.client, "DELETE", m.school+"/exams/"+examID, nil, 204)
	call[obj](m.client, "DELETE", m.school+"/exams/"+examID, nil, 404)
	call[obj](m.client, "GET", m.school+"/exams/"+examID, nil, 404)
}

// Pôr a prova nas notas cria uma coluna, e só uma. Apagá-la lá solta a prova.
func TestExamGrades(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	examID, _ := m.exam(m.maths, fractionExam())
	grades := m.school + "/exams/" + examID + "/grades"
	call[obj](m.client, "PUT", grades, obj{"term_id": m.terms(), "weight": 0}, 422)
	call[obj](m.client, "PUT", grades, obj{"term_id": randomID(), "weight": 1}, 422)
	columns := func() (out []obj) {
		for _, a := range call[[]obj](m.client, "GET", m.maths+"/assessments", nil, 200) {
			if a["title"] == "Frações equivalentes" {
				out = append(out, a)
			}
		}
		return out
	}
	first := call[obj](m.client, "PUT", grades, obj{"term_id": m.terms(), "weight": 3}, 200)["assessment_id"]
	if again := call[obj](m.client, "PUT", grades, obj{"term_id": m.terms(), "weight": 5}, 200)["assessment_id"]; again != first {
		t.Errorf("repetir fez outra coluna: %v, %v", first, again)
	}
	if c := columns(); len(c) != 1 || c[0]["weight"] != float64(3) || c[0]["held_on"] != "2027-06-15" || c[0]["max_score"] != float64(1000) {
		t.Errorf("colunas: %v", c)
	}
	call[obj](m.client, "DELETE", m.school+"/assessments/"+first.(string), nil, 204)
	if e := m.readExam(examID); e.AssessmentID != nil || len(e.Questions) != 5 {
		t.Errorf("a prova depois de apagar a coluna: %+v", e)
	}
	call[obj](m.client, "PUT", grades, obj{"term_id": m.terms(), "weight": 1}, 200)
	call[obj](m.client, "DELETE", m.school+"/exams/"+examID, nil, 204)
	if c := columns(); len(c) != 1 {
		t.Errorf("apagar a prova mexeu nas notas: %v", c)
	}
}

// A coordenação lê e não escreve; outro professor nem vê.
func TestExamPermissions(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	bruno := invite(t, m.admin, m.school, newEmail(), "teacher")
	examID, rev := m.exam(m.maths, fractionExam())
	one, put := m.school+"/exams/"+examID, m.maths+"/exams/"+examID
	grades := obj{"term_id": m.terms(), "weight": 1}

	if l := call[[]examSummary](m.admin, "GET", m.maths+"/exams", nil, 200); len(l) != 1 {
		t.Errorf("a gestão vê %d provas", len(l))
	}
	if l := call[[]examSummary](m.admin, "GET", m.school+"/exams", nil, 200); len(l) != 0 { // não dá aulas: nada para copiar
		t.Errorf("para copiar, a gestão vê %d", len(l))
	}
	m.admin.word(one + "/gabarito.docx")
	call[obj](m.admin, "PUT", put, with(fractionExam(), "base", rev), 403)
	call[obj](m.admin, "PUT", m.maths+"/exams/"+randomID(), fractionExam(), 403)
	call[obj](m.admin, "PUT", one+"/grades", grades, 403)
	call[obj](m.admin, "DELETE", one, nil, 403)
	for _, path := range []string{one, one + "/prova.docx", m.maths + "/exams"} {
		call[obj](bruno, "GET", path, nil, 404)
	}
	call[obj](bruno, "PUT", put, fractionExam(), 404)
	call[obj](bruno, "PUT", one+"/grades", grades, 404)
	call[obj](bruno, "DELETE", one, nil, 404)

	for _, s := range []screen{phone, desktop} { // a tela da coordenação só mostra
		p := newTab(t, s, m.admin)
		p.at("2027-06-08 07:10")
		p.open(m.screen("provas"))
		must(t, expectUI.Locator(p.role("button", "Criar uma prova")).ToHaveCount(0))
		must(t, p.role("region", "Por aplicar").GetByRole("link").Click())
		p.heading("Frações equivalentes")
		p.sees(p.Locator(".paper"), "Qual destas frações")
		p.sees(p.role("link", "Baixar Gabarito"), "Baixar")
		must(t, expectUI.Locator(p.GetByRole("textbox")).ToHaveCount(0))
		must(t, expectUI.Locator(p.role("button", "Salvar a prova")).ToHaveCount(0))
	}
}

// Do cartão da turma à prova no Word e nas notas, com os cinco tipos de questão.
func TestScreenExam(t *testing.T) {
	t.Parallel()
	for _, s := range []screen{phone, desktop} {
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			m := newMarina(t)
			p := newTab(t, s, m.client)
			p.at("2027-06-08 07:10")
			p.open("/turmas")
			must(t, p.role("article", "7º A, Matemática").GetByRole("link", pw.LocatorGetByRoleOptions{Name: "Provas"}).Click())
			p.sees(p.role("region", "Por aplicar"), "Nenhuma.")
			p.click("button", "Criar uma prova")
			must(t, expectUI.Locator(p.role("button", "Escreva o assunto")).ToBeDisabled())
			must(t, p.field("Assunto").Fill("Frações equivalentes"))
			if got, err := p.field("Dia da prova").InputValue(); err != nil || got <= "2027-06-08" {
				t.Errorf("dia proposto: %q, %v", got, err)
			}
			_, err := p.field("Dia da prova").SelectOption(pw.SelectOptionValues{Values: &[]string{"outro"}})
			must(t, err)
			must(t, p.field("Qual dia").Fill("2027-06-15"))
			p.click("button", "Criar e escrever as questões")
			p.heading("Frações equivalentes")
			sum := p.Locator(".sum")
			p.sees(sum, "0 de 10 pontos Faltam 10 pontos")

			add := func(kind string) {
				p.click("button", "Adicionar questão")
				must(t, p.Locator("dialog").GetByRole("button").Filter(pw.LocatorFilterOptions{HasText: kind}).Click())
				p.closed()
			}
			fill := func(label, text string) { must(t, p.question(label).Fill(text)) }
			less := func(n string, times int) {
				for range times {
					p.click("button", "Menos meio ponto na questão "+n)
				}
			}
			add("Múltipla escolha")
			must(t, expectUI.Locator(p.question("Enunciado")).ToBeFocused())
			less("1", 17)
			fill("Enunciado", "Qual destas frações é equivalente a 2/3?")
			for letter, text := range map[string]string{"A": "3/4", "B": "4/6", "C": "2/6"} {
				fill("Alternativa "+letter, text)
			}
			p.click("button", "A resposta certa é a B")
			must(t, expectUI.Locator(p.role("button", "A resposta certa é a B")).ToHaveAttribute("aria-pressed", "true"))
			must(t, p.GetByRole("button").Filter(pw.LocatorFilterOptions{HasText: "Resolução e erros comuns"}).Click())
			fill("Resolução", "Multiplicar 2 e 3 por 2.")
			fill("O que errou quem marcou A", "Somou 1 em cima e embaixo")
			p.sees(sum, "1,5 de 10 pontos Faltam 8,5 pontos")

			add("Verdadeiro ou falso")
			less("2", 14)
			fill("Frase 1", "1/2 é igual a 4/8")
			fill("Frase 2", "3/5 é igual a 6/15")
			p.click("button", "Frase 2: verdadeira, mudar para falsa")

			add("Completar")
			less("3", 11)
			fill("Frase, com ___ no lugar do que falta", "Três quartos é o mesmo que ___ doze avos.")
			fill("O que falta", "Nove")

			add("Associar")
			less("4", 8)
			for label, text := range map[string]string{"Esquerda 1": "1/2", "Direita 1": "5/10", "Esquerda 2": "1/3"} {
				fill(label, text)
			}

			add("Aberta") // fica com os pontos que sobram
			p.sees(sum, "10 de 10 pontos Fecha a prova")
			less("5", 2)
			fill("Enunciado", "Quem comeu mais? Explique.")
			p.click("button", "Menos uma linha")
			p.click("button", "Subir a questão 5")
			must(t, expectUI.Locator(p.role("button", "Subir a questão 4")).ToBeFocused())
			p.sees(sum, "9 de 10 pontos Falta 1 ponto")

			p.click("button", "Salvar a prova")
			p.heading("Prova salva")
			dialog := p.Locator("dialog")
			p.sees(dialog, "Falta 1 ponto. Falta acabar a questão 5. Pode baixar assim e acertar depois.")
			download, err := p.ExpectDownload(func() error { return p.role("link", "Baixar Prova").Click() })
			must(t, err)
			if name := download.SuggestedFilename(); name != "Prova - Frações equivalentes - 7º A.docx" {
				t.Errorf("nome do arquivo: %q", name)
			}
			file, err := download.Path()
			must(t, err)
			data, err := os.ReadFile(file)
			must(t, err)
			if got := wordLines(t, data); len(got) < 8 || got[0] != "Colégio Exemplo Versão A" || got[1] != "Matemática, 7º A, 15/06/2027" || got[6] != "(B) 4/6" || got[7] != "(C) 2/6" || !strings.HasPrefix(got[8], "2. Marque V") {
				t.Errorf("no Word: %q", got)
			}
			p.sees(dialog, "Cria a coluna desta prova nas notas do 2º período, em 15/06, valendo 10.")
			must(t, p.field("Peso").Fill("3"))
			p.click("button", "Pôr nas notas")
			p.sees(dialog, "A prova já está nas notas.")
			p.click("link", "Abrir notas")
			p.sees(p.Locator("main"), "Frações equivalentes")

			// Ficou tudo guardado, e a lista diz o que falta.
			p.open(m.screen("provas"))
			next := p.role("region", "Por aplicar").GetByRole("listitem")
			p.sees(next, "Frações equivalentes")
			if got := texts(t, next); len(got) != 1 || got[0] != "Terça, 15/06 Frações equivalentes 5 questões, vale 10, já está nas notas Falta 1 ponto Abrir" {
				t.Errorf("lista: %q", got)
			}
			must(t, next.GetByRole("link").Click())
			must(t, expectUI.Locator(p.question("O que errou quem marcou A")).ToHaveValue("Somou 1 em cima e embaixo"))
			must(t, expectUI.Locator(p.question("Alternativa D")).ToHaveCount(0)) // ficou vazia
			e := call[[]examSummary](m.client, "GET", m.maths+"/exams", nil, 200)[0]
			kinds := []string{}
			for _, q := range m.readExam(e.ID).Questions {
				kinds = append(kinds, q.Kind)
			}
			if !slices.Equal(kinds, []string{"choice", "tf", "fill", "open", "match"}) {
				t.Errorf("ordem: %v", kinds)
			}

			// O dia passa: vai para as já aplicadas.
			p.at("2027-06-16 07:10")
			p.open(m.screen("provas"))
			p.sees(p.role("region", "Já aplicadas"), "Frações equivalentes")
		})
	}
}

// O que se vê no papel é o que sai no Word, linha a linha, nas três folhas.
func TestScreenExamPaper(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	odd := append(fiveQuestions(),
		obj{"kind": "choice", "points": 25, "text": "a < b & \"c\"?", "options": []obj{{"text": "Sim", "right": true}, {"text": "Não"}, {"text": "Nenhuma das anteriores"}}},
		obj{"kind": "match", "points": 200, "text": "Dois pares", "options": []obj{{"text": "a", "pair": "1"}, {"text": "b"}}},
		obj{"kind": "tf", "points": 1050, "text": "Só uma", "options": []obj{{"text": "x"}}},
		obj{"kind": "choice", "points": 100, "text": "", "options": []obj{}},
		obj{"kind": "fill", "points": 100, "text": "Uma ___ e outra ______.", "answer": "a, b", "solution": "Fácil."})
	private := call[[]obj](m.client, "GET", m.personal+"/courses", nil, 200)[0]
	for _, c := range []struct {
		space, course string
		questions     []obj
	}{{m.school, m.mathsID, fiveQuestions()}, {m.school, m.mathsID, odd}, {m.personal, id(private), odd[:2]}, {m.school, m.mathsID, []obj{}}} {
		examID, _ := m.exam(c.space+"/courses/"+c.course, with(fractionExam(), "questions", c.questions))
		p := newTab(t, desktop, m.client)
		p.at("2027-06-08 07:10")
		p.open("/espacos/" + strings.TrimPrefix(c.space, "/api/workspaces/") + "/materias/" + c.course + "/provas/" + examID)
		for name, file := range map[string]string{"Prova": "prova", "Versão B": "versao-b", "Gabarito": "gabarito"} {
			p.click("button", name)
			_, want := m.word(c.space + "/exams/" + examID + "/" + file + ".docx")
			if got := texts(t, p.Locator(".paper p")); !slices.Equal(got, want) {
				t.Errorf("%s com %d questões:\nna tela %q\nno Word %q", name, len(c.questions), got, want)
			}
		}
	}
}

// Copiar de outra turma, mudar os dados, dois aparelhos, e apagar.
func TestScreenExamEdit(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	m.exam(m.algebra, with(fractionExam(), "topic", "Frações do 8º"))
	p := newTab(t, phone, m.client)
	p.at("2027-06-08 07:10")
	p.open(m.screen("provas"))
	p.click("button", "Criar uma prova")
	must(t, p.field("Assunto").Fill("Cópia"))
	must(t, p.field("Vale").Fill("abc"))
	_, err := p.field("Dia da prova").SelectOption(pw.SelectOptionValues{Labels: &[]string{"Ainda não sei"}})
	must(t, err)
	_, err = p.field("Questões").SelectOption(pw.SelectOptionValues{Labels: &[]string{"Copiar de Frações do 8º, 8º B"}})
	must(t, err)
	p.click("button", "Criar e escrever as questões")
	p.sees(p.Locator("dialog").GetByRole("alert"), "use um número maior que zero")
	must(t, p.field("Vale").Fill("12,5"))
	p.click("button", "Criar e escrever as questões")
	p.heading("Cópia")
	p.sees(p.Locator(".exam-bar"), "7º A, ainda sem dia, vale 12,5")
	p.sees(p.Locator(".sum"), "10 de 12,5 pontos Faltam 2,5 pontos")
	must(t, expectUI.Locator(p.Locator(".questions > li")).ToHaveCount(5))

	p.click("button", "Dados")
	must(t, p.field("Assunto").Fill("Frações"))
	must(t, p.field("Vale").Fill("8"))
	p.click("button", "Salvar os dados")
	p.closed()
	p.heading("Frações")
	p.sees(p.Locator(".sum"), "10 de 8 pontos Passa 2 pontos")

	// Outro aparelho muda-a: o primeiro Salvar avisa, o segundo fica com o que está aqui.
	e := call[[]examSummary](m.client, "GET", m.maths+"/exams", nil, 200)[0]
	other := fractionExam()
	call[obj](m.client, "PUT", m.maths+"/exams/"+e.ID, with(other, "base", m.readExam(e.ID).Rev), 200)
	p.allowErrors = true
	p.click("button", "Tirar a questão 1")
	must(t, expectUI.Locator(p.role("button", "Adicionar questão")).ToBeFocused())
	p.click("button", "Salvar a prova")
	p.sees(p.GetByRole("alert"), "Esta prova mudou em outro aparelho.")
	p.click("button", "Salvar a prova")
	p.heading("Prova salva")
	p.sees(p.Locator("dialog"), "Passa 0,5 ponto.")
	if got := m.readExam(e.ID); got.Topic != "Frações" || len(got.Questions) != 4 {
		t.Errorf("ficou %q com %d questões", got.Topic, len(got.Questions))
	}
	p.click("button", "Fechar")
	p.closed()

	// Sair com mudanças por salvar pergunta primeiro.
	asked := make(chan string, 1)
	p.OnDialog(func(d pw.Dialog) {
		asked <- d.Type()
		_ = d.Dismiss()
	})
	must(t, p.Locator(".question-line:visible").First().Click())
	p.click("button", "Mais meio ponto na questão 1")
	must(t, p.role("link", "Voltar para as provas").Click())
	if kind := <-asked; kind != "beforeunload" {
		t.Errorf("perguntou com %q", kind)
	}

	p.click("button", "Dados")
	p.click("button", "Apagar a prova")
	p.click("button", "Apagar mesmo esta prova")
	p.sees(p.role("region", "Por aplicar"), "Nenhuma.")
	call[obj](m.client, "GET", m.school+"/exams/"+e.ID, nil, 404)
}
