//go:build e2e

package e2e

import (
	"strings"
	"testing"

	pw "github.com/mxschmitt/playwright-go"
)

// team é a tela da equipe de uma escola.
func team(school string) string {
	return strings.Replace(school, "/api/workspaces/", "/espacos/", 1) + "/equipe"
}

func TestMemberRole(t *testing.T) {
	t.Parallel()
	admin, ws := createSchool(t, "Colégio Exemplo")
	coord := invite(t, admin, ws, newEmail(), "coordinator")
	ana := invite(t, admin, ws, newEmail(), "teacher")
	role := func(c *client, who *client, role string, status int) {
		t.Helper()
		call[obj](c, "PATCH", ws+"/members/"+who.me().ID, obj{"role": role}, status)
	}
	role(coord, coord, "admin", 403)
	role(ana, ana, "coordinator", 403)
	role(admin, ana, "diretora", 422)
	role(admin, admin, "teacher", 409) // a escola ficava sem admin
	outsider := signIn(t, newEmail())
	role(admin, outsider, "teacher", 404)
	role(outsider, ana, "admin", 404)
	call[obj](ana, "PATCH", ana.personal()+"/members/"+ana.me().ID, obj{"role": "teacher"}, 409)

	// O papel novo vale logo, e o único admin pode passar o lugar.
	call[obj](ana, "POST", ws+"/classes", obj{"school_year": 2027, "name": "7º A"}, 403)
	role(admin, ana, "coordinator", 200)
	call[obj](ana, "POST", ws+"/classes", obj{"school_year": 2027, "name": "7º A"}, 201)
	role(admin, coord, "admin", 200)
	role(admin, admin, "teacher", 200)
	role(admin, admin, "admin", 403)
	role(coord, coord, "teacher", 409)
	call[obj](admin, "DELETE", ws+"/members/"+admin.me().ID, nil, 200)
	role(coord, admin, "admin", 404) // já saiu
}

// Convida, o convite chega, a pessoa aceita e aparece na equipe.
func TestScreenTeamInvite(t *testing.T) {
	t.Parallel()
	for _, s := range []screen{phone, desktop} {
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			admin, ws := createSchool(t, "Colégio Exemplo")
			call[obj](admin, "PATCH", "/api/me", obj{"name": "Diana Prado"}, 200)
			p := newTab(t, s, admin)
			p.open("/ajustes")
			p.click("link", "Equipe: Colégio Exemplo")
			p.heading("Equipe")
			if s == desktop {
				must(t, expectUI.Locator(p.Locator("nav .settings")).ToHaveAttribute("aria-current", "true"))
			}
			people := p.role("region", "Pessoas")
			p.sees(people, "Diana Prado (você)")
			p.sees(people, "Administração")

			email := newEmail()
			p.click("button", "Convidar")
			box := p.Locator("dialog[open]")
			p.sees(box, "Faz a chamada e lança as notas")
			p.fill("E-mail", email)
			p.choose("Papel", "Coordenação")
			p.sees(box, "Cuida de turmas, alunos e horários")
			p.click("button", "Enviar convite")
			p.sees(p.Locator(".team > [role=status]"), "Convite enviado para "+email)
			pending := p.role("region", "Convites por aceitar")
			p.sees(pending, email)
			p.sees(pending, "Coordenação. Vale até")
			if text := mailTo(t, email); !strings.Contains(text, "Colégio Exemplo") {
				t.Errorf("e-mail: %s", text)
			}

			// Enganou-se: anula. Depois convida outra vez.
			p.click("button", "Anular: "+email)
			p.sees(p.Locator(".team > [role=status]"), "foi anulado")
			p.hidden(pending)
			p.click("button", "Convidar")
			p.fill("E-mail", email)
			p.click("button", "Enviar convite")
			p.sees(pending, "Professor ou professora. Vale até")
			execSQL(t, "update invites set expires_at = '2020-01-31 12:00Z' where email = $1", email)
			p.open(team(ws))
			p.sees(pending, "Expirou em 31/01")
			p.click("button", "Enviar de novo: "+email)
			p.sees(pending, "Vale até")

			guest := signIn(t, email)
			call[obj](guest, "PATCH", "/api/me", obj{"name": "Rui Nunes"}, 200)
			g := newTab(t, s, guest)
			g.open("/hoje")
			g.click("button", "Aceitar convite")
			// O título já dizia "Nenhuma aula hoje" antes de aceitar: o convite é que desaparece.
			must(t, expectUI.Locator(g.role("heading", "Convite de Colégio Exemplo")).ToHaveCount(0))
			g.heading("Nenhuma aula hoje")
			p.open(team(ws))
			p.sees(people, "Rui Nunes")
			p.hidden(pending)
			p.click("button", "Convidar")
			p.fill("E-mail", email)
			p.allowErrors = true
			p.click("button", "Enviar convite")
			p.sees(p.GetByRole("alert"), "Esta pessoa já está na equipe.")
		})
	}
}

// Se o e-mail não sai, quem convidou fica a saber.
func TestScreenTeamMailFails(t *testing.T) {
	t.Parallel()
	admin, ws := createSchool(t, "Colégio Exemplo")
	p := newTab(t, phone, admin)
	must(t, p.Route("**/invites", func(r pw.Route) {
		if r.Request().Method() != "POST" {
			_ = r.Continue()
			return
		}
		_ = r.Fulfill(pw.RouteFulfillOptions{Status: pw.Int(201), ContentType: pw.String("application/json"), Body: `{"email_sent":false}`})
	}))
	p.open(team(ws))
	p.click("button", "Convidar")
	p.fill("E-mail", "rui@exemplo.com")
	p.click("button", "Enviar convite")
	p.sees(p.Locator(".team > [role=status]"), "o e-mail não saiu. Avise rui@exemplo.com")
}

// Tirar uma pessoa, entregar a matéria dela e passar a administração.
func TestScreenTeamChanges(t *testing.T) {
	t.Parallel()
	for _, s := range []screen{phone, desktop} {
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			m := newMarina(t)
			call[obj](m.admin, "PATCH", "/api/me", obj{"name": "Diana Prado"}, 200)
			rui := invite(t, m.admin, m.school, newEmail(), "coordinator")
			call[obj](rui, "PATCH", "/api/me", obj{"name": "Rui Nunes"}, 200)
			p := newTab(t, s, m.admin)
			p.allowErrors = true // o 409 fica na consola
			status := p.Locator(".team > [role=status]")
			p.open(team(m.school))

			p.click("button", "Tirar: Marina Alves")
			p.sees(p.Locator("dialog[open]"), "Ficam sem professor, até as entregar")
			p.sees(p.Locator("dialog[open]"), "7º A, Matemática")
			p.click("button", "Tirar da equipe")
			p.sees(status, "Marina Alves saiu da equipe.")
			call[obj](m.client, "GET", m.school, nil, 404)

			// A turma continua a poder ser corrigida sem professor.
			orphans := p.role("region", "Matérias sem professor")
			p.sees(orphans, "8º B, Álgebra")
			p.click("button", "Entregar: 7º A, Matemática")
			p.choose("Quem passa a dar a matéria", "Rui Nunes")
			p.click("button", "Entregar")
			p.sees(status, "7º A, Matemática agora é de Rui Nunes.")
			if n, err := orphans.GetByRole("listitem").Count(); err != nil || n != 1 {
				t.Errorf("por entregar: %d %v", n, err)
			}
			if got := call[[]obj](rui, "GET", m.maths+"/lessons", nil, 200); len(got) != 2 {
				t.Errorf("o diário não passou: %v", got)
			}

			// A única pessoa da administração não sai nem perde o papel sem a passar.
			p.click("button", "Sair da escola")
			p.click("button", "Confirmar saída")
			p.sees(p.GetByRole("alert"), "É a única pessoa da administração")
			p.click("button", "Fechar")
			p.click("button", "Mudar papel: Rui Nunes")
			p.choose("Papel", "Administração")
			p.click("button", "Salvar")
			p.sees(status, "O papel de Rui Nunes agora é: Administração.")
			p.click("button", "Mudar papel: Diana Prado")
			p.choose("Papel", "Professor ou professora")
			p.click("button", "Salvar")
			p.sees(status, "O seu papel agora é: Professor ou professora.")
			p.hidden(p.role("button", "Convidar"))
			p.hidden(p.role("button", "Tirar: Rui Nunes"))

			p.click("button", "Sair da escola")
			p.click("button", "Confirmar saída")
			p.atPath("/ajustes")
			p.hidden(p.role("link", "Equipe: Colégio Exemplo"))
			p.open(team(m.school))
			p.sees(p.Locator("main"), "já não faz parte dela")
		})
	}
}

// Cada papel vê o que lhe cabe.
func TestScreenTeamRoles(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	coord := invite(t, m.admin, m.school, newEmail(), "coordinator")
	call[obj](m.admin, "POST", m.school+"/invites", obj{"email": newEmail(), "role": "teacher"}, 201)

	p := newTab(t, phone, m.client)
	p.open(team(m.school))
	p.sees(p.role("region", "Pessoas"), "Marina Alves (você)")
	must(t, expectUI.Locator(p.Locator(".team")).Not().ToContainText("@"))
	for _, name := range []string{"Convidar", "Mudar papel: Marina Alves"} {
		p.hidden(p.role("button", name))
	}
	c := newTab(t, desktop, coord)
	c.open(team(m.school))
	c.sees(c.role("region", "Pessoas"), m.client.me().Email)
	c.hidden(c.role("region", "Convites por aceitar"))
	c.hidden(c.role("button", "Convidar"))
	c.hidden(c.role("button", "Tirar: Marina Alves"))

	// Numa matéria sem professor ativo, a coordenação corrige a turma e escolhe outro.
	call[obj](m.client, "DELETE", m.school+"/members/"+m.client.me().ID, nil, 200)
	c.open(m.screen("alunos"))
	c.click("button", "Editar turma")
	c.sees(c.field("Quem dá a matéria").Locator("option:checked"), "Sem professor ativo")
	c.fill("Nome da turma ou do aluno", "7º C")
	c.click("button", "Salvar")
	c.heading("7º C")
}
