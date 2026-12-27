//go:build e2e

package e2e

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	pw "github.com/mxschmitt/playwright-go"
)

func (p *tab) csv(name string, content []byte) {
	p.t.Helper()
	must(p.t, p.Locator(`dialog input[type=file]`).SetInputFiles(pw.InputFile{Name: name, MimeType: "text/csv", Buffer: content}))
}

// ansi escreve como o Excel em português: um byte por letra acentuada.
func ansi(s string) []byte {
	var b []byte
	for _, r := range s {
		b = append(b, byte(r))
	}
	return b
}

// Os formatos que as escolas mandam, lidos pelo código da tela.
func TestReadCSV(t *testing.T) {
	t.Parallel()
	p := newTab(t, desktop, signIn(t, newEmail()))
	p.open("/turmas")
	for _, c := range []struct{ name, text, column, want string }{
		{"ponto e vírgula", "Nº;Nome;Nota\n1;Ana Lima;7,5\n2;Caio Sá;8,0\n", "Nome", "Ana Lima|Caio Sá"},
		{"vírgula e aspas", "Matrícula,Nome do aluno\r\n10,\"Lima, Ana\"\r\n11,\"Caio \"\"Cacá\"\" Sá\"\r\n", "Nome do aluno", "Lima, Ana|Caio \"Cacá\" Sá"},
		{"tabulação", "ALUNO\tTURMA\nAna Lima\t7A\nCaio Sá\t7A", "ALUNO", "Ana Lima|Caio Sá"},
		{"BOM e sep", "\uFEFFsep=,\nNome,Idade\nAna Lima,12\n", "Nome", "Ana Lima"},
		{"só nomes", "Ana Lima\nCaio Sá\n\n", "Coluna 1", "Ana Lima|Caio Sá"},
		{"só nomes com título", "Nome\nAna Lima\nCaio Sá", "Nome", "Ana Lima|Caio Sá"},
		{"sem títulos", "101;Ana Lima;ana@exemplo.com\n102;Caio Sá;caio@exemplo.com", "Coluna 2", "Ana Lima|Caio Sá"},
		{"título da escola antes", "Colégio Exemplo;;\nTurma 7º A;;\n;;\nNº;Nome da mãe;Nome do(a) aluno(a)\n1;Rita Lima;Ana Lima\n", "Nome do(a) aluno(a)", "Ana Lima"},
		{"linhas vazias e quebra entre aspas", "Nome;Obs\nAna  Lima;\"a\nb\"\n;\nCaio Sá;\n", "Nome", "Ana Lima|Caio Sá"},
	} {
		got, err := p.Evaluate(`async (text) => {
			const { readTable } = await import("/static/planilha.js");
			const { columns, best } = readTable(text);
			return columns[best].title + "=" + columns[best].values.join("|");
		}`, c.text)
		must(t, err)
		if want := c.column + "=" + c.want; got != want {
			t.Errorf("%s: %q, esperava %q", c.name, got, want)
		}
	}
}

// Criar a turma e juntar alunos depois, a partir de arquivos.
func TestScreenImportCSV(t *testing.T) {
	t.Parallel()
	for _, s := range []screen{phone, desktop} {
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			c := signIn(t, newEmail())
			p := newTab(t, s, c)
			p.at("2027-02-01 10:00")
			p.open("/turmas")
			p.click("button", "Adicionar turma ou aluno particular")
			p.choose("Onde", "Aula particular")
			p.fill("Nome da turma ou do aluno", "Grupo de quinta")
			p.fill("Matéria", "Reforço")

			// Um arquivo do Excel não serve, e diz o que fazer.
			p.csv("lista.xlsx", []byte("PK\x03\x04resto"))
			p.sees(p.Locator("dialog").GetByRole("alert"), "Este arquivo não é CSV.")

			p.csv("lista.csv", ansi("Nº;Nome;Responsável\n1;João Conceição;Rita Conceição\n2;Inês Araújo;Rui Araújo\n"))
			names := p.field("Alunos, um por linha")
			p.value(names, "João Conceição\nInês Araújo")
			p.sees(p.Locator("dialog").GetByRole("status"), "2 alunos")
			must(t, expectUI.Locator(p.Locator("dialog").GetByRole("alert")).ToHaveCount(0))
			_, err := p.field("Coluna com os nomes").SelectOption(pw.SelectOptionValues{Indexes: &[]int{2}})
			must(t, err)
			p.value(names, "Rita Conceição\nRui Araújo")
			_, err = p.field("Coluna com os nomes").SelectOption(pw.SelectOptionValues{Indexes: &[]int{1}})
			must(t, err)
			p.click("button", "Adicionar")
			p.sees(p.Locator("h1"), "Grupo de quinta")

			// Outra lista: avisa de quem já lá está, e entra o que ficar escrito.
			p.click("button", "Adicionar alunos")
			p.csv("mais.csv", []byte("nome,idade\nInes Araujo,12\nLia Prado,13\n"))
			p.sees(p.Locator("dialog"), "Já na turma: Ines Araujo. Se não forem outras pessoas, tire da lista.")
			must(t, p.field("Alunos, um por linha").Fill("Lia Prado"))
			must(t, expectUI.Locator(p.Locator("dialog")).Not().ToContainText("Já na turma"))
			p.click("button", "Adicionar")
			p.closed()
			if got := texts(t, p.role("region", "Alunos").GetByRole("listitem")); !slices.Equal(got,
				[]string{"1 João Conceição Editar", "2 Inês Araújo Editar", "3 Lia Prado Editar"}) {
				t.Errorf("alunos: %q", got)
			}
		})
	}
}

// Uma lista maior do que cabe num pedido não entra a meio.
func TestScreenImportTooMany(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	p := newTab(t, desktop, m.admin)
	p.allowErrors = true // o 422 fica na consola
	p.at("2027-06-08 07:10")
	p.open(m.screen("alunos"))
	p.click("button", "Adicionar alunos")
	var list strings.Builder
	list.WriteString("Nome\n")
	for i := range 201 {
		fmt.Fprintf(&list, "Aluno %c%c\n", 'A'+i/26, 'a'+i%26)
	}
	p.csv("todos.csv", []byte(list.String()))
	p.sees(p.Locator("dialog").GetByRole("status"), "201 alunos")
	p.click("button", "Adicionar")
	p.sees(p.Locator("dialog").GetByRole("alert"), "até 200 de cada vez")
	p.click("button", "Fechar")
	p.sees(p.Locator(".course"), "3 alunos")
}
