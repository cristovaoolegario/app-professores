//go:build e2e

package e2e

import (
	"slices"
	"strings"
	"testing"

	pw "github.com/mxschmitt/playwright-go"
)

// A turma, a matéria e os alunos entram juntos, ou não entra nada.
func TestCreateClassAtOnce(t *testing.T) {
	t.Parallel()
	c := signIn(t, newEmail())
	ws := c.personal()
	in := func(students []string, subject string) obj {
		return obj{"school_year": 2027, "name": "7º A", "students": students, "course": obj{"subject": subject}}
	}
	call[obj](c, "POST", ws+"/classes", in([]string{"Alice", " "}, "Matemática"), 422)
	call[obj](c, "POST", ws+"/classes", in([]string{"Alice"}, " "), 422)
	call[obj](c, "POST", ws+"/classes", in(slices.Repeat([]string{"Aluno"}, 201), "Matemática"), 422)
	if got := call[[]obj](c, "GET", ws+"/classes", nil, 200); len(got) != 0 {
		t.Fatalf("ficou uma turma pela metade: %v", got)
	}
	created := call[obj](c, "POST", ws+"/classes", in([]string{"Alice", "Beatriz"}, "Matemática"), 201)
	courses := call[[]obj](c, "GET", ws+"/courses", nil, 200)
	if len(courses) != 1 || courses[0]["id"] != created["course_id"] || courses[0]["students"] != 2.0 {
		t.Errorf("matérias: %v", courses)
	}

	// Quem saiu já não conta; quem não tem diário pode ser apagado, quem tem não.
	students := call[[]obj](c, "GET", ws+"/classes/"+id(created)+"/students", nil, 200)
	call[obj](c, "PATCH", ws+"/classes/"+id(created)+"/students/"+id(students[1]), obj{"left_on": "2027-03-01"}, 200)
	if got := call[[]obj](c, "GET", ws+"/courses", nil, 200)[0]["students"]; got != 1.0 {
		t.Errorf("alunos depois da saída: %v", got)
	}
	lesson := id(call[obj](c, "POST", ws+"/courses/"+created["course_id"].(string)+"/lessons", obj{"held_on": "2027-02-02", "starts_at": "07:30"}, 201))
	call[obj](c, "PUT", ws+"/lessons/"+lesson+"/attendance", obj{"marks": obj{id(students[0]): "absent"}}, 200)
	call[obj](c, "DELETE", ws+"/students/"+id(students[0])+"?unused=true", nil, 409)
	call[obj](c, "DELETE", ws+"/students/"+id(students[1])+"?unused=true", nil, 204)
}

func TestPutTerms(t *testing.T) {
	t.Parallel()
	admin, ws := createSchool(t, "Colégio Exemplo")
	teacher := invite(t, admin, ws, newEmail(), "teacher")
	terms := func(dates ...string) (out []obj) {
		for i := 0; i < len(dates); i += 2 {
			out = append(out, obj{"starts_on": dates[i], "ends_on": dates[i+1]})
		}
		return out
	}
	three := terms("2027-02-01", "2027-05-07", "2027-05-10", "2027-08-27", "2027-08-30", "2027-12-10")
	call[obj](teacher, "PUT", ws+"/terms/2027", three, 403)
	call[obj](admin, "PUT", ws+"/terms/1", three, 404)
	call[obj](admin, "PUT", ws+"/terms/2027", []obj{}, 422)
	call[obj](admin, "PUT", ws+"/terms/2027", terms("2027-02-01", "2027-05-07", "2027-05-07", "2027-08-27"), 422) // sobrepostos
	call[obj](admin, "PUT", ws+"/terms/2027", terms("2027-05-07", "2027-02-01"), 422)
	call[obj](admin, "PUT", ws+"/terms/2027", []obj{{"starts_on": "2027-02-01"}}, 422)
	if got := call[[]obj](admin, "GET", ws+"/terms", nil, 200); len(got) != 0 {
		t.Fatalf("um pedido recusado deixou períodos: %v", got)
	}
	first := call[[]obj](admin, "PUT", ws+"/terms/2027", three, 200)

	// Mudar as datas mantém os períodos, e com eles as avaliações.
	class := call[obj](admin, "POST", ws+"/classes", obj{"school_year": 2027, "name": "7º A", "course": obj{"subject": "Artes"}}, 201)
	call[obj](admin, "POST", ws+"/courses/"+class["course_id"].(string)+"/assessments",
		obj{"term_id": id(first[2]), "title": "Prova", "held_on": "2027-11-01"}, 201)
	three[0]["starts_on"] = "2027-02-08"
	again := call[[]obj](admin, "PUT", ws+"/terms/2027", three, 200)
	if len(again) != 3 || id(again[0]) != id(first[0]) || again[0]["starts_on"] != "2027-02-08" {
		t.Errorf("períodos: %v", again)
	}
	// Um período com avaliações não desaparece, e as datas pedidas também não entram.
	call[obj](admin, "PUT", ws+"/terms/2027", terms("2027-03-01", "2027-07-02", "2027-07-26", "2027-12-10"), 409)
	if got := call[[]obj](admin, "GET", ws+"/terms", nil, 200); len(got) != 3 || got[0]["starts_on"] != "2027-02-08" {
		t.Errorf("períodos depois da recusa: %v", got)
	}
}

func (p *tab) fill(field, value string) {
	p.t.Helper()
	if err := p.field(field).Fill(value); err != nil {
		p.t.Fatalf("preencher %q: %v", field, err)
	}
}

func (p *tab) choose(field, option string) {
	p.t.Helper()
	if _, err := p.field(field).SelectOption(pw.SelectOptionValues{Labels: &[]string{option}}); err != nil {
		p.t.Fatalf("escolher %q em %q: %v", option, field, err)
	}
}

// closed espera que o painel feche: o pedido foi aceite e a tela atualizada.
func (p *tab) closed() {
	p.t.Helper()
	if err := expectUI.Locator(p.Locator("dialog")).ToHaveCount(0); err != nil {
		text, _ := p.Locator("dialog").InnerText()
		p.t.Fatalf("o painel não fechou: %v\n%s", err, text)
	}
}

// O caminho de quem começa sozinho: da conta vazia à primeira chamada e à
// primeira avaliação, sem mais ninguém e sem a API.
func TestScreenFirstClass(t *testing.T) {
	t.Parallel()
	for _, s := range []screen{phone, desktop} {
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			c := signIn(t, newEmail())
			p := newTab(t, s, c)
			p.at("2027-06-08 07:10")
			p.open("/hoje")
			p.click("link", "Criar a primeira turma")
			p.atPath("/turmas")
			p.sees(p.Locator(".groups-head"), "Ainda não tem turmas.")

			p.click("button", "Adicionar turma ou aluno particular")
			p.choose("Onde", "Outra escola")
			p.hidden(p.field("Turma"))
			must(t, expectUI.Locator(p.field("Onde")).ToBeVisible())
			p.value(p.field("Ano letivo"), "2027")
			p.fill("Nome da turma ou do aluno", "7º A")
			p.fill("Nome da escola", "Colégio Exemplo")
			p.fill("Matéria", "Matemática")
			p.fill("Horas-aula no ano", "160")
			p.fill("Alunos, um por linha", "1. Alice Moreira\n2\tBeatriz  Nunes\n\n03 - Caio Ferraz\n")
			p.sees(p.Locator("dialog [role=status]"), "3 alunos")
			p.click("button", "Adicionar")

			p.heading(map[bool]string{true: "Alunos: 7º A", false: "7º A"}[s == phone])
			p.sees(p.Locator(".course"), "Matemática, Colégio Exemplo")
			if got := p.roster(); !slices.Equal(got,
				[]string{"1 Alice Moreira " + none[s], "2 Beatriz Nunes " + none[s], "3 Caio Ferraz " + none[s]}) {
				t.Errorf("alunos: %q", got)
			}

			p.click("button", "Adicionar horário")
			p.choose("Dia", "Terça")
			p.fill("Começa", "07:30")
			p.fill("Acaba", "09:10")
			p.value(p.field("Vale desde"), "2027-06-08")
			p.click("button", "Adicionar")
			p.closed()
			p.sees(p.role("region", "Horário"), "Terça, 7:30 às 9:10")

			p.open("/hoje")
			p.click("link", "Fazer a chamada")
			p.sees(p.Locator("main"), "Alice Moreira")

			p.open("/turmas")
			p.click("link", "Notas")
			p.sees(p.Locator("main"), "Ainda não há bimestres nem trimestres em 2027.")
			p.click("button", "Definir bimestres")
			must(t, expectUI.Locator(p.Locator("dialog fieldset")).ToHaveCount(4))
			p.choose("Como o ano se divide", "3 trimestres")
			must(t, expectUI.Locator(p.Locator("dialog fieldset")).ToHaveCount(3))
			p.click("button", "Salvar")
			p.sees(p.Locator("main"), "neste trimestre")
			var school string
			for _, w := range c.me().Workspaces {
				if w.Kind == "own_school" {
					school = "/api/workspaces/" + w.ID
				}
			}
			if got := call[[]obj](c, "GET", school+"/terms", nil, 200); len(got) != 3 || got[0]["school_year"] != 2027.0 {
				t.Errorf("períodos: %v", got)
			}
		})
	}
}

// Uma aula particular é uma turma de um aluno, com o nome dele.
func TestScreenPrivateStudent(t *testing.T) {
	t.Parallel()
	c := signIn(t, newEmail())
	p := newTab(t, desktop, c)
	p.at("2027-12-08 07:10")
	p.open("/turmas")
	p.click("button", "Adicionar turma ou aluno particular")
	p.choose("Onde", "Aula particular")
	p.value(p.field("Ano letivo"), "2028") // em dezembro prepara-se o ano seguinte
	p.fill("Ano letivo", "2027")
	p.fill("Nome da turma ou do aluno", "Lia")
	p.fill("Matéria", "Reforço")
	p.click("button", "Adicionar")
	p.sees(p.Locator(".course"), "Reforço, Aula particular")
	p.sees(p.role("region", "Alunos"), "Lia")
	p.click("link", "Turmas")
	p.sees(p.Locator(".groups-head"), "1 aula particular.")
	p.sees(p.role("article", "Lia, Reforço"), "Falta o horário")
}

func TestScreenClasses(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	for _, s := range []screen{phone, desktop} {
		t.Run(s.name, func(t *testing.T) {
			p := newTab(t, s, m.client)
			p.at("2027-06-08 07:10")
			p.open("/turmas")
			p.sees(p.Locator(".groups-head"), "2 turmas, 6 alunos e 1 aula particular.")
			want := []string{
				"7º A Hoje, 7:30 Matemática, 3 alunos Faltam 2 notas: Prova bimestral Chamada Notas Alunos Aulas Provas Pareceres",
				"8º B Hoje, 9:30 Álgebra, 3 alunos Chamada de ontem por fazer Chamada Notas Alunos Aulas Provas Pareceres",
				"Lia Hoje, 16:30 Reforço, 3 alunos Chamada Notas Alunos Aulas Provas",
			}
			if s == desktop {
				want = []string{
					"7º A Próxima aula Hoje, 7:30 Colégio Exemplo Matemática, 3 alunos Ninguém abaixo de 6,0 no 2º período Faltam 2 notas: Prova bimestral Chamada Notas Alunos Aulas Provas Pareceres",
					"8º B Próxima aula Hoje, 9:30 Colégio Exemplo Álgebra, 3 alunos Chamada de ontem por fazer Chamada Notas Alunos Aulas Provas Pareceres",
					"Lia Próxima aula Hoje, 16:30 Aula particular Reforço, 3 alunos Tudo em dia Chamada Notas Alunos Aulas Provas",
				}
			}
			if got := texts(t, p.GetByRole("article")); !slices.Equal(got, want) {
				t.Errorf("cartões: %q", got)
			}
			p.hidden(p.GetByText("História"))
			p.sees(p.Locator("main"), "Nas escolas, quem cadastra turmas e alunos é a coordenação.")
			must(t, p.role("article", "7º A, Matemática").GetByRole("link", pw.LocatorGetByRoleOptions{Name: "Notas"}).Click())
			p.atPath(m.screen("notas"))
		})
	}

	// Depois da aula, a seguinte é noutro dia.
	p := newTab(t, phone, m.client)
	p.at("2027-06-08 12:00")
	p.open("/turmas")
	p.sees(p.role("article", "7º A, Matemática"), "Quinta, 7:30")
	p.sees(p.role("article", "8º B, Álgebra"), "Segunda, 9:30")
}

// A professora vê a turma da escola, mas só mexe no horário dela.
func TestScreenStudentsTeacher(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	p := newTab(t, phone, m.client)
	p.at("2027-06-08 07:10")
	p.open(m.screen("alunos"))
	p.heading("Alunos: 7º A")
	p.sees(p.role("region", "Alunos"), "Enzo Cardoso")
	for _, name := range []string{"Adicionar alunos", "Editar turma", "Editar"} {
		must(t, expectUI.Locator(p.role("button", name)).ToHaveCount(0))
	}

	// Muda a hora, choca com outra aula e por fim apaga.
	p.click("button", "Editar Terça, 7:30 às 9:10")
	p.choose("Dia", "Quinta")
	p.allowErrors = true // o 409 fica na consola
	p.click("button", "Salvar")
	p.sees(p.Locator("dialog").GetByRole("alert"), "Esta matéria já tem uma aula nessa hora.")
	p.choose("Dia", "Sexta")
	p.click("button", "Salvar")
	p.closed()
	p.click("button", "Editar Sexta, 7:30 às 9:10")
	p.click("button", "Apagar horário")
	p.closed()
	if got := texts(t, p.role("region", "Horário").GetByRole("listitem")); !slices.Equal(got, []string{"Quinta, 7:30 às 9:10 Editar"}) {
		t.Errorf("horário: %q", got)
	}

	// Uma matéria que não é dela não abre.
	p.open(strings.Replace(m.screen("alunos"), m.mathsID, "00000000-0000-0000-0000-000000000000", 1))
	p.sees(p.Locator("main"), "Esta turma não existe, ou não tem acesso a ela.")
}

func TestScreenEditClass(t *testing.T) {
	t.Parallel()
	c := signIn(t, newEmail())
	ws := c.personal()
	class := call[obj](c, "POST", ws+"/classes", obj{"school_year": 2027, "name": "7º A", "school_name": "Colégio Exemplo",
		"course": obj{"subject": "Matemática"}, "students": []string{"Alice Moreira", "Beatriz Nunes", "Caio Feraz"}}, 201)
	course := class["course_id"].(string)
	students := call[[]obj](c, "GET", ws+"/classes/"+id(class)+"/students", nil, 200)
	lesson := id(call[obj](c, "POST", ws+"/courses/"+course+"/lessons", obj{"held_on": "2027-06-01", "starts_at": "07:30"}, 201))
	call[obj](c, "PUT", ws+"/lessons/"+lesson+"/attendance", obj{"marks": obj{id(students[0]): "absent"}}, 200)

	p := newTab(t, desktop, c)
	p.allowErrors = true // as recusas ficam na consola
	p.at("2027-06-08 07:10")
	p.open("/espacos/" + strings.TrimPrefix(ws, "/api/workspaces/") + "/materias/" + course + "/alunos")

	p.editStudent("Caio Feraz")
	p.fill("Nome", "Caio Ferraz")
	p.fill("Número da chamada", "2")
	p.click("button", "Salvar")
	p.sees(p.Locator("dialog").GetByRole("alert"), "Já há um aluno com esse número.")
	p.value(p.field("Nome"), "Caio Ferraz") // o que se escreveu não se perde
	p.fill("Número da chamada", "7")
	p.click("button", "Salvar")
	p.closed()
	p.heading("Caio Ferraz")
	p.sees(p.Locator(".student-head"), "Número 7 do 7º A")
	p.click("link", "Voltar para os alunos: 7º A")

	// Quem tem faltas não se apaga: sai numa data.
	p.editStudent("Alice Moreira")
	p.click("button", "Apagar aluno")
	p.sees(p.Locator("dialog").GetByRole("alert"), "Este aluno já tem notas ou faltas. Se só saiu da turma, preencha a data.")
	p.fill("Saiu da turma em", "2027-06-04")
	p.click("button", "Salvar")
	p.closed()
	p.sees(p.Locator(".student-head"), "Saiu em 04/06")
	p.click("link", "Voltar para os alunos: 7º A")
	p.editStudent("Beatriz Nunes")
	p.click("button", "Apagar aluno")
	p.heading("7º A") // volta à lista
	p.click("button", "Adicionar alunos")
	p.click("button", "Adicionar")
	p.sees(p.Locator("dialog").GetByRole("alert"), "Escreva pelo menos um nome")
	p.fill("Alunos, um por linha", "Davi Rocha")
	p.click("button", "Adicionar")
	p.closed()
	if got := p.roster(); !slices.Equal(got,
		[]string{"1 Alice Moreira Saiu em 04/06 1", "7 Caio Ferraz Nenhuma", "8 Davi Rocha Nenhuma"}) {
		t.Errorf("alunos: %q", got)
	}
	p.sees(p.Locator(".course"), "2 alunos")

	p.click("button", "Editar turma")
	p.fill("Nome da turma ou do aluno", "7º B")
	p.fill("Matéria", "Álgebra")
	p.fill("Horas-aula no ano", "80")
	p.click("button", "Salvar")
	p.closed()
	p.heading("7º B")
	p.sees(p.Locator(".course"), "Álgebra, Colégio Exemplo")

	// Arquivar tira das listas, mas as notas continuam a abrir.
	p.click("button", "Editar turma")
	p.click("button", "Arquivar turma")
	p.atPath("/turmas")
	p.sees(p.Locator(".groups-head"), "Ainda não tem turmas.")
	p.click("link", "Ver arquivadas")
	p.heading("Turmas arquivadas")
	p.sees(p.Locator("main"), "7º B, 2027")
	p.click("link", "Notas de Álgebra")
	p.heading("7º B")
	p.open("/turmas?arquivadas")
	p.click("button", "Reabrir 7º B")
	p.sees(p.Locator("main"), "Não há turmas arquivadas.")
	p.click("link", "Ver as atuais")
	must(t, expectUI.Locator(p.role("article", "7º B, Álgebra")).ToBeVisible())
}

// A coordenação cadastra as turmas da escola e diz quem dá cada matéria.
func TestScreenClassesSchool(t *testing.T) {
	t.Parallel()
	admin, ws := createSchool(t, "Colégio Exemplo")
	coord := invite(t, admin, ws, newEmail(), "coordinator")
	teacher := invite(t, admin, ws, newEmail(), "teacher")
	call[obj](teacher, "PATCH", "/api/me", obj{"name": "Marina Alves"}, 200)

	p := newTab(t, desktop, coord)
	p.at("2027-06-08 07:10")
	p.open("/turmas")
	p.click("button", "Adicionar turma ou aluno particular")
	p.choose("Onde", "Colégio Exemplo")
	p.hidden(p.field("Nome da escola"))
	p.fill("Nome da turma ou do aluno", "7º A")
	p.fill("Matéria", "Matemática")
	p.choose("Quem dá a matéria", "Marina Alves")
	p.fill("Alunos, um por linha", "Alice Moreira\nBeatriz Nunes")
	p.click("button", "Adicionar")
	p.heading("7º A")
	p.editStudent("Alice Moreira") // a coordenação corrige, mas só o admin apaga
	must(t, expectUI.Locator(p.role("button", "Apagar aluno")).ToHaveCount(0))
	p.click("button", "Fechar")

	// Uma segunda matéria na mesma turma leva os mesmos alunos.
	p.open("/turmas")
	p.click("button", "Adicionar turma ou aluno particular")
	p.choose("Onde", "Colégio Exemplo")
	p.choose("Turma", "7º A, 2027")
	p.hidden(p.field("Alunos, um por linha"))
	p.fill("Matéria", "Ciências")
	p.click("button", "Adicionar")
	p.sees(p.role("region", "Alunos"), "Beatriz Nunes")

	p.open("/turmas")
	p.sees(p.Locator(".groups-head"), "1 turma, 2 alunos.") // a de Ciências, que ficou com quem a criou
	others := p.Locator("section.card").Filter(pw.LocatorFilterOptions{HasText: "Outras turmas: Colégio Exemplo"})
	p.sees(others, "Marina Alves, 2 alunos")

	p.click("button", "Definir bimestres: Colégio Exemplo, 2027")
	p.click("button", "Salvar")
	p.closed()
	p.sees(p.Locator("main"), "4 bimestres, de 02/02 a 11/12")

	theirs := newTab(t, phone, teacher)
	theirs.at("2027-06-08 07:10")
	theirs.open("/turmas")
	must(t, expectUI.Locator(theirs.role("article", "7º A, Matemática")).ToBeVisible())
}
