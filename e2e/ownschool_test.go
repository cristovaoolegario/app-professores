//go:build e2e

package e2e

import (
	"testing"
)

func TestOwnSchool(t *testing.T) {
	t.Parallel()
	c := signIn(t, newEmail())
	create := func(name string, status int) string {
		out := call[obj](c, "POST", "/api/workspaces", obj{"name": name}, status)
		if status != 201 {
			return ""
		}
		return "/api/workspaces/" + id(out)
	}
	ws := create("Escola Um", 201)
	create("escola um", 409)
	create("  ", 422)
	expect(t, call[obj](c, "GET", ws, nil, 200), obj{"kind": "own_school", "name": "Escola Um", "pass_mark": 600.0})
	// É só de quem a cria: ninguém entra, nem por convite.
	call[obj](signIn(t, newEmail()), "GET", ws, nil, 404)
	call[obj](c, "POST", ws+"/invites", obj{"email": newEmail(), "role": "teacher"}, 403)

	class := call[obj](c, "POST", ws+"/classes", obj{"school_year": 2027, "name": "7º A"}, 201)
	call[obj](c, "DELETE", ws, nil, 409)
	call[obj](c, "DELETE", ws+"/classes/"+id(class), nil, 204)
	call[obj](c, "DELETE", ws, nil, 204)
	call[obj](c, "GET", ws, nil, 404)
	call[obj](c, "DELETE", c.personal(), nil, 409)

	// Uma escola a sério não se apaga assim.
	admin, school := createSchool(t, "Colégio Exemplo")
	call[obj](admin, "DELETE", school, nil, 409)
	for i := range 20 {
		create("Escola "+string(rune('A'+i)), 201)
	}
	create("Uma a mais", 422)
}

// Um professor com duas escolas e uma aula particular: cada uma com as suas regras.
func TestScreenSchoolRules(t *testing.T) {
	t.Parallel()
	for _, s := range []screen{phone, desktop} {
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			c := signIn(t, newEmail())
			p := newTab(t, s, c)
			p.at("2027-06-08 12:00")
			p.allowErrors = true // o Chromium regista a resposta 409
			p.open("/ajustes")
			add := func(name string) {
				p.click("button", "Adicionar escola")
				p.fill("Nome da escola", name)
				p.click("button", "Adicionar")
			}
			add("Escola Bimestral")
			p.closed()
			add("escola bimestral")
			p.sees(p.Locator("dialog[open]").GetByRole("alert"), "Já tem uma escola com esse nome.")
			p.click("button", "Fechar")
			add("Escola Trimestral")
			p.closed()

			p.click("button", "Mudar regras: Escola Trimestral")
			p.value(p.field("Média para passar"), "6")
			p.fill("Média para passar", "11")
			p.click("button", "Salvar regras")
			p.sees(p.Locator("dialog[open]").GetByRole("alert"), "A média é um número de 0 a 10")
			p.fill("Média para passar", "7,5")
			p.choose("Recuperação", "Faz média com a nota do período")
			p.fill("Limite de faltas, em % das aulas", "20")
			must(t, p.GetByLabel("Falta justificada também conta").Uncheck())
			p.click("button", "Salvar regras")
			p.closed()
			p.sees(p.role("region", "Escolas e regras"), "Média 7,5, até 20% de faltas")
			p.sees(p.row("Escola Bimestral"), "Média 6, até 25% de faltas")
			p.sees(p.row("Aulas particulares"), "Média 6, até 25% de faltas")
			for _, w := range c.me().Workspaces {
				if w.Name == "Escola Trimestral" {
					expect(t, call[obj](c, "GET", "/api/workspaces/"+w.ID, nil, 200), obj{
						"pass_mark": 750.0, "recovery": "mean_with_term", "justified_counts": false, "absence_limit_percent": 20.0, "absence_warn_percent": 80.0})
				}
			}

			// Uma turma em cada; os bimestres de uma não mexem nos da outra.
			for _, school := range []string{"Escola Bimestral", "Escola Trimestral"} {
				p.open("/turmas")
				p.click("button", "Adicionar turma ou aluno particular")
				p.choose("Onde", school)
				p.fill("Nome da turma ou do aluno", "7º A")
				p.fill("Matéria", "Matemática")
				p.click("button", "Adicionar")
				p.sees(p.Locator(".course"), "Matemática, "+school)
			}
			p.open("/turmas")
			p.click("button", "Definir bimestres: Escola Bimestral, 2027")
			p.click("button", "Salvar")
			p.closed()
			p.click("button", "Definir bimestres: Escola Trimestral, 2027")
			p.choose("Como o ano se divide", "3 trimestres")
			p.click("button", "Salvar")
			p.closed()
			p.sees(p.row("Escola Bimestral, 2027").First(), "4 bimestres")
			p.sees(p.row("Escola Trimestral, 2027").First(), "3 trimestres")

			// Com turma não se apaga; sem turma, sim.
			p.open("/ajustes")
			p.click("button", "Mudar regras: Escola Bimestral")
			p.click("button", "Apagar escola")
			p.sees(p.Locator("dialog[open]").GetByRole("alert"), "Só dá para apagar uma escola sem turmas")
			p.click("button", "Fechar")
			add("Escola por engano")
			p.closed()
			p.click("button", "Mudar regras: Escola por engano")
			p.click("button", "Apagar escola")
			p.closed()
			must(t, expectUI.Locator(p.row("Escola por engano")).ToHaveCount(0))
		})
	}
}

// Numa escola que usa o app, só a administração muda as regras.
func TestScreenRulesReadOnly(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	p := newTab(t, phone, m.client)
	p.open("/ajustes")
	p.sees(p.row("Colégio Exemplo"), "Professor ou professora. Média 6")
	must(t, expectUI.Locator(p.role("button", "Mudar regras: Colégio Exemplo")).ToHaveCount(0))
	must(t, expectUI.Locator(p.role("button", "Mudar regras: Aulas particulares")).ToBeVisible())
}
