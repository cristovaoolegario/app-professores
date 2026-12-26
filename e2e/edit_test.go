//go:build e2e

package e2e

import (
	"testing"
)

// diary é uma turma pronta a editar, com uma aula, uma prova e dois alunos.
type diary struct {
	ws, class, course, term, lesson, exam string // caminhos
	termID, classID, courseID             string
	students                              []obj
}

// newDiary cadastra com manager e lança com teacher (podem ser a mesma pessoa).
func newDiary(manager, teacher *client, ws string) (d diary) {
	manager.t.Helper()
	d.ws = ws
	d.classID = id(call[obj](manager, "POST", ws+"/classes", obj{"school_year": 2025, "name": "7º A"}, 201))
	d.class = ws + "/classes/" + d.classID
	d.students = call[[]obj](manager, "POST", d.class+"/students", obj{"names": []string{"Aluno Um", "Aluno Dois"}}, 201)
	d.termID = id(call[obj](manager, "POST", ws+"/terms",
		obj{"school_year": 2025, "number": 1, "starts_on": "2025-02-01", "ends_on": "2025-04-15"}, 201))
	d.term = ws + "/terms/" + d.termID
	d.courseID = id(call[obj](manager, "POST", ws+"/courses",
		obj{"class_id": d.classID, "teacher_id": teacher.me().ID, "subject": "Matemática"}, 201))
	d.course = ws + "/courses/" + d.courseID
	d.lesson = ws + "/lessons/" + id(call[obj](teacher, "POST", d.course+"/lessons",
		obj{"held_on": "2025-02-03", "starts_at": "07:30", "topic": "Frações"}, 201))
	d.exam = ws + "/assessments/" + id(call[obj](teacher, "POST", d.course+"/assessments",
		obj{"term_id": d.termID, "title": "Prova", "held_on": "2025-03-10"}, 201))
	call[obj](teacher, "PUT", d.lesson+"/attendance", obj{"marks": obj{id(d.students[0]): "absent"}}, 200)
	call[obj](teacher, "PUT", d.exam+"/scores/"+id(d.students[0]), obj{"value": 800}, 200)
	return d
}

func expect(t *testing.T, got obj, want obj) {
	t.Helper()
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: %v, esperava %v", k, got[k], v)
		}
	}
}

// Quem dá aulas sozinho corrige tudo o que cadastrou.
func TestEdits(t *testing.T) {
	t.Parallel()
	c := signIn(t, newEmail())
	d := newDiary(c, c, c.personal())
	patch := func(path string, in obj) obj {
		t.Helper()
		return call[obj](c, "PATCH", path, in, 200)
	}

	// Conteúdo da aula. O que não vem fica; null apaga.
	expect(t, patch(d.lesson, obj{"content_taught": "Frações equivalentes\nExercícios 1 a 5"}),
		obj{"content_taught": "Frações equivalentes\nExercícios 1 a 5", "topic": "Frações", "held_on": "2025-02-03", "starts_at": "07:30:00"})
	expect(t, patch(d.lesson, obj{"topic": nil, "held_on": "2025-02-04", "starts_at": "09:00", "periods": 2}),
		obj{"topic": nil, "content_taught": "Frações equivalentes\nExercícios 1 a 5", "held_on": "2025-02-04", "starts_at": "09:00:00", "periods": 2.0})
	call[obj](c, "PATCH", d.lesson, obj{"periods": 0}, 422)
	call[obj](c, "PATCH", d.lesson, obj{"tema": "x"}, 400)
	call[obj](c, "POST", d.course+"/lessons", obj{"held_on": "2025-02-05", "starts_at": "09:00"}, 201)
	call[obj](c, "PATCH", d.lesson, obj{"held_on": "2025-02-05"}, 409) // já há aula a essa hora

	// Avaliação: o máximo não desce abaixo de uma nota lançada.
	expect(t, patch(d.exam, obj{"title": " Prova 1 ", "weight": 3, "held_on": nil}),
		obj{"title": "Prova 1", "weight": 3.0, "held_on": nil, "max_score": 1000.0, "term_id": d.termID})
	call[obj](c, "PATCH", d.exam, obj{"max_score": 700}, 422)
	expect(t, patch(d.exam, obj{"max_score": 800}), obj{"max_score": 800.0})
	if s := call[[]student](c, "GET", d.course+"/summary", nil, 200)[0]; s.Terms[0].Average == nil || *s.Terms[0].Average != 1000 || s.Absences.Counted != 2 {
		t.Errorf("resumo depois das correções: %+v", s)
	}
	other := id(call[obj](c, "POST", d.ws+"/terms", obj{"school_year": 2026, "number": 1, "starts_on": "2026-02-01", "ends_on": "2026-04-15"}, 201))
	call[obj](c, "PATCH", d.exam, obj{"term_id": other}, 422)

	// Período, matéria e aluno.
	expect(t, patch(d.term, obj{"ends_on": "2025-04-30"}), obj{"starts_on": "2025-02-01", "ends_on": "2025-04-30"})
	call[obj](c, "PATCH", d.term, obj{"ends_on": "2025-01-01"}, 422)
	call[obj](c, "DELETE", d.term, nil, 409)
	call[obj](c, "DELETE", d.ws+"/terms/"+other, nil, 204)
	expect(t, patch(d.course, obj{"subject": "Álgebra", "color": "#1A2b3C", "planned_periods": 80}),
		obj{"subject": "Álgebra", "color": "#1A2b3C", "planned_periods": 80.0, "teacher_id": c.me().ID})
	call[obj](c, "PATCH", d.course, obj{"color": "red;x"}, 422)
	expect(t, patch(d.ws+"/students/"+id(d.students[0]), obj{"name": "Aluno Primeiro"}), obj{"name": "Aluno Primeiro"})
	call[obj](c, "PATCH", d.ws+"/students/"+id(d.students[0]), obj{"name": " "}, 422)

	// Turma: nome, ano (só sem avaliações) e arquivo.
	expect(t, patch(d.class, obj{"name": "7º B", "school_name": "Colégio Exemplo"}),
		obj{"name": "7º B", "school_name": "Colégio Exemplo", "school_year": 2025.0, "archived_at": nil})
	expect(t, patch(d.class, obj{"school_name": nil}), obj{"name": "7º B", "school_name": nil})
	call[obj](c, "PATCH", d.class, obj{"school_year": 2026}, 409)
	count := func(path string) int {
		t.Helper()
		return len(call[[]obj](c, "GET", d.ws+path, nil, 200))
	}
	archivedAt := patch(d.class, obj{"archived": true})["archived_at"]
	if archivedAt == nil || patch(d.class, obj{"archived": true})["archived_at"] != archivedAt {
		t.Error("arquivar outra vez não devia mudar a data")
	}
	if count("/classes") != 0 || count("/courses") != 0 || count("/classes?archived=true") != 1 || count("/courses?archived=true") != 1 {
		t.Error("a turma arquivada devia estar só na lista das arquivadas")
	}
	expect(t, patch(d.class, obj{"archived": false}), obj{"archived_at": nil})
	if count("/classes") != 1 {
		t.Error("a turma devia ter voltado")
	}

	// Apagar, de dentro para fora.
	call[obj](c, "DELETE", d.lesson, nil, 204)
	call[obj](c, "GET", d.lesson+"/attendance", nil, 404)
	call[obj](c, "DELETE", d.exam, nil, 204)
	call[obj](c, "DELETE", d.exam, nil, 404)
	patch(d.class, obj{"school_year": 2026}) // já não tem avaliações
	call[obj](c, "DELETE", d.ws+"/students/"+id(d.students[1]), nil, 204)
	if count("/classes/"+d.classID+"/students") != 1 {
		t.Error("o aluno apagado continua na turma")
	}
	call[obj](c, "DELETE", d.course, nil, 204)
	call[obj](c, "DELETE", d.class, nil, 204)
	call[obj](c, "DELETE", d.class, nil, 404)
}

// Um aluno que sai fica na lista e no resumo, com o que já tinha.
func TestStudentLeaves(t *testing.T) {
	t.Parallel()
	c := signIn(t, newEmail())
	d := newDiary(c, c, c.personal())
	enrollment := d.class + "/students/" + id(d.students[0])

	expect(t, call[obj](c, "PATCH", enrollment, obj{"left_on": "2025-03-20"}, 200), obj{"left_on": "2025-03-20", "roll_number": 1.0})
	list := call[[]obj](c, "GET", d.class+"/students", nil, 200)
	if len(list) != 2 || list[0]["left_on"] != "2025-03-20" || list[1]["left_on"] != nil {
		t.Errorf("lista: %v", list)
	}
	if s := call[[]student](c, "GET", d.course+"/summary", nil, 200); len(s) != 2 || s[0].Terms[0].Average == nil || *s[0].Terms[0].Average != 800 {
		t.Errorf("resumo: %+v", s)
	}
	// Mudar o número não desfaz a saída; null desfaz.
	expect(t, call[obj](c, "PATCH", enrollment, obj{"roll_number": 9}, 200), obj{"left_on": "2025-03-20", "roll_number": 9.0})
	call[obj](c, "PATCH", enrollment, obj{"roll_number": 2}, 409)
	expect(t, call[obj](c, "PATCH", enrollment, obj{"left_on": nil}, 200), obj{"left_on": nil})
}

// Numa escola, cada papel só corrige o que é seu.
func TestEditPermissions(t *testing.T) {
	t.Parallel()
	admin, ws := createSchool(t, "Colégio Exemplo")
	coord := invite(t, admin, ws, newEmail(), "coordinator")
	ana := invite(t, admin, ws, newEmail(), "teacher")
	bruno := invite(t, admin, ws, newEmail(), "teacher")
	d := newDiary(coord, ana, ws)
	stud := ws + "/students/" + id(d.students[0])
	enrollment := d.class + "/students/" + id(d.students[0])

	// Cadastro: a coordenação corrige; a professora não, embora o veja.
	for path, in := range map[string]obj{
		d.class: {"name": "7º C"}, d.course: {"subject": "Álgebra"}, d.term: {"ends_on": "2025-04-20"},
		stud: {"name": "Aluno Novo"}, enrollment: {"left_on": "2025-03-01"},
	} {
		call[obj](ana, "PATCH", path, in, 403)
		call[obj](coord, "PATCH", path, in, 200)
	}
	// Diário: ao contrário.
	for path, in := range map[string]obj{d.lesson: {"content_taught": "Frações"}, d.exam: {"weight": 2}} {
		call[obj](coord, "PATCH", path, in, 403)
		call[obj](coord, "DELETE", path, nil, 403)
		call[obj](bruno, "PATCH", path, in, 404)
		call[obj](bruno, "DELETE", path, nil, 404)
		call[obj](ana, "PATCH", path, in, 200)
	}
	// Só o admin apaga o cadastro.
	for _, path := range []string{stud, d.course, d.class} {
		call[obj](ana, "DELETE", path, nil, 403)
		call[obj](coord, "DELETE", path, nil, 403)
	}
	call[obj](ana, "DELETE", d.term, nil, 403)

	// Com os IDs desta escola, o admin de outra não muda nada.
	outsider, other := createSchool(t, "Outra Escola")
	for _, path := range []string{"/classes/" + d.classID, "/courses/" + d.courseID, "/terms/" + d.termID} {
		call[obj](outsider, "PATCH", ws+path, obj{}, 404)
		call[obj](outsider, "PATCH", other+path, obj{}, 404)
		call[obj](outsider, "DELETE", other+path, nil, 404)
	}
	call[obj](coord, "PATCH", d.course, obj{"teacher_id": outsider.me().ID}, 422)

	// Entregar a matéria passa também o diário.
	call[obj](coord, "PATCH", d.course, obj{"teacher_id": bruno.me().ID}, 200)
	call[obj](bruno, "PATCH", d.lesson, obj{"topic": "Decimais"}, 200)
	call[obj](ana, "PATCH", d.lesson, obj{"topic": "Decimais"}, 404)
	call[obj](admin, "DELETE", d.class, nil, 204)
}

func TestMemberLeaves(t *testing.T) {
	t.Parallel()
	admin, ws := createSchool(t, "Colégio Exemplo")
	coord := invite(t, admin, ws, newEmail(), "coordinator")
	ana := invite(t, admin, ws, newEmail(), "teacher")
	bruno := invite(t, admin, ws, newEmail(), "teacher")
	d := newDiary(coord, ana, ws)
	member := func(c *client) string { return ws + "/members/" + c.me().ID }

	// Só o admin tira os outros.
	call[obj](coord, "DELETE", member(ana), nil, 403)
	call[obj](ana, "DELETE", member(bruno), nil, 403)

	// Qualquer um sai por si; o espaço nunca fica sem admin.
	call[obj](bruno, "DELETE", member(bruno), nil, 200)
	call[obj](bruno, "GET", ws, nil, 404)
	call[obj](admin, "DELETE", member(admin), nil, 409)
	call[obj](admin, "GET", ws, nil, 200) // a tentativa não o tirou
	call[obj](ana, "DELETE", ana.personal()+"/members/"+ana.me().ID, nil, 409)

	// Ana sai: a resposta diz que matérias ficam por entregar e o diário fica.
	left := call[struct {
		Courses []obj `json:"courses_without_teacher"`
	}](admin, "DELETE", member(ana), nil, 200)
	if len(left.Courses) != 1 || id(left.Courses[0]) != d.courseID {
		t.Errorf("matérias por entregar: %+v", left)
	}
	call[obj](admin, "DELETE", member(ana), nil, 404)
	call[obj](ana, "GET", d.course+"/summary", nil, 404)
	if s := call[[]student](coord, "GET", d.course+"/summary", nil, 200); *s[0].Terms[0].Average != 800 {
		t.Errorf("o diário da Ana: %+v", s)
	}
	call[obj](coord, "PATCH", d.course, obj{"teacher_id": ana.me().ID}, 422)
	call[obj](coord, "POST", ws+"/courses", obj{"class_id": d.classID, "teacher_id": ana.me().ID, "subject": "História"}, 422)

	// Convidada de novo, volta ao que era dela.
	call[obj](admin, "POST", ws+"/invites", obj{"email": ana.email, "role": "teacher"}, 201)
	call[obj](ana, "POST", "/api/invites/"+ana.me().Invites[0].ID+"/accept", nil, 200)
	call[[]student](ana, "GET", d.course+"/summary", nil, 200)

	// Um convite enviado por engano pode ser anulado.
	guest := signIn(t, newEmail())
	inv := call[obj](admin, "POST", ws+"/invites", obj{"email": guest.email, "role": "admin"}, 201)
	call[obj](coord, "GET", ws+"/invites", nil, 403)
	call[obj](coord, "DELETE", ws+"/invites/"+id(inv), nil, 403)
	if got := call[[]obj](admin, "GET", ws+"/invites", nil, 200); len(got) != 1 || got[0]["email"] != guest.email {
		t.Errorf("convites pendentes: %v", got)
	}
	call[obj](admin, "DELETE", ws+"/invites/"+id(inv), nil, 204)
	call[obj](guest, "POST", "/api/invites/"+id(inv)+"/accept", nil, 404)
}
