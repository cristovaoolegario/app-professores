//go:build e2e

package e2e

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	pw "github.com/mxschmitt/playwright-go"
)

// O que protege as telas, visto por HTTP.
func TestScreensOverHTTP(t *testing.T) {
	t.Parallel()
	c := newClient(t)
	for _, path := range []string{"/hoje", "/semana", "/turmas", "/ajustes", "/espacos/x/materias/y/chamada", "/espacos/x/materias/y/alunos", "/espacos/x/materias/y/alunos/z", "/espacos/x/materias/y/aulas", "/espacos/x/materias/y/plano"} {
		if to := c.get(path, 303); to != "/entrar" {
			t.Errorf("%s sem sessão levou a %q", path, to)
		}
	}
	if to := c.get("/", 303); to != "/hoje" {
		t.Errorf("/ levou a %q", to)
	}
	if to := signIn(t, newEmail()).get("/entrar", 303); to != "/hoje" {
		t.Errorf("/entrar com sessão levou a %q", to)
	}
	c.get("/static/nada.js", 404)
	c.get("/static/..%2fweb.go", 404)

	resp, err := c.http.Get(baseURL + "/entrar")
	must(t, err)
	_ = resp.Body.Close()
	if csp := resp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'none'") || strings.Contains(csp, "unsafe") {
		t.Errorf("CSP: %q", csp)
	}

	// O ficheiro guardado no navegador só é aproveitado se não mudou.
	resp, err = c.http.Get(baseURL + "/static/app.css")
	must(t, err)
	_ = resp.Body.Close()
	req, _ := http.NewRequest("GET", baseURL+"/static/app.css", nil)
	req.Header.Set("If-None-Match", resp.Header.Get("ETag"))
	c.do(req, 304)
}

// Do pedido do link até sair, como uma pessoa faz.
func TestScreenLogin(t *testing.T) {
	t.Parallel()
	p := newTab(t, phone, nil)
	p.allowErrors = true // o Chromium regista a resposta 401 do link repetido
	email := newEmail()

	p.open("/hoje")
	p.atPath("/entrar")
	must(t, p.GetByLabel("E-mail").Fill(email))
	p.click("button", "Receber link")
	p.sees(p.GetByRole("status"), "Enviamos um link para "+email)

	link := baseURL + "/entrar?token=" + loginToken(t, email)
	p.open(link)
	p.click("button", "Entrar")
	p.atPath("/hoje")
	p.heading("Nenhuma aula hoje")

	// O mesmo link não serve outra vez, e o formulário fica à mão para pedir outro.
	other := newTab(t, phone, nil)
	other.allowErrors = true
	other.open(link)
	other.click("button", "Entrar")
	other.sees(other.GetByRole("alert"), "expirou ou já foi usado")
	must(t, expectUI.Locator(other.GetByLabel("E-mail")).ToBeVisible())

	p.click("link", "Conta e ajustes")
	p.atPath("/ajustes")
	p.sees(p.Locator("main"), email)
	p.click("button", "Sair")
	p.atPath("/entrar")
	p.open("/hoje")
	p.atPath("/entrar")
}

func TestScreenGoogleLogin(t *testing.T) {
	t.Parallel()
	p := newTab(t, phone, nil)
	p.at("2027-06-08 07:10")
	p.open("/entrar")
	p.click("link", "Entrar com Google")
	p.atPath("/hoje")
	p.heading("Bom dia, Marina")
}

// marina é uma professora com duas turmas numa escola e uma aluna particular.
// Terça, 8 de junho de 2027, tem três aulas.
type marina struct {
	*client
	admin            *client // quem gere a escola; a Marina só dá aulas
	school, personal string
	maths, algebra   string // caminhos das matérias do 7º A e do 8º B
	mathsID          string
}

func newMarina(t *testing.T) marina {
	t.Helper()
	admin, ws := createSchool(t, "Colégio Exemplo")
	c := invite(t, admin, ws, newEmail(), "teacher")
	call[obj](c, "PATCH", "/api/me", obj{"name": "Marina Alves"}, 200)
	m := marina{admin: admin, client: c, school: ws, personal: c.personal()}

	slot := func(owner *client, course string, weekday int, from, to string) {
		call[obj](owner, "POST", course+"/timetable",
			obj{"weekday": weekday, "starts_at": from, "ends_at": to, "valid_from": "2027-06-07"}, 201)
	}
	course := func(owner *client, ws, class, subject, teacher string) (path, courseID string, students []obj) {
		k := id(call[obj](owner, "POST", ws+"/classes", obj{"school_year": 2027, "name": class}, 201))
		students = call[[]obj](owner, "POST", ws+"/classes/"+k+"/students",
			obj{"names": []string{"Caio Ferraz", "Enzo Cardoso", "Júlia Sampaio"}}, 201)
		courseID = id(call[obj](owner, "POST", ws+"/courses",
			obj{"class_id": k, "teacher_id": teacher, "subject": subject, "planned_periods": 8}, 201))
		return ws + "/courses/" + courseID, courseID, students
	}
	me := c.me().ID
	var students []obj
	m.maths, m.mathsID, students = course(admin, ws, "7º A", "Matemática", me)
	slot(admin, m.maths, 2, "07:30", "09:10")
	slot(admin, m.maths, 4, "07:30", "09:10")
	m.algebra, _, _ = course(admin, ws, "8º B", "Álgebra", me)
	slot(admin, m.algebra, 1, "09:30", "11:10")
	slot(admin, m.algebra, 2, "09:30", "11:10")
	private, _, _ := course(c, m.personal, "Lia", "Reforço", me)
	slot(c, private, 2, "16:30", "17:30")
	// A aula de outra pessoa não é do dia da Marina, nem quando ela é quem vê.
	others, _, _ := course(admin, ws, "9º C", "História", admin.me().ID)
	slot(admin, others, 2, "07:30", "09:10")

	term := id(call[obj](admin, "POST", ws+"/terms",
		obj{"school_year": 2027, "number": 2, "starts_on": "2027-04-20", "ends_on": "2027-07-05"}, 201))
	exam := id(call[obj](c, "POST", m.maths+"/assessments",
		obj{"term_id": term, "title": "Prova bimestral", "held_on": "2027-06-02"}, 201))
	call[obj](c, "PUT", ws+"/assessments/"+exam+"/scores/"+id(students[0]), obj{"value": 800}, 200)
	// 8 horas-aula no ano: o limite é 2. O Caio fica perto e o Enzo passa.
	for day, marks := range map[string]obj{
		"2027-05-25": {id(students[0]): "absent", id(students[1]): "absent"},
		"2027-05-27": {id(students[1]): "absent"},
	} {
		lesson := id(call[obj](c, "POST", m.maths+"/lessons", obj{"held_on": day, "starts_at": "07:30", "periods": 2}, 201))
		call[obj](c, "PUT", ws+"/lessons/"+lesson+"/attendance", obj{"marks": marks}, 200)
	}
	return m
}

func TestScreenToday(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	lesson := id(call[obj](m.client, "POST", m.maths+"/lessons",
		obj{"held_on": "2027-06-08", "starts_at": "07:30", "topic": "Frações equivalentes"}, 201))

	for _, s := range []screen{phone, desktop} {
		t.Run(s.name, func(t *testing.T) {
			p := newTab(t, s, m.client)
			p.at("2027-06-08 07:10")
			p.open("/hoje")
			p.heading("Bom dia, Marina")
			p.sees(p.Locator(".today-head"), "Terça, 8 de junho. 3 aulas hoje, a próxima é às 7:30.")

			hero := p.role("region", "Próxima aula")
			for _, text := range []string{"7º A", "Em 20 minutos", "7:30 às 9:10, Colégio Exemplo", "Frações equivalentes", "Matemática"} {
				p.sees(hero, text)
			}
			screenPath := "/espacos/" + strings.TrimPrefix(m.school, "/api/workspaces/") + "/materias/" + m.mathsID
			must(t, expectUI.Locator(p.role("link", "Fazer a chamada")).ToHaveAttribute("href", screenPath+"/chamada?dia=2027-06-08&hora=07:30"))
			if s == desktop { // no celular o cartão só tem a chamada
				must(t, expectUI.Locator(p.role("link", "Ver as notas")).ToHaveAttribute("href", screenPath+"/notas"))
			}

			day := texts(t, p.role("region", "O seu dia").GetByRole("listitem"))
			if want := []string{
				"7:30 9:10 7º A Frações equivalentes Colégio Exemplo",
				"9:30 11:10 8º B Álgebra Colégio Exemplo",
				"16:30 17:30 Lia Reforço Aula particular",
			}; !slices.Equal(day, want) {
				t.Errorf("o dia: %q", day)
			}
			stopped := texts(t, p.role("region", "Está parado").GetByRole("listitem"))
			if want := []string{
				"8º B Chamada de ontem Álgebra, 9:30 Fazer",
				"7º A Prova bimestral Faltam 2 notas, Matemática, 02/06 Lançar",
			}; !slices.Equal(stopped, want) {
				t.Errorf("parado: %q", stopped)
			}

			// Os nomes só aparecem quando se pede: a tela pode estar à vista da turma.
			caio := p.GetByText("Caio Ferraz")
			must(t, expectUI.Locator(caio).ToBeHidden())
			p.heading("2 alunos perto ou acima do limite de faltas")
			must(t, p.GetByText("Ver quem são").Click())
			must(t, expectUI.Locator(caio).ToBeVisible())
			if got := texts(t, p.Locator(".notice li")); !slices.Equal(got, []string{
				"Caio Ferraz, 7º A, Matemática: 2 faltas, o limite é 2",
				"Enzo Cardoso, 7º A, Matemática: 4 faltas, o limite é 2",
			}) {
				t.Errorf("faltas: %q", got)
			}

			must(t, expectUI.Locator(p.Locator("nav .badge")).ToHaveText("3"))
			must(t, expectUI.Locator(p.Locator("nav a[href='/hoje']")).ToHaveAttribute("aria-current", "page"))
		})
	}

	// Durante a aula, com a chamada já feita.
	call[obj](m.client, "PUT", m.school+"/lessons/"+lesson+"/attendance", obj{"marks": obj{}}, 200)
	p := newTab(t, phone, m.client)
	p.at("2027-06-08 08:00")
	p.open("/hoje")
	p.sees(p.role("region", "Próxima aula"), "Agora")
	must(t, expectUI.Locator(p.role("link", "Rever a chamada")).ToBeVisible())
	p.sees(p.role("region", "O seu dia").GetByRole("listitem").First(), "Chamada feita")

	// Ao fim do dia: o que ficou sem chamada e a aula seguinte.
	p.at("2027-06-08 18:30")
	p.open("/hoje")
	p.heading("Boa noite, Marina")
	p.heading("Acabaram as aulas de hoje")
	p.sees(p.Locator(".hero"), "A próxima é quinta, às 7:30: 7º A, Matemática.")
	must(t, expectUI.Locator(p.GetByText("Sem chamada", pw.PageGetByTextOptions{Exact: pw.Bool(true)})).ToHaveCount(2))
}

// A página fica aberta na mesa: a hora passa e a aula muda sozinha.
func TestScreenTodayKeepsUp(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	p := newTab(t, desktop, m.client)
	must(t, p.Clock().Install(pw.ClockInstallOptions{Time: clock(t, "2027-06-08 07:28")}))
	p.open("/hoje")
	hero := p.role("region", "Próxima aula")
	p.sees(hero, "Em 2 minutos")
	must(t, p.Clock().RunFor("02:30"))
	p.sees(hero, "Agora")
	must(t, p.Clock().FastForward("01:41:00"))
	p.sees(hero, "8º B")
	p.sees(hero, "Em ")

	// No dia seguinte recarrega o horário, sem ninguém tocar na página.
	must(t, p.Clock().FastForward("24:00:00"))
	p.heading("Nenhuma aula hoje")
	p.sees(p.Locator(".today-head"), "Quarta, 9 de junho. Sem aulas hoje.")
	p.sees(p.role("region", "Está parado"), "Chamada de ontem")
}

// Quem é convidado entra, aceita e passa a ter a escola.
func TestScreenInvite(t *testing.T) {
	t.Parallel()
	admin, ws := createSchool(t, "Escola Modelo")
	email := newEmail()
	call[obj](admin, "POST", ws+"/invites", obj{"email": email, "role": "teacher"}, 201)
	c := signIn(t, email)
	p := newTab(t, phone, c)
	p.open("/hoje")
	p.heading("Convite de Escola Modelo")
	p.click("button", "Aceitar convite")
	must(t, expectUI.Locator(p.role("heading", "Convite de Escola Modelo")).ToHaveCount(0))
	p.heading("Nenhuma aula hoje")
	if n := len(c.me().Workspaces); n != 2 {
		t.Errorf("espaços depois de aceitar: %d", n)
	}
	p.open("/ajustes")
	p.sees(p.Locator("main"), "Professor ou professora. Média 6")
}

func TestScreenSettings(t *testing.T) {
	t.Parallel()
	c := signIn(t, newEmail())
	p := newTab(t, desktop, c)
	p.at("2027-06-08 14:00")
	p.open("/hoje")
	p.heading("Boa tarde") // ainda não disse o nome
	p.click("link", "Ajustes")
	must(t, p.GetByLabel("O seu nome").Fill("Marina Alves"))
	p.click("button", "Salvar")
	p.sees(p.Locator("form [role=status]"), "Nome salvo.")
	p.sees(p.Locator("nav .person"), "Marina Alves")
	p.click("link", "Hoje")
	p.heading("Boa tarde, Marina")

	// Um nome com HTML é só texto.
	const markup = "<img src=x onerror=alert(1)>"
	p.click("link", "Ajustes")
	must(t, p.GetByLabel("O seu nome").Fill(markup))
	p.click("button", "Salvar")
	p.sees(p.Locator("nav .person"), markup)
	must(t, expectUI.Locator(p.Locator("img")).ToHaveCount(0))
}

// Sem rede avisa e deixa tentar; sem sessão manda entrar.
func TestScreenFailures(t *testing.T) {
	t.Parallel()
	c := signIn(t, newEmail())
	p := newTab(t, phone, c)
	p.allowErrors = true
	fail := func(r pw.Route) { _ = r.Abort() }
	must(t, p.Route("**/week?*", fail))
	p.open("/hoje")
	p.sees(p.GetByRole("alert"), "Não foi possível abrir esta tela")
	must(t, p.Unroute("**/week?*"))
	p.click("button", "Tentar de novo")
	p.heading("Nenhuma aula hoje")

	p.open("/ajustes")
	must(t, expectUI.Locator(p.GetByLabel("O seu nome")).ToBeVisible())
	execSQL(t, "update sessions set expires_at = now() where user_id = $1", c.me().ID)
	p.click("button", "Salvar")
	p.atPath("/entrar")
}

// Nada sai para fora do ecrã, dos celulares pequenos aos monitores, nem com
// nomes compridos.
func TestScreensFit(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	call[obj](m.client, "PATCH", "/api/me", obj{"name": "Maximiliana Wolfeschlegelsteinhausen"}, 200)
	long := id(call[obj](m.client, "POST", m.personal+"/classes",
		obj{"school_year": 2027, "name": "Preparatório-Olimpíada", "school_name": "Escola Municipal Professora Exemplo da Silva"}, 201))
	course := id(call[obj](m.client, "POST", m.personal+"/courses", obj{"class_id": long, "subject": "Matemática e suas Tecnologias"}, 201))
	call[obj](m.client, "POST", m.personal+"/courses/"+course+"/timetable",
		obj{"weekday": 2, "starts_at": "07:00", "ends_at": "07:25", "valid_from": "2027-06-08"}, 201)
	m.plan("2027-06-08", "07:30", obj{"theme": "Frações equivalentes e comparação de quantidades desiguais", "bring": "Tiras",
		"steps": []obj{{"title": "Retomada", "minutes": 10, "text": "Corrigir"}, {"title": "Tiras", "minutes": 100, "text": ""}}})
	for _, width := range []int{320, 390, 768, 900, 1100, 1440} {
		p := newTab(t, screen{"", width, 800}, m.client)
		p.at("2027-06-08 06:30")
		for _, path := range []string{"/hoje", "/ajustes", team(m.school), "/semana", "/turmas", "/turmas?arquivadas", "/cobranca?mes=2027-06", m.screen("alunos"), m.tuesday(), m.screen("aulas"), m.screen("plano?dia=2027-06-08&hora=07:30"), m.screen("plano?dia=2027-06-08&hora=07:30&editar"), m.screen("notas"), m.screen("notas") + "?periodo=ano",
			m.screen("pareceres"), m.screen("pareceres/" + m.studentID("Caio Ferraz"))} {
			p.open(path)
			must(t, expectUI.Locator(p.GetByRole("heading").First()).ToBeVisible())
			over, err := p.Evaluate("document.documentElement.scrollWidth - document.documentElement.clientWidth")
			must(t, err)
			if over != 0 {
				t.Errorf("%s a %d px: sobram %v px", path, width, over)
			}
		}
	}
}
