//go:build e2e

package e2e

import (
	"strings"
	"testing"
)

type student struct {
	StudentID   string `json:"student_id"`
	Name        string
	YearAverage *int `json:"year_average"`
	Terms       []struct {
		Average *int
		Pending int
		Closed  bool
	}
	Outlook  struct{ Remaining, Needed int }
	Absences struct {
		Counted, Limit int
		Level          string
	}
}

func id(o obj) string { return o["id"].(string) }

// Um professor sozinho: turma, alunos, chamada e notas no espaço pessoal.
func TestPersonalDiary(t *testing.T) {
	t.Parallel()
	c := signIn(t, newEmail())
	ws := c.personal()

	class := call[obj](c, "POST", ws+"/classes", obj{"school_year": 2025, "name": "7º A", "school_name": "Colégio Exemplo"}, 201)
	students := call[[]obj](c, "POST", ws+"/classes/"+id(class)+"/students", obj{"names": []string{"Aluno Um", " Aluno Dois "}}, 201)
	students = append(students[:0:0], call[[]obj](c, "POST", ws+"/classes/"+id(class)+"/students", obj{"names": []string{"Aluno Três"}}, 201)...)
	if len(students) != 3 || students[1]["name"] != "Aluno Dois" || students[2]["roll_number"] != 3.0 {
		t.Fatalf("lista de chamada: %v", students)
	}
	// Uma lista com um nome vazio não entra pela metade.
	call[obj](c, "POST", ws+"/classes/"+id(class)+"/students", obj{"names": []string{"Aluno Quatro", " "}}, 422)
	if got := call[[]obj](c, "GET", ws+"/classes/"+id(class)+"/students", nil, 200); len(got) != 3 {
		t.Errorf("a lista recusada deixou alunos: %v", got)
	}

	// O primeiro bimestre já terminou, o segundo ainda não.
	term1 := call[obj](c, "POST", ws+"/terms", obj{"school_year": 2025, "number": 1, "starts_on": "2025-02-01", "ends_on": "2025-04-15"}, 201)
	call[obj](c, "POST", ws+"/terms", obj{"school_year": 2025, "number": 2, "starts_on": "2025-04-16", "ends_on": "2999-12-31"}, 201)
	call[obj](c, "POST", ws+"/terms", obj{"school_year": 2025, "number": 1, "starts_on": "2025-02-01", "ends_on": "2025-04-15"}, 409)
	otherYear := call[obj](c, "POST", ws+"/terms", obj{"school_year": 2026, "number": 1, "starts_on": "2026-02-01", "ends_on": "2026-04-15"}, 201)

	course := ws + "/courses/" + id(call[obj](c, "POST", ws+"/courses",
		obj{"class_id": id(class), "subject": "Matemática", "planned_periods": 8}, 201))

	// Chamada: guardar outra vez substitui, não soma.
	lesson := call[obj](c, "POST", course+"/lessons", obj{"held_on": "2025-02-03", "starts_at": "07:30", "periods": 2}, 201)
	attendance := ws + "/lessons/" + id(lesson) + "/attendance"
	call[obj](c, "PUT", attendance, obj{"marks": obj{id(students[0]): "absent", id(students[1]): "absent"}}, 200)
	call[obj](c, "PUT", attendance, obj{"marks": obj{id(students[0]): "justified"}}, 200)
	marks := call[obj](c, "GET", attendance, nil, 200)["marks"].(obj)
	if len(marks) != 1 || marks[id(students[0])] != "justified" {
		t.Errorf("chamada: %v", marks)
	}
	call[obj](c, "PUT", attendance, obj{}, 422)
	call[obj](c, "PUT", attendance, obj{"marks": obj{id(students[0]): "atrasado"}}, 422)

	// Notas: prova com peso 2, trabalho com peso 1.
	exam := call[obj](c, "POST", course+"/assessments", obj{"term_id": id(term1), "title": "Prova", "weight": 2}, 201)
	work := call[obj](c, "POST", course+"/assessments", obj{"term_id": id(term1), "title": "Trabalho"}, 201)
	call[obj](c, "POST", course+"/assessments", obj{"term_id": id(otherYear), "title": "Ano errado"}, 422)
	score := func(a, s obj) string { return ws + "/assessments/" + id(a) + "/scores/" + id(s) }
	call[obj](c, "PUT", score(exam, students[0]), obj{"value": 500}, 200)
	call[obj](c, "PUT", score(work, students[0]), obj{"value": 800}, 200)
	call[obj](c, "PUT", score(exam, students[1]), obj{"value": 0}, 200)
	call[obj](c, "PUT", score(exam, students[0]), obj{"value": 1001}, 422)
	call[obj](c, "PUT", score(exam, students[2]), obj{"value": 700}, 200)
	call[obj](c, "DELETE", score(exam, students[2]), nil, 204)

	sum := call[[]student](c, "GET", course+"/summary", nil, 200)
	if len(sum) != 3 {
		t.Fatalf("resumo: %+v", sum)
	}
	// (5,0×2 + 8,0)/3 = 6,0; para fechar em 6,0 precisa de 6,0 no segundo.
	first := sum[0]
	if first.Terms[0].Average == nil || *first.Terms[0].Average != 600 || !first.Terms[0].Closed || first.Terms[1].Closed ||
		first.YearAverage == nil || *first.YearAverage != 600 || first.Outlook.Remaining != 1 || first.Outlook.Needed != 600 {
		t.Errorf("médias do primeiro: %+v", first)
	}
	// Aula de 2 períodos, justificada conta; limite de 25% de 8 = 2.
	if first.Absences.Counted != 2 || first.Absences.Limit != 2 || first.Absences.Level != "near" {
		t.Errorf("faltas do primeiro: %+v", first.Absences)
	}
	// Zero lançado conta; por lançar fica de fora.
	if a := sum[1].Terms[0]; a.Average == nil || *a.Average != 0 || a.Pending != 1 {
		t.Errorf("zero lançado: %+v", a)
	}
	if a := sum[2].Terms[0]; a.Average != nil || a.Pending != 2 {
		t.Errorf("nota apagada: %+v", a)
	}

	// Recuperação substitui a média se for maior.
	recovery := call[obj](c, "POST", course+"/assessments", obj{"term_id": id(term1), "title": "Recuperação", "kind": "recovery"}, 201)
	call[obj](c, "PUT", score(recovery, students[0]), obj{"value": 750}, 200)
	call[obj](c, "PUT", score(recovery, students[1]), obj{"value": 300}, 200)
	sum = call[[]student](c, "GET", course+"/summary", nil, 200)
	if *sum[0].Terms[0].Average != 750 || *sum[1].Terms[0].Average != 300 {
		t.Errorf("recuperação: %+v", sum)
	}

	// Não há convites no espaço pessoal.
	call[obj](c, "POST", ws+"/invites", obj{"email": newEmail(), "role": "teacher"}, 403)
}

// invite convida, confere o e-mail e aceita já com sessão.
func invite(t *testing.T, admin *client, ws, email, role string) *client {
	t.Helper()
	call[obj](admin, "POST", ws+"/invites", obj{"email": email, "role": role}, 201)
	if text := mailTo(t, email); !strings.Contains(text, "/entrar") || strings.Contains(text, "token=") {
		t.Errorf("e-mail do convite: %s", text)
	}
	c := signIn(t, email)
	m := c.me()
	if len(m.Invites) != 1 || m.Invites[0].Role != role || len(m.Workspaces) != 1 {
		t.Fatalf("convite de %s: %+v", role, m)
	}
	call[obj](c, "POST", "/api/invites/"+m.Invites[0].ID+"/accept", nil, 200)
	call[obj](c, "POST", "/api/invites/"+m.Invites[0].ID+"/accept", nil, 404)
	return c
}

// createSchool cria a escola pela linha de comandos e devolve o admin já dentro.
func createSchool(t *testing.T, name string) (admin *client, ws string) {
	t.Helper()
	email := newEmail()
	if out, err := apiCommand("create-school", "-name", name, "-admin", email); err != nil {
		t.Fatalf("create-school: %v\n%s", err, out)
	}
	admin = signIn(t, email)
	invites := admin.me().Invites
	if len(invites) != 1 || invites[0].WorkspaceName != name || invites[0].Role != "admin" {
		t.Fatalf("convite do admin: %+v", invites)
	}
	got := call[obj](admin, "POST", "/api/invites/"+invites[0].ID+"/accept", nil, 200)
	return admin, "/api/workspaces/" + got["workspace_id"].(string)
}

// Numa escola: quem convida, quem cadastra, quem lança e quem só lê.
func TestSchoolRolesAndIsolation(t *testing.T) {
	t.Parallel()
	admin, ws := createSchool(t, "Colégio Exemplo")
	coord := invite(t, admin, ws, newEmail(), "coordinator")
	ana := invite(t, admin, ws, newEmail(), "teacher")
	bruno := invite(t, admin, ws, newEmail(), "teacher")

	// Só o admin convida; ninguém convida quem já é membro.
	call[obj](coord, "POST", ws+"/invites", obj{"email": newEmail(), "role": "teacher"}, 403)
	call[obj](ana, "POST", ws+"/invites", obj{"email": newEmail(), "role": "admin"}, 403)
	call[obj](admin, "POST", ws+"/invites", obj{"email": ana.email, "role": "teacher"}, 403)

	// Só o admin muda as regras de avaliação.
	call[obj](admin, "PATCH", ws, obj{"pass_mark": 700, "recovery": "mean_with_term"}, 200)
	call[obj](coord, "PATCH", ws, obj{"pass_mark": 100}, 403)
	if got := call[obj](ana, "GET", ws, nil, 200); got["pass_mark"] != 700.0 || got["recovery"] != "mean_with_term" {
		t.Errorf("regras: %v", got)
	}

	// A coordenação cadastra; o professor não.
	call[obj](ana, "POST", ws+"/classes", obj{"school_year": 2027, "name": "X"}, 403)
	class := call[obj](coord, "POST", ws+"/classes", obj{"school_year": 2027, "name": "7º A"}, 201)
	students := call[[]obj](coord, "POST", ws+"/classes/"+id(class)+"/students", obj{"names": []string{"Aluno Um"}}, 201)
	term := call[obj](coord, "POST", ws+"/terms", obj{"school_year": 2027, "number": 1, "starts_on": "2027-02-01", "ends_on": "2027-04-15"}, 201)
	course := ws + "/courses/" + id(call[obj](coord, "POST", ws+"/courses",
		obj{"class_id": id(class), "teacher_id": ana.me().ID, "subject": "Matemática"}, 201))
	call[obj](ana, "POST", ws+"/classes/"+id(class)+"/students", obj{"names": []string{"Intruso"}}, 403)

	// A professora da matéria lança.
	lesson := call[obj](ana, "POST", course+"/lessons", obj{"held_on": "2027-02-02", "starts_at": "07:30"}, 201)
	attendance := ws + "/lessons/" + id(lesson) + "/attendance"
	mark := obj{"marks": obj{id(students[0]): "absent"}}
	call[obj](ana, "PUT", attendance, mark, 200)
	exam := call[obj](ana, "POST", course+"/assessments", obj{"term_id": id(term), "title": "Prova"}, 201)
	score := ws + "/assessments/" + id(exam) + "/scores/" + id(students[0])
	call[obj](ana, "PUT", score, obj{"value": 800}, 200)

	// A coordenação lê o diário, mas não o escreve.
	call[[]obj](coord, "GET", course+"/summary", nil, 200)
	call[obj](coord, "PUT", attendance, mark, 403)
	call[obj](coord, "PUT", score, obj{"value": 1000}, 403)
	call[obj](coord, "POST", course+"/lessons", obj{"held_on": "2027-02-03", "starts_at": "07:30"}, 403)

	// O outro professor não vê nada disto, mesmo com os IDs.
	if got := call[[]obj](bruno, "GET", ws+"/classes", nil, 200); len(got) != 0 {
		t.Errorf("Bruno vê turmas: %v", got)
	}
	call[obj](bruno, "GET", course+"/summary", nil, 404)
	call[obj](bruno, "GET", attendance, nil, 404)
	call[obj](bruno, "PUT", attendance, mark, 404)
	call[obj](bruno, "PUT", score, obj{"value": 0}, 404)

	// Outra escola: o admin dela não entra, nem usa IDs de cá no espaço dele.
	outsider, other := createSchool(t, "Outra Escola")
	for _, path := range []string{"", "/members", "/classes", "/classes/" + id(class) + "/students"} {
		call[obj](outsider, "GET", ws+path, nil, 404)
	}
	call[obj](outsider, "GET", other+strings.TrimPrefix(course, ws)+"/summary", nil, 404)
	call[obj](outsider, "PUT", other+strings.TrimPrefix(score, ws), obj{"value": 0}, 404)
	call[obj](outsider, "POST", other+"/courses", obj{"class_id": id(class), "subject": "História"}, 422)

	// Ninguém aceita um convite feito a outra pessoa.
	guest := newEmail()
	inv := call[obj](admin, "POST", ws+"/invites", obj{"email": guest, "role": "admin"}, 201)
	call[obj](outsider, "POST", "/api/invites/"+id(inv)+"/accept", nil, 404)

	// Quem sai da escola perde o acesso com a sessão ainda aberta.
	execSQL(t, "update memberships set ended_at = now() where user_id = $1 and role = 'teacher'", ana.me().ID)
	call[obj](ana, "GET", ws+"/classes", nil, 404)
	if m := ana.me(); len(m.Workspaces) != 1 {
		t.Errorf("Ana ainda vê a escola: %+v", m)
	}
}
