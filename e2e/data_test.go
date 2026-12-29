//go:build e2e

package e2e

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

// unzip devolve cada planilha do zip, linha a linha, com as células juntas por "|".
func unzip(t *testing.T, data []byte) map[string][]string {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	must(t, err)
	out := map[string][]string{}
	for _, f := range z.File {
		r, err := f.Open()
		must(t, err)
		b, err := io.ReadAll(r)
		must(t, err)
		text, ok := strings.CutPrefix(string(b), "\ufeff")
		if !ok {
			t.Errorf("%s: sem BOM, o Excel troca os acentos", f.Name)
		}
		c := csv.NewReader(strings.NewReader(text))
		c.Comma = ';'
		rows, err := c.ReadAll()
		must(t, err)
		for _, row := range rows {
			out[f.Name] = append(out[f.Name], strings.Join(row, "|"))
		}
	}
	return out
}

func (c *client) export() map[string][]string {
	c.t.Helper()
	req, err := http.NewRequest("GET", baseURL+"/api/me/export", nil)
	must(c.t, err)
	return unzip(c.t, c.do(req, 200))
}

func has(t *testing.T, files map[string][]string, name string, lines ...string) {
	t.Helper()
	for _, line := range lines {
		if !slices.Contains(files[name], line) {
			t.Errorf("%s: falta %q em %q", name, line, files[name])
		}
	}
}

func TestExport(t *testing.T) {
	t.Parallel()
	c := signIn(t, newEmail())
	ws := "/api/workspaces/" + id(call[obj](c, "POST", "/api/workspaces", obj{"name": "Escola: A/B"}, 201))
	d := newDiary(c, c, ws) // Aluno Um: 8,0 na Prova e uma falta
	call[obj](c, "PATCH", ws+"/students/"+id(d.students[1]), obj{"name": "=1+1"}, 200)
	call[obj](c, "PATCH", ws, obj{"pass_mark": 750}, 200)
	call[[]obj](c, "POST", ws+"/days-off", []obj{{"name": "Recesso", "starts_on": "2025-07-05", "ends_on": "2025-07-20"}}, 201)
	call[obj](c, "PATCH", d.lesson, obj{"content_taught": "Frações;\n\"meios\""}, 200)

	call[obj](c, "PUT", d.course+"/plans/2027-06-08/07:30", obj{"theme": "Frações", "bring": "Livro",
		"steps": []obj{{"title": "Retomada", "minutes": 10, "text": "Corrigir"}, {"title": "Prova", "minutes": 40}}}, 200)

	call[obj](c, "PUT", d.course+"/exams/"+randomID(), fractionExam(), 200)

	term := id(call[[]obj](c, "GET", ws+"/terms", nil, 200)[0])
	for i, body := range []string{"Pronto a entregar.", "Ainda a meio;"} {
		call[obj](c, "PUT", d.course+"/reports/"+term+"/"+id(d.students[i]), obj{"body": body, "ready": i == 0}, 200)
	}

	files := c.export()
	const dir = "Escola- A-B/"
	has(t, files, "conta.csv", c.me().Name+"|"+c.email)
	has(t, files, dir+"regras.csv", "Média para passar|7,50", "Limite de faltas (%)|25")
	has(t, files, dir+"calendario.csv", "Sem aula: Recesso|05/07/2025|20/07/2025")
	if got := strings.Join(files[dir+"pareceres.csv"], "\n"); !strings.Contains(got, "|Aluno Um|Pronto|Pronto a entregar.") || !strings.Contains(got, "|Rascunho|Ainda a meio;") {
		t.Errorf("pareceres: %q", got)
	}
	if n := len(files[dir+"alunos.csv"]); n != 3 {
		t.Errorf("alunos: %q", files[dir+"alunos.csv"])
	}
	for name, want := range map[string]string{
		"alunos.csv": "'=1+1", // texto, não fórmula
		"aulas.csv":  "Frações;\n\"meios\"|Chamada feita", "faltas.csv": "Aluno Um|Falta|1", "notas.csv": "|Aluno Um|8,00",
		"provas.csv": "|15/06/2027|Frações equivalentes|10,00|1|Múltipla escolha|1,50|Qual destas frações é equivalente a 2/3?|3/4 [erro: Somou 1 em cima e embaixo]\n4/6 (certa)\n2/6 [erro: Só multiplicou embaixo]\n4/3|Multiplicar 2 e 3 por 2.",
		"planos.csv": "|08/06/2027|07:30|Frações|10 min: Retomada (Corrigir)\n40 min: Prova|Livro",
	} {
		if !strings.Contains(strings.Join(files[dir+name], "\n"), want) {
			t.Errorf("%s: falta %q em %q", name, want, files[dir+name])
		}
	}
	if _, ok := files["Aulas particulares/alunos.csv"]; !ok {
		t.Error("faltam as particulares")
	}

	// Outra pessoa não recebe nada disto.
	if other := signIn(t, newEmail()).export(); len(other[dir+"alunos.csv"]) != 0 || len(other["Aulas particulares/alunos.csv"]) != 1 {
		t.Errorf("exportação de outra pessoa: %v", other)
	}
	req, err := http.NewRequest("GET", baseURL+"/api/me/export", nil)
	must(t, err)
	newClient(t).do(req, 401)
}

// O diário de uma escola que usa o app sai com quem a administra, não com o professor.
func TestExportSchool(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	if files := m.export(); files["Colégio Exemplo/alunos.csv"] != nil {
		t.Error("a professora levou o diário da escola")
	}
	files := m.admin.export()
	has(t, files, "Colégio Exemplo/equipe.csv", "Marina Alves|"+m.email+"|Professor|")
	if len(files["Colégio Exemplo/faltas.csv"]) != 4 {
		t.Errorf("faltas: %q", files["Colégio Exemplo/faltas.csv"])
	}
}

func count(t *testing.T, sql string, args ...any) (n int) {
	t.Helper()
	conn, err := pgx.Connect(t.Context(), adminURL)
	must(t, err)
	defer func() { _ = conn.Close(t.Context()) }()
	must(t, conn.QueryRow(t.Context(), sql, args...).Scan(&n))
	return n
}

func TestDeleteAccount(t *testing.T) {
	t.Parallel()
	c := signIn(t, newEmail())
	d := newDiary(c, c, c.personal())
	school := "/api/workspaces/" + id(call[obj](c, "POST", "/api/workspaces", obj{"name": "Escola Um"}, 201))
	newDiary(c, c, school)
	user := c.me().ID
	spaces := []string{strings.TrimPrefix(d.ws, "/api/workspaces/"), strings.TrimPrefix(school, "/api/workspaces/")}

	call[obj](c, "DELETE", "/api/me", obj{"email": newEmail()}, 422)
	call[obj](c, "DELETE", "/api/me", obj{"email": strings.ToUpper(c.email)}, 204)
	call[obj](c, "GET", "/api/me", nil, 401)
	for _, table := range []string{"classes", "students", "scores", "attendance", "lessons", "terms", "memberships"} {
		if n := count(t, "select count(*) from "+table+" where workspace_id::text = any($1)", spaces); n != 0 {
			t.Errorf("%s: ficaram %d linhas", table, n)
		}
	}
	if n := count(t, "select count(*) from users where id = $1 or email = $2", user, c.email); n != 0 {
		t.Error("a pessoa ficou")
	}
	// Quem volta começa do zero.
	if again := signIn(t, c.email).me(); again.ID == user || len(again.Workspaces) != 1 {
		t.Errorf("conta nova: %+v", again)
	}
}

// Numa escola o diário fica, sem o nome de quem o escreveu.
func TestDeleteAccountInSchool(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	user := m.me().ID
	before := call[[]obj](m.admin, "GET", m.maths+"/lessons", nil, 200)
	call[obj](m.admin, "DELETE", "/api/me", obj{"email": m.admin.email}, 409) // a escola ficava sem admin
	if len(m.admin.me().Workspaces) != 2 {
		t.Error("uma exclusão recusada mexeu na conta")
	}

	call[obj](m.client, "DELETE", "/api/me", obj{"email": m.email}, 204)
	call[obj](m.client, "GET", "/api/me", nil, 401)
	if after := call[[]obj](m.admin, "GET", m.maths+"/lessons", nil, 200); len(after) != len(before) {
		t.Errorf("aulas da escola: %d, eram %d", len(after), len(before))
	}
	if n := count(t, "select count(*) from users where id = $1 and name = 'Conta excluída' and email like 'excluida-%'", user); n != 1 {
		t.Error("o nome ficou no diário")
	}
	if n := count(t, "select count(*) from invites where email = $1", m.email); n != 0 {
		t.Error("o e-mail ficou nos convites")
	}
}

func TestScreenData(t *testing.T) {
	t.Parallel()
	for _, s := range []screen{phone, desktop} {
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			c := signIn(t, newEmail())
			d := newDiary(c, c, c.personal())
			p := newTab(t, s, c)
			p.allowErrors = true // o Chromium regista as respostas 409 e 422
			p.open("/ajustes")
			download, err := p.ExpectDownload(func() error { return p.role("link", "Baixar os dados").Click() })
			must(t, err)
			path, err := download.Path()
			must(t, err)
			data, err := os.ReadFile(path)
			must(t, err)
			if name := download.SuggestedFilename(); name != "meus-dados.zip" {
				t.Errorf("nome do ficheiro: %s", name)
			}
			if len(unzip(t, data)["Aulas particulares/alunos.csv"]) != 3 {
				t.Error("faltam alunos no ficheiro")
			}

			// Apagar um aluno com notas pede um segundo toque.
			p.open("/espacos/" + strings.TrimPrefix(d.ws, "/api/workspaces/") + "/materias/" + strings.TrimPrefix(d.course, d.ws+"/courses/") + "/alunos")
			p.editStudent("Aluno Um")
			p.click("button", "Apagar aluno")
			p.sees(p.Locator("dialog[open]").GetByRole("alert"), "não dá para desfazer")
			if len(call[[]obj](c, "GET", d.class+"/students", nil, 200)) != 2 {
				t.Fatal("apagou ao primeiro toque")
			}
			p.click("button", "Apagar com as notas e as faltas")
			p.closed()
			if len(call[[]obj](c, "GET", d.class+"/students", nil, 200)) != 1 {
				t.Error("o aluno ficou")
			}

			p.open("/ajustes")
			p.click("button", "Excluir a conta")
			p.fill("Escreva o seu e-mail para confirmar", "outra@exemplo.com")
			p.click("button", "Excluir para sempre")
			p.sees(p.Locator("dialog[open]").GetByRole("alert"), "Este não é o e-mail da sua conta.")
			p.fill("Escreva o seu e-mail para confirmar", c.email)
			p.click("button", "Excluir para sempre")
			p.atPath("/entrar")
			p.open("/hoje")
			p.atPath("/entrar")
			if n := count(t, "select count(*) from users where email = $1", c.email); n != 0 {
				t.Error("a conta ficou")
			}
		})
	}
}
