//go:build e2e

package e2e

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// Pedidos mesmo ao mesmo tempo. Estes testes não usam t.Parallel: correm sozinhos, para
// se poder contar quem está parado na base.

// status faz um pedido JSON e devolve só o estado. Serve fora da goroutine do teste.
func (c *client) status(method, path string, in any) func() int {
	c.t.Helper()
	body, err := json.Marshal(in)
	must(c.t, err)
	return func() int {
		req, err := http.NewRequest(method, baseURL+path, strings.NewReader(string(body)))
		if err != nil {
			return -1
		}
		resp, err := c.http.Do(req)
		if err != nil {
			return -1
		}
		_ = resp.Body.Close()
		return resp.StatusCode
	}
}

// during executa hold numa transação aberta, faz os pedidos, espera que todos fiquem
// parados à espera dela e só então a termina. Devolve os estados, por ordem de número.
func during(t *testing.T, hold func(pgx.Tx) error, work ...func() int) []int {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, adminURL)
	must(t, err)
	defer func() { _ = conn.Close(context.Background()) }()
	watch, err := pgx.Connect(ctx, adminURL)
	must(t, err)
	defer func() { _ = watch.Close(context.Background()) }()

	tx, err := conn.Begin(ctx)
	must(t, err)
	must(t, hold(tx))
	done := make(chan int, len(work))
	for _, f := range work {
		go func() { done <- f() }()
	}
	stopped := 0
	for stopped < len(work) && len(done) == 0 && ctx.Err() == nil {
		must(t, watch.QueryRow(ctx, `select count(*) from pg_stat_activity
			where datname = current_database() and wait_event_type = 'Lock'`).Scan(&stopped))
		time.Sleep(5 * time.Millisecond)
	}
	must(t, tx.Commit(ctx))
	out := make([]int, 0, len(work))
	for range work {
		out = append(out, <-done)
	}
	if stopped < len(work) {
		t.Errorf("os pedidos não se encontraram: %d de %d parados, estados %v", stopped, len(work), out)
	}
	slices.Sort(out)
	return out
}

// together faz os pedidos chegarem todos ao ponto em que escrevem em table.
func together(t *testing.T, table string, work ...func() int) []int {
	t.Helper()
	return during(t, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), "lock table "+pgx.Identifier{table}.Sanitize()+" in share mode")
		return err
	}, work...)
}

func (g gradebook) other() *client { // a mesma pessoa, noutro aparelho
	g.t.Helper()
	execSQL(g.t, "delete from login_tokens where email = $1", g.email)
	return signIn(g.t, g.email)
}

func wantStatus(t *testing.T, got []int, want ...int) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("estados %v, esperava %v", got, want)
	}
}

func countRows(t *testing.T, sql string, args ...any) (n int) {
	t.Helper()
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, adminURL)
	must(t, err)
	defer func() { _ = conn.Close(ctx) }()
	must(t, conn.QueryRow(ctx, sql, args...).Scan(&n))
	return n
}

// Dois admins saem, ou tiram o papel um ao outro: a escola fica sempre com um.
func TestRaceLastAdmin(t *testing.T) {
	for _, leave := range []bool{true, false} {
		a, ws := createSchool(t, "Colégio Exemplo")
		b := invite(t, a, ws, newEmail(), "admin")
		first, second := ws+"/members/"+b.me().ID, ws+"/members/"+a.me().ID
		if leave {
			first, second = second, first
		}
		method, body := "PATCH", obj{"role": "teacher"}
		want := []int{200, 403} // o segundo já não é admin
		if leave {
			method, body = "DELETE", nil
			want = []int{200, 409}
		}
		wantStatus(t, together(t, "memberships", a.status(method, first, body), b.status(method, second, body)), want...)
		if n := countRows(t, "select count(*) from memberships where workspace_id = $1 and role = 'admin' and ended_at is null",
			strings.TrimPrefix(ws, "/api/workspaces/")); n != 1 {
			t.Errorf("a escola ficou com %d admins", n)
		}
	}
}

// Dois aparelhos partem da mesma nota: só um a grava, o outro fica a saber.
func TestRaceScore(t *testing.T) {
	g := newGradebook(t)
	path := g.space + "/assessments/" + g.exam + "/scores/" + g.studentsIDs[1]
	wantStatus(t, together(t, "scores",
		g.status("PUT", path, obj{"value": 700, "base": nil}),
		g.other().status("PUT", path, obj{"value": 900, "base": nil})), 200, 412)
}

// Baixar o máximo enquanto se lança uma nota acima dele não deixa lá a nota.
func TestRaceScoreMax(t *testing.T) {
	g := newGradebook(t)
	exam := g.assessment(obj{"term_id": g.terms[1], "title": "Simulado"})
	path := g.space + "/assessments/" + exam + "/scores/" + g.studentsIDs[1]
	wantStatus(t, during(t, func(tx pgx.Tx) error { // como o PATCH da avaliação
		_, err := tx.Exec(context.Background(), "update assessments set max_score = 500 where id = $1", exam)
		return err
	}, g.status("PUT", path, obj{"value": 800})), 422)
	if v := g.saved(exam, 1); v != -1 {
		t.Errorf("ficou %d, e a avaliação vale 500", v)
	}
}

// Dois aparelhos fazem a mesma chamada.
func TestRaceAttendance(t *testing.T) {
	c := signIn(t, newEmail())
	d := newDiary(c, c, c.personal())
	one, two := id(d.students[0]), id(d.students[1])
	call[obj](c, "DELETE", d.lesson+"/attendance", nil, 204)
	path := d.lesson + "/attendance"
	b := gradebook{client: c}.other()
	wantStatus(t, together(t, "attendance",
		c.status("PUT", path, obj{"marks": obj{one: "absent"}, "base": nil}),
		b.status("PUT", path, obj{"marks": obj{two: "absent"}, "base": nil})), 200, 412)
	if marks := call[obj](c, "GET", path, nil, 200)["marks"].(obj); len(marks) != 1 {
		t.Errorf("misturou as duas chamadas: %v", marks)
	}
}

// A mesma aula registada duas vezes ao mesmo tempo é uma só.
func TestRaceLesson(t *testing.T) {
	g := newGradebook(t)
	in := obj{"held_on": "2026-06-09", "starts_at": "07:30"}
	wantStatus(t, together(t, "lessons",
		g.status("POST", g.course+"/lessons", in), g.other().status("POST", g.course+"/lessons", in)), 201, 409)
}

// O mesmo envio repetido enquanto o primeiro ainda corre, como ao sair da página.
func TestRaceNewAssessment(t *testing.T) {
	g := newGradebook(t)
	for _, kind := range []string{"regular", "recovery"} {
		in := obj{"id": randomID(), "term_id": g.terms[1], "title": "Simulado " + kind, "kind": kind}
		wantStatus(t, together(t, "assessments",
			g.status("POST", g.course+"/assessments", in), g.other().status("POST", g.course+"/assessments", in)), 201, 201)
		g.titled("Simulado " + kind) // falha se houver duas
	}
}

// Duas recuperações diferentes no mesmo período: entra uma.
func TestRaceRecovery(t *testing.T) {
	g := newGradebook(t)
	in := obj{"term_id": g.terms[1], "title": "Recuperação", "kind": "recovery"}
	wantStatus(t, together(t, "assessments",
		g.status("POST", g.course+"/assessments", in), g.other().status("POST", g.course+"/assessments", in)), 201, 409)
}

// Duas pessoas juntam alunos à mesma turma: entram todos, sem números repetidos.
func TestRaceStudents(t *testing.T) {
	g := newGradebook(t)
	coord := invite(t, g.admin, g.space, newEmail(), "coordinator")
	path := g.space + "/classes/" + g.class + "/students"
	wantStatus(t, together(t, "enrollments",
		g.admin.status("POST", path, obj{"names": []string{"Elisa Prado", "Fábio Reis"}}),
		coord.status("POST", path, obj{"names": []string{"Gina Sales"}})), 201, 201)
	var numbers []float64
	for _, s := range call[[]obj](g.admin, "GET", path, nil, 200) {
		numbers = append(numbers, s["roll_number"].(float64))
	}
	if !slices.Equal(numbers, []float64{1, 2, 3, 4, 5, 6, 7}) {
		t.Errorf("números: %v", numbers)
	}
}

// Um aluno muda para a turma onde outra pessoa está a juntar alunos.
func TestRaceTransfer(t *testing.T) {
	g := newGradebook(t)
	class := id(call[obj](g.admin, "POST", g.space+"/classes", obj{"school_year": 2026, "name": "7º B", "students": []string{"Zeca Lima"}}, 201))
	coord := invite(t, g.admin, g.space, newEmail(), "coordinator")
	add := coord.status("POST", g.space+"/classes/"+class+"/students", obj{"names": []string{"Gina Sales"}})
	move := g.admin.status("POST", g.space+"/classes/"+g.class+"/students/"+g.studentsIDs[0]+"/transfer", obj{"class_id": class, "moved_on": "2026-06-09"})
	wantStatus(t, during(t, func(tx pgx.Tx) error { // prende só quem entra na turma nova
		_, err := tx.Exec(context.Background(), `
			with k as (select workspace_id, id from classes where id = $1 for no key update),
			     s as (insert into students (workspace_id, name) select workspace_id, 'Hugo Dias' from k returning workspace_id, id)
			insert into enrollments (workspace_id, class_id, student_id, roll_number) select s.workspace_id, $1, s.id, 2 from s`, class)
		return err
	}, add, move), 201, 204)
	if n := len(call[[]obj](g.admin, "GET", g.space+"/classes/"+class+"/students", nil, 200)); n != 4 {
		t.Errorf("a turma ficou com %d alunos", n)
	}
}

// Dois toques em "Aceitar convite", e dois convites para o mesmo e-mail.
func TestRaceInvite(t *testing.T) {
	admin, ws := createSchool(t, "Colégio Exemplo")
	other := invite(t, admin, ws, newEmail(), "admin")
	email := newEmail()
	in := obj{"email": email, "role": "teacher"}
	wantStatus(t, together(t, "invites", admin.status("POST", ws+"/invites", in), other.status("POST", ws+"/invites", in)), 201, 201)
	guest := signIn(t, email)
	invites := guest.me().Invites
	if len(invites) != 1 {
		t.Fatalf("convites: %+v", invites)
	}
	accept := guest.status("POST", "/api/invites/"+invites[0].ID+"/accept", nil)
	wantStatus(t, together(t, "memberships", accept, accept), 200, 404)
}

// O link do e-mail só abre uma sessão, mesmo aberto duas vezes ao mesmo tempo.
func TestRaceLogin(t *testing.T) {
	email := newEmail()
	c := newClient(t)
	c.form("/auth/link", url.Values{"email": {email}}, http.StatusAccepted)
	form := url.Values{"token": {loginToken(t, email)}}.Encode()
	open := func() int {
		resp, err := c.http.Post(baseURL+"/auth/session", "application/x-www-form-urlencoded", strings.NewReader(form))
		if err != nil {
			return -1
		}
		_ = resp.Body.Close()
		return resp.StatusCode
	}
	got := together(t, "sessions", open, open)
	if n := countRows(t, "select count(*) from sessions s join users u on u.id = s.user_id where u.email = $1", email); n != 1 || !slices.Contains(got, http.StatusSeeOther) {
		t.Errorf("sessões: %d, estados %v", n, got)
	}
}

// Dois aparelhos escrevem o primeiro plano da mesma aula: fica um, e o outro sabe.
func TestRacePlan(t *testing.T) {
	m := newMarina(t)
	other := gradebook{client: m.client}.other()
	path := m.planPath("2027-06-08", "07:30")
	wantStatus(t, together(t, "lesson_plans",
		m.status("PUT", path, with(fractions(), "theme", "Um")), other.status("PUT", path, with(fractions(), "theme", "Dois"))), 200, 412)
	rev := m.plans()[0].Rev
	wantStatus(t, together(t, "lesson_plans",
		m.status("PUT", path, with(with(fractions(), "theme", "Três"), "base", rev)),
		other.status("PUT", path, with(with(fractions(), "theme", "Quatro"), "base", rev))), 200, 412)
}

// Dois aparelhos mudam a mesma anotação: só um grava, o outro fica a saber.
func TestRaceNote(t *testing.T) {
	m := newMarina(t)
	path := m.notesOf("Caio Ferraz")
	note := path + "/" + m.note(path, "2027-06-08", "well", "Antes")
	in := func(body string) obj {
		return obj{"held_on": "2027-06-08", "kind": "well", "body": body, "base": m.notes(path)[0].Rev}
	}
	other := gradebook{client: m.client}.other()
	wantStatus(t, together(t, "student_notes", m.status("PUT", note, in("Um")), other.status("PUT", note, in("Outro"))), 200, 412)
}

// Uma anotação escrita enquanto o admin apaga o aluno não fica para trás.
func TestRaceNoteDeletedStudent(t *testing.T) {
	m := newMarina(t)
	path := m.notesOf("Caio Ferraz")
	student := strings.Split(path, "/")[5]
	wantStatus(t, during(t, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), "delete from students where id = $1", student)
		return err
	}, m.status("PUT", path+"/"+randomID(), obj{"held_on": "2027-06-08", "kind": "well", "body": "Tarde"})), 422)
	if n := countRows(t, "select count(*) from student_notes where student_id = $1", student); n != 0 {
		t.Errorf("ficaram %d anotações", n)
	}
}

// Dois aparelhos mudam a mesma prova, e dois toques põem-na nas notas: fica uma mudança e uma coluna.
func TestRaceExam(t *testing.T) {
	m := newMarina(t)
	examID, rev := m.exam(m.maths, fractionExam())
	other := gradebook{client: m.client}.other()
	path, grades := m.maths+"/exams/"+examID, m.school+"/exams/"+examID+"/grades"
	wantStatus(t, together(t, "exams",
		m.status("PUT", path, with(with(fractionExam(), "topic", "Um"), "base", rev)),
		other.status("PUT", path, with(with(fractionExam(), "topic", "Dois"), "base", rev))), 200, 412)
	before := len(call[[]obj](m.client, "GET", m.maths+"/assessments", nil, 200))
	in := obj{"term_id": m.terms(), "weight": 1}
	wantStatus(t, together(t, "exams", m.status("PUT", grades, in), other.status("PUT", grades, in)), 200, 200)
	if n := len(call[[]obj](m.client, "GET", m.maths+"/assessments", nil, 200)); n != before+1 {
		t.Errorf("colunas novas: %d", n-before)
	}
}

// O mesmo parecer em dois aparelhos: não nascem dois, e ninguém grava por cima sem ver.
func TestRaceReport(t *testing.T) {
	m := newMarina(t)
	path := m.reportOf("Caio Ferraz")
	other := gradebook{client: m.client}.other()
	in := func(body string, base any) obj { return obj{"body": body, "ready": false, "base": base} }
	wantStatus(t, together(t, "reports", m.status("PUT", path, in("Um", nil)), other.status("PUT", path, in("Dois", nil))), 200, 412)
	base := m.reports()[0].Report.Rev
	wantStatus(t, together(t, "reports", m.status("PUT", path, in("Três", base)), other.status("PUT", path, in("Quatro", base))), 200, 412)
	base = m.reports()[0].Report.Rev
	wantStatus(t, together(t, "reports", m.status("PUT", path, in("Igual", base)), other.status("PUT", path, in("Igual", base))), 200, 200)
	if n := countRows(t, "select count(*) from reports where course_id = $1", m.mathsID); n != 1 {
		t.Errorf("ficaram %d pareceres", n)
	}
}
