//go:build e2e

package e2e

import (
	"slices"
	"strings"
	"testing"

	pw "github.com/mxschmitt/playwright-go"
)

// Desfazer pela API: só o professor da matéria, e a aula fica.
func TestUndoAttendance(t *testing.T) {
	t.Parallel()
	admin, ws := createSchool(t, "Colégio Exemplo")
	ana := invite(t, admin, ws, newEmail(), "teacher")
	bruno := invite(t, admin, ws, newEmail(), "teacher")
	d := newDiary(admin, ana, ws)
	attendance := d.lesson + "/attendance"
	call[obj](admin, "DELETE", attendance, nil, 403)
	call[obj](bruno, "DELETE", attendance, nil, 404)
	if marks := call[obj](ana, "GET", attendance, nil, 200)["marks"].(obj); len(marks) != 1 {
		t.Errorf("uma recusa mudou a chamada: %v", marks)
	}
	call[obj](ana, "DELETE", attendance, nil, 204)
	call[obj](ana, "DELETE", attendance, nil, 204) // repetir não faz mal
	if marks := call[obj](ana, "GET", attendance, nil, 200)["marks"].(obj); len(marks) != 0 {
		t.Errorf("ficaram faltas: %v", marks)
	}
	if l := call[[]obj](ana, "GET", d.course+"/lessons", nil, 200); len(l) != 1 || l[0]["attendance_taken_at"] != nil {
		t.Errorf("aula depois de desfazer: %v", l)
	}
}

type lessonRow struct {
	ID                string
	HeldOn            string `json:"held_on"`
	Periods           int
	ContentTaught     *string `json:"content_taught"`
	AttendanceTakenAt *string `json:"attendance_taken_at"`
}

// lessonOn devolve a única aula de Matemática neste dia (nil se não houver) e
// as faltas dela, por nome.
func (m marina) lessonOn(day string) (*lessonRow, map[string]string) {
	m.t.Helper()
	var found *lessonRow
	for _, l := range call[[]lessonRow](m.client, "GET", m.maths+"/lessons", nil, 200) {
		if l.HeldOn == day {
			if found != nil {
				m.t.Fatalf("aula repetida em %s", day)
			}
			found = &l
		}
	}
	if found == nil {
		return nil, nil
	}
	marks := map[string]string{}
	for student, mark := range call[obj](m.client, "GET", m.school+"/lessons/"+found.ID+"/attendance", nil, 200)["marks"].(obj) {
		marks[m.studentName(student)] = mark.(string)
	}
	return found, marks
}

func (m marina) studentName(studentID string) string {
	m.t.Helper()
	for _, s := range call[[]student](m.client, "GET", m.maths+"/summary", nil, 200) {
		if s.StudentID == studentID {
			return s.Name
		}
	}
	m.t.Fatalf("aluno desconhecido: %s", studentID)
	return ""
}

func (m marina) screen(name string) string {
	return "/espacos/" + strings.TrimPrefix(m.school, "/api/workspaces/") + "/materias/" + m.mathsID + "/" + name
}

const tuesday = "/chamada?dia=2027-06-08&hora=07:30"

func (m marina) tuesday() string {
	return strings.TrimSuffix(m.screen("chamada"), "/chamada") + tuesday
}

func (p *tab) row(name string) pw.Locator {
	return p.GetByRole("listitem").Filter(pw.LocatorFilterOptions{HasText: name})
}

func (p *tab) hidden(l pw.Locator) {
	p.t.Helper()
	if err := expectUI.Locator(l).ToBeHidden(); err != nil {
		p.t.Error(err)
	}
}

// O fluxo todo no celular: de Hoje à chamada, marcar, terminar e escrever o que foi dado.
func TestScreenAttendance(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	p := newTab(t, phone, m.client)
	p.at("2027-06-08 07:10")
	p.open("/hoje")
	p.click("link", "Fazer a chamada")
	p.atPath(m.tuesday())
	p.heading("Chamada: 7º A")
	p.sees(p.Locator(".lesson"), "Hoje, 7:30 às 9:10")
	p.sees(p.Locator(".lesson"), "vale 2 horas-aula")
	p.hidden(p.Locator("body > nav"))
	if got, want := texts(t, p.GetByRole("listitem")), []string{
		"1 Caio Ferraz 2 faltas, o limite é 2 •", "2 Enzo Cardoso 4 faltas, o limite é 2 •", "3 Júlia Sampaio Sem faltas •",
	}; !slices.Equal(got, want) {
		t.Errorf("lista: %q", got)
	}
	p.sees(p.Locator(".totals"), "3 presentes, ninguém faltou")
	must(t, expectUI.Locator(p.role("button", "Todo mundo veio")).ToBeVisible())

	// Tocar marca, tocar outra vez desmarca. As faltas somam logo.
	p.click("button", "Caio Ferraz, presente")
	p.sees(p.row("Caio Ferraz"), "4 faltas, o limite é 2")
	p.click("button", "Enzo Cardoso, presente")
	p.click("button", "Enzo Cardoso, faltou")
	p.click("button", "Júlia Sampaio, presente")
	p.click("button", "Justificar: Júlia Sampaio")
	p.sees(p.row("Júlia Sampaio"), "FJ")
	p.sees(p.Locator(".totals"), "1 presente, 2 faltaram")
	if l, _ := m.lessonOn("2027-06-08"); l != nil {
		t.Error("a aula foi registada antes de terminar")
	}

	p.click("button", "Terminar: 2 faltas")
	p.sees(p.Locator(".done"), "Chamada feita: 2 faltas")
	l, marks := m.lessonOn("2027-06-08")
	if l == nil || l.AttendanceTakenAt == nil || l.Periods != 2 {
		t.Fatalf("aula: %+v", l)
	}
	if len(marks) != 2 || marks["Caio Ferraz"] != "absent" || marks["Júlia Sampaio"] != "justified" {
		t.Errorf("faltas guardadas: %v", marks)
	}

	must(t, p.GetByLabel("Escrever o que foi dado").Fill("Frações, exercícios 1 a 5"))
	p.sees(p.Locator(".content"), "Salvo.")
	// Sair logo depois de escrever não perde o texto.
	must(t, p.GetByLabel("Escrever o que foi dado").Fill("Frações, exercícios 1 a 7"))
	p.click("link", "Voltar para Hoje")
	p.atPath("/hoje")
	must(t, expectUI.Locator(p.role("link", "Rever a chamada")).ToBeVisible())
	p.sees(p.role("region", "O seu dia").GetByRole("listitem").First(), "Chamada feita")

	// Ao voltar, está tudo como ficou.
	p.click("link", "Rever a chamada")
	p.sees(p.Locator(".done"), "Chamada feita: 2 faltas")
	must(t, expectUI.Locator(p.GetByLabel("Escrever o que foi dado")).ToHaveValue("Frações, exercícios 1 a 7"))
	p.sees(p.row("Caio Ferraz"), "4 faltas, o limite é 2")
	p.hidden(p.role("button", "Desfazer"))
}

func TestScreenAttendanceUndo(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	p := newTab(t, desktop, m.client)
	p.at("2027-06-08 07:10")
	p.open(m.tuesday())
	p.heading("7º A")
	p.sees(p.Locator(".course"), "Matemática, Colégio Exemplo")

	// Da primeira vez, desfazer deixa a chamada por fazer, com as marcas na tela.
	p.click("button", "Caio Ferraz, presente")
	p.click("button", "Terminar: 1 falta")
	p.click("button", "Desfazer")
	must(t, expectUI.Locator(p.role("button", "Terminar: 1 falta")).ToBeFocused())
	if l, marks := m.lessonOn("2027-06-08"); l == nil || l.AttendanceTakenAt != nil || len(marks) != 0 {
		t.Errorf("depois de desfazer: %+v %v", l, marks)
	}

	// Numa correção, volta ao que estava guardado.
	p.click("button", "Terminar: 1 falta")
	p.sees(p.Locator(".done"), "Chamada feita: 1 falta")
	p.click("button", "Caio Ferraz, faltou")
	p.hidden(p.Locator(".done"))
	p.click("button", "Todo mundo veio")
	p.sees(p.Locator(".done"), "Chamada feita: ninguém faltou")
	if _, marks := m.lessonOn("2027-06-08"); len(marks) != 0 {
		t.Errorf("correção: %v", marks)
	}
	p.click("button", "Desfazer")
	p.sees(p.Locator(".done"), "Chamada feita: 1 falta")
	must(t, expectUI.Locator(p.role("button", "Caio Ferraz, faltou")).ToBeVisible())
	if l, marks := m.lessonOn("2027-06-08"); l.AttendanceTakenAt == nil || marks["Caio Ferraz"] != "absent" {
		t.Errorf("correção desfeita: %+v %v", l, marks)
	}
}

// Se a rede falha a meio, a chamada fica guardada, segue depois e não cria duas aulas.
func TestScreenAttendanceRetry(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	p := newTab(t, phone, m.client)
	p.allowErrors = true
	p.at("2027-06-08 07:40")
	p.open(m.tuesday())
	p.click("button", "Júlia Sampaio, presente")
	must(t, p.Route("**/attendance", func(r pw.Route) { _ = r.Abort() }))
	p.click("button", "Terminar: 1 falta")
	p.sees(p.Locator(".done"), "Guardada neste aparelho, por enviar: 1 falta")
	must(t, expectUI.Locator(p.role("button", "Júlia Sampaio, faltou")).ToBeVisible())
	must(t, p.Unroute("**/attendance"))
	p.back()
	p.sees(p.Locator(".done"), "Chamada feita: 1 falta")
	if _, marks := m.lessonOn("2027-06-08"); marks["Júlia Sampaio"] != "absent" {
		t.Errorf("faltas: %v", marks)
	}

	// Outro aparelho registou a mesma aula entretanto: junta-se a ela.
	other := newTab(t, phone, m.client)
	other.allowErrors = true // o Chromium regista a resposta 409
	other.at("2027-06-10 07:40")
	other.open(strings.Replace(m.tuesday(), "06-08", "06-10", 1))
	other.click("button", "Enzo Cardoso, presente")
	call[obj](m.client, "POST", m.maths+"/lessons", obj{"held_on": "2027-06-10", "starts_at": "07:30", "periods": 2}, 201)
	other.click("button", "Terminar: 1 falta")
	other.sees(other.Locator(".done"), "Chamada feita: 1 falta")
	if _, marks := m.lessonOn("2027-06-10"); marks["Enzo Cardoso"] != "absent" {
		t.Errorf("faltas no outro aparelho: %v", marks)
	}
}

// Sair com marcas por terminar pede confirmação.
func TestScreenAttendanceLeave(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	p := newTab(t, phone, m.client)
	p.at("2027-06-08 07:40")
	p.open(m.tuesday())
	p.click("button", "Caio Ferraz, presente")
	asked := make(chan string, 1)
	p.OnDialog(func(d pw.Dialog) {
		asked <- d.Type()
		_ = d.Accept()
	})
	p.click("link", "Voltar para Hoje")
	p.atPath("/hoje")
	select {
	case kind := <-asked:
		if kind != "beforeunload" {
			t.Errorf("aviso: %s", kind)
		}
	default:
		t.Error("saiu sem avisar")
	}
}

// As setas andam de aula em aula, e o separador abre a mais recente.
func TestScreenAttendanceNavigation(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	p := newTab(t, desktop, m.client)
	p.at("2027-06-10 10:00")
	base := strings.TrimSuffix(m.tuesday(), tuesday)
	at := func(day string) string { return base + "/chamada?dia=" + day + "&hora=07:30" }

	p.open(m.screen("chamada"))
	p.atPath(at("2027-06-10"))
	p.heading("Hoje, 7:30 às 9:10")
	p.click("button", "Próxima aula")
	p.sees(p.Locator(".move"), "Esta é a aula mais recente.")
	for _, day := range []string{"2027-06-08", "2027-05-27", "2027-05-25"} { // salta a semana sem aulas
		p.click("button", "Aula anterior")
		p.atPath(at(day))
	}
	p.heading("Terça, 25 de maio, 7:30") // fora do horário: não tem hora de fim
	p.sees(p.Locator(".done"), "Chamada feita: 2 faltas")
	p.click("button", "Aula anterior")
	p.sees(p.Locator(".move"), "Não há aula antes desta.")
	p.click("button", "Próxima aula")
	p.atPath(at("2027-05-27"))

	// Uma aula por vir vê-se, mas não se faz; e uma hora sem aula avisa.
	p.open(at("2027-06-15"))
	p.sees(p.Locator(".hint"), "Esta aula ainda não aconteceu.")
	must(t, expectUI.Locator(p.role("button", "Caio Ferraz, presente")).ToBeDisabled())
	p.hidden(p.role("button", "Todo mundo veio"))
	p.open(base + "/chamada?dia=2027-06-08&hora=10:00")
	p.sees(p.Locator("main"), "Não há aula desta matéria neste dia e hora.")
}

// A coordenação vê a chamada, mas não a faz; quem saiu da turma não aparece.
func TestScreenAttendanceReadOnly(t *testing.T) {
	t.Parallel()
	admin, ws := createSchool(t, "Colégio Exemplo")
	ana := invite(t, admin, ws, newEmail(), "teacher")
	d := newDiary(admin, ana, ws)
	path := "/espacos/" + strings.TrimPrefix(ws, "/api/workspaces/") + "/materias/" + d.courseID + "/chamada?dia=2025-02-03&hora=07:30"
	p := newTab(t, desktop, admin)
	p.open(path)
	p.sees(p.Locator(".hint"), "Só quem dá a matéria faz a chamada.")
	must(t, expectUI.Locator(p.role("button", "Aluno Um, faltou")).ToBeDisabled())
	must(t, expectUI.Locator(p.GetByLabel("Escrever o que foi dado")).ToBeDisabled())

	for _, s := range d.students {
		call[obj](admin, "PATCH", d.class+"/students/"+id(s), obj{"left_on": "2025-02-03"}, 200)
	}
	q := newTab(t, desktop, ana)
	q.open(path)
	must(t, expectUI.Locator(q.role("button", "Aluno Um, faltou")).ToBeVisible()) // tem falta nesta aula
	must(t, expectUI.Locator(q.GetByRole("listitem")).ToHaveCount(1))
}

// Com o teclado: Tab chega a cada aluno e Espaço marca, sem perder o lugar.
func TestScreenAttendanceKeyboard(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	p := newTab(t, desktop, m.client)
	p.at("2027-06-08 07:40")
	p.open(m.tuesday())
	must(t, p.role("button", "Caio Ferraz, presente").Focus())
	for _, key := range []string{"Space", "Tab", "Space", "Tab", "Space"} { // falta, justificar, aluno seguinte
		must(t, p.Keyboard().Press(key))
	}
	must(t, expectUI.Locator(p.role("button", "Caio Ferraz, falta justificada")).ToBeVisible())
	must(t, expectUI.Locator(p.role("button", "Enzo Cardoso, faltou")).ToBeFocused())
	must(t, p.role("button", "Terminar: 2 faltas").Press("Enter"))
	must(t, expectUI.Locator(p.Locator(".done")).ToBeFocused())
}

// Numa turma grande, no celular, o botão de terminar fica sempre à vista e não
// tapa o último aluno. De caminho, uma aula particular de 60 minutos vale 1.
func TestScreenAttendanceLongList(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	course := call[[]obj](m.client, "GET", m.personal+"/courses", nil, 200)[0]
	names := make([]string, 30)
	for i := range names {
		names[i] = "Maria Fernanda de Albuquerque Cavalcanti " + string(rune('A'+i%26))
	}
	call[[]obj](m.client, "POST", m.personal+"/classes/"+course["class_id"].(string)+"/students", obj{"names": names}, 201)

	p := newTab(t, phone, m.client)
	p.at("2027-06-08 16:40")
	p.open("/espacos/" + strings.TrimPrefix(m.personal, "/api/workspaces/") + "/materias/" + id(course) + "/chamada?dia=2027-06-08&hora=16:30")
	p.sees(p.Locator(".lesson"), "Reforço, vale 1 hora-aula")
	finish := p.role("button", "Todo mundo veio")
	must(t, expectUI.Locator(finish).ToBeInViewport())
	last := p.GetByRole("listitem").Last()
	_, err := p.Evaluate("scrollTo(0, document.body.scrollHeight)")
	must(t, err)
	must(t, last.GetByRole("button").First().Click()) // falha se o rodapé o tapar
	p.sees(last, "1 falta")
	finish = p.role("button", "Terminar: 1 falta")
	must(t, expectUI.Locator(finish).ToBeInViewport())
	must(t, finish.Click())
	must(t, expectUI.Locator(p.GetByLabel("Escrever o que foi dado")).ToBeInViewport())
}
