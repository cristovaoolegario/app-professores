//go:build e2e

package e2e

import (
	"strings"
	"testing"
)

type week struct {
	Monday string
	Items  []struct {
		Day, Subject      string
		StartsAt          string  `json:"starts_at"`
		EndsAt            *string `json:"ends_at"`
		SlotID            *string `json:"slot_id"`
		LessonID          *string `json:"lesson_id"`
		ClassName         string  `json:"class_name"`
		SchoolName        *string `json:"school_name"`
		Topic             *string
		AttendanceTakenAt *string `json:"attendance_taken_at"`
	}
}

// list resume a semana: dia, hora, matéria e se vem do horário ou de uma aula.
func (w week) list() string {
	var out []string
	for _, i := range w.Items {
		s := i.Day[5:] + " " + i.StartsAt[:5] + " " + i.Subject
		if i.SlotID == nil {
			s += " extra"
		}
		if i.LessonID != nil {
			s += " registada"
		}
		out = append(out, s)
	}
	return strings.Join(out, "; ")
}

func (c *client) week(ws, date string) week {
	c.t.Helper()
	return call[week](c, "GET", ws+"/week?date="+date, nil, 200)
}

func TestTimetable(t *testing.T) {
	t.Parallel()
	c := signIn(t, newEmail())
	ws := c.personal()
	class := call[obj](c, "POST", ws+"/classes", obj{"school_year": 2027, "name": "7º A", "school_name": "Colégio Exemplo"}, 201)
	newCourse := func(subject string) string {
		return ws + "/courses/" + id(call[obj](c, "POST", ws+"/courses", obj{"class_id": id(class), "subject": subject}, 201))
	}
	maths, science := newCourse("Matemática"), newCourse("Ciências")

	// Segunda às 7:30, de 1 de fevereiro a 15 de março de 2027 (duas segundas-feiras).
	slot := call[obj](c, "POST", maths+"/timetable", obj{"weekday": 1, "starts_at": "07:30", "ends_at": "08:20",
		"valid_from": "2027-02-01", "valid_until": "2027-03-15"}, 201)
	// Aulas seguidas e matérias diferentes à mesma hora podem.
	call[obj](c, "POST", maths+"/timetable", obj{"weekday": 1, "starts_at": "08:20", "ends_at": "09:10", "valid_from": "2027-02-01"}, 201)
	call[obj](c, "POST", science+"/timetable", obj{"weekday": 1, "starts_at": "07:30", "ends_at": "08:20", "valid_from": "2027-02-01"}, 201)
	sunday := call[obj](c, "POST", science+"/timetable", obj{"weekday": 7, "starts_at": "10:00", "ends_at": "11:00", "valid_from": "2027-02-01"}, 201)

	// A mesma matéria duas vezes ao mesmo tempo, não.
	overlap := obj{"weekday": 1, "starts_at": "08:00", "ends_at": "08:30", "valid_from": "2027-03-15"}
	call[obj](c, "POST", maths+"/timetable", overlap, 409)
	for name, bad := range map[string]obj{
		"dia 8":            {"weekday": 8, "starts_at": "07:30", "ends_at": "08:20"},
		"acaba antes":      {"weekday": 2, "starts_at": "08:20", "ends_at": "07:30"},
		"hora inválida":    {"weekday": 2, "starts_at": "25:00", "ends_at": "26:00"},
		"sem hora":         {"weekday": 2},
		"datas invertidas": {"weekday": 2, "starts_at": "07:30", "ends_at": "08:20", "valid_from": "2027-02-02", "valid_until": "2027-02-01"},
	} {
		t.Log(name)
		call[obj](c, "POST", maths+"/timetable", bad, 422)
	}

	// Qualquer dia dá a semana inteira, de segunda a domingo.
	const full = "02-01 07:30 Ciências; 02-01 07:30 Matemática; 02-01 08:20 Matemática; 02-07 10:00 Ciências"
	for _, date := range []string{"2027-02-01", "2027-02-04", "2027-02-07"} {
		if w := c.week(ws, date); w.Monday != "2027-02-01" || w.list() != full {
			t.Errorf("semana de %s: %s: %s", date, w.Monday, w.list())
		}
	}
	first := c.week(ws, "2027-02-01").Items[0]
	if first.ClassName != "7º A" || first.SchoolName == nil || *first.SchoolName != "Colégio Exemplo" || *first.EndsAt != "08:20:00" {
		t.Errorf("dados da aula: %+v", first)
	}
	// A validade inclui o último dia; antes do início e depois do fim não há aula.
	for date, want := range map[string]string{
		"2027-01-25": "",
		"2027-03-15": strings.ReplaceAll(strings.ReplaceAll(full, "02-01", "03-15"), "02-07", "03-21"),
		"2027-03-22": "03-22 07:30 Ciências; 03-22 08:20 Matemática; 03-28 10:00 Ciências",
	} {
		if got := c.week(ws, date).list(); got != want {
			t.Errorf("semana de %s: %q, esperava %q", date, got, want)
		}
	}
	call[obj](c, "GET", ws+"/week?date=ontem", nil, 422)
	call[obj](c, "GET", ws+"/week?date=infinity", nil, 422)
	call[week](c, "GET", ws+"/week", nil, 200)

	// A aula registada à hora do horário junta-se a ele; a reposição aparece à parte.
	lesson := call[obj](c, "POST", maths+"/lessons", obj{"held_on": "2027-02-01", "starts_at": "07:30", "topic": "Frações"}, 201)
	call[obj](c, "PUT", ws+"/lessons/"+id(lesson)+"/attendance", obj{"marks": obj{}}, 200)
	call[obj](c, "POST", maths+"/lessons", obj{"held_on": "2027-02-03", "starts_at": "14:00"}, 201)
	w := c.week(ws, "2027-02-01")
	if got, want := w.list(), "02-01 07:30 Ciências; 02-01 07:30 Matemática registada; 02-01 08:20 Matemática; "+
		"02-03 14:00 Matemática extra registada; 02-07 10:00 Ciências"; got != want {
		t.Errorf("com aulas: %q, esperava %q", got, want)
	}
	if i := w.Items[1]; i.Topic == nil || *i.Topic != "Frações" || i.AttendanceTakenAt == nil || w.Items[2].AttendanceTakenAt != nil {
		t.Errorf("tema e chamada: %+v", w.Items)
	}

	// Editar mantém o início se ele não vier; apagar tira da semana.
	edited := call[obj](c, "PUT", ws+"/timetable/"+id(slot), obj{"weekday": 2, "starts_at": "07:30", "ends_at": "08:20"}, 200)
	if edited["valid_from"] != "2027-02-01" || edited["valid_until"] != nil {
		t.Errorf("editado: %v", edited)
	}
	call[obj](c, "PUT", ws+"/timetable/"+id(slot), obj{"weekday": 1, "starts_at": "08:30", "ends_at": "09:00"}, 409)
	call[obj](c, "DELETE", ws+"/timetable/"+id(sunday), nil, 204)
	call[obj](c, "DELETE", ws+"/timetable/"+id(sunday), nil, 404)
	if got, want := c.week(ws, "2027-02-08").list(), "02-08 07:30 Ciências; 02-08 08:20 Matemática; 02-09 07:30 Matemática"; got != want {
		t.Errorf("depois de editar: %q, esperava %q", got, want)
	}
	if got := call[[]obj](c, "GET", ws+"/timetable", nil, 200); len(got) != 3 {
		t.Errorf("lista: %v", got)
	}

	// Turma arquivada sai das semanas seguintes, mas as aulas dadas ficam.
	// (A das 7:30 conta como extra porque o horário dela passou para terça.)
	execSQL(t, "update classes set archived_at = '2027-02-02 12:00Z' where id = $1", id(class))
	if got, want := c.week(ws, "2027-02-01").list(), "02-01 07:30 Ciências; 02-01 07:30 Matemática extra registada; "+
		"02-01 08:20 Matemática; 02-03 14:00 Matemática extra registada"; got != want {
		t.Errorf("arquivada: %q, esperava %q", got, want)
	}
	if got := c.week(ws, "2027-02-08").list(); got != "" {
		t.Errorf("semana depois de arquivar: %q", got)
	}
}

// A coordenação e o professor da matéria mexem no horário; os outros não o veem.
func TestTimetablePermissions(t *testing.T) {
	t.Parallel()
	admin, ws := createSchool(t, "Colégio Exemplo")
	ana := invite(t, admin, ws, newEmail(), "teacher")
	bruno := invite(t, admin, ws, newEmail(), "teacher")
	class := call[obj](admin, "POST", ws+"/classes", obj{"school_year": 2027, "name": "7º A"}, 201)
	course := "/courses/" + id(call[obj](admin, "POST", ws+"/courses",
		obj{"class_id": id(class), "teacher_id": ana.me().ID, "subject": "Matemática"}, 201))

	at := func(hour string) obj {
		return obj{"weekday": 1, "starts_at": hour + ":00", "ends_at": hour + ":50", "valid_from": "2027-02-01"}
	}
	slot := ws + "/timetable/" + id(call[obj](admin, "POST", ws+course+"/timetable", at("07"), 201))
	call[obj](ana, "POST", ws+course+"/timetable", at("08"), 201)
	call[obj](ana, "PUT", slot, at("09"), 200)
	for _, c := range []*client{admin, ana} {
		if got := c.week(ws, "2027-02-01").list(); got != "02-01 08:00 Matemática; 02-01 09:00 Matemática" {
			t.Errorf("semana: %q", got)
		}
	}

	call[obj](bruno, "POST", ws+course+"/timetable", at("10"), 404)
	call[obj](bruno, "PUT", slot, at("10"), 404)
	call[obj](bruno, "DELETE", slot, nil, 404)
	if got := bruno.week(ws, "2027-02-01").list(); got != "" {
		t.Errorf("Bruno vê a semana da Ana: %q", got)
	}
	// Outra pessoa, no espaço dela, com os IDs de cá.
	outsider := signIn(t, newEmail())
	own := outsider.personal()
	call[obj](outsider, "GET", ws+"/week", nil, 404)
	call[obj](outsider, "POST", own+course+"/timetable", at("10"), 404)
	call[obj](outsider, "DELETE", own+strings.TrimPrefix(slot, ws), nil, 404)
}
