//go:build e2e

package e2e

import (
	"fmt"
	"slices"
	"testing"
)

type history struct {
	Items []struct {
		ID        int
		Action    string
		Actor     *string
		Target    *string
		Previous  *string
		ClassName *string `json:"class_name"`
	}
	More bool
}

func TestHistory(t *testing.T) {
	t.Parallel()
	admin, ws := createSchool(t, "Colégio Exemplo")
	call[obj](admin, "PATCH", "/api/me", obj{"name": "Diana Prado"}, 200)
	ana := invite(t, admin, ws, newEmail(), "teacher")
	call[obj](ana, "PATCH", "/api/me", obj{"name": "Ana Reis"}, 200)
	coord := invite(t, admin, ws, newEmail(), "coordinator")
	d := newDiary(coord, ana, ws)
	get := func() history { t.Helper(); return call[history](admin, "GET", ws+"/history", nil, 200) }
	actions := func(n int) (out []string) {
		t.Helper()
		for _, e := range get().Items[:n] {
			out = append(out, e.Action)
		}
		return out
	}
	if got := actions(5); !slices.Equal(got, []string{"joined", "invited", "joined", "invited", "joined"}) {
		t.Errorf("convites: %v", got)
	}

	// Só o admin o vê; o de uma escola não aparece noutra.
	call[obj](coord, "GET", ws+"/history", nil, 403)
	call[obj](ana, "GET", ws+"/history", nil, 403)
	call[obj](signIn(t, newEmail()), "GET", ws+"/history", nil, 404)
	call[obj](admin, "GET", ws+"/history?before=x", nil, 422)
	other, otherWS := createSchool(t, "Outra Escola")
	if got := call[history](other, "GET", otherWS+"/history", nil, 200); len(got.Items) != 1 {
		t.Errorf("a outra escola vê %+v", got)
	}

	// O que não muda nada, ou é recusado, não fica registado.
	before := len(get().Items)
	call[obj](coord, "PATCH", d.course, obj{"subject": "Matemática"}, 200)
	call[obj](admin, "PATCH", ws+"/members/"+ana.me().ID, obj{"role": "teacher"}, 200)
	call[obj](admin, "PATCH", ws+"/members/"+admin.me().ID, obj{"role": "teacher"}, 409)
	call[obj](coord, "POST", ws+"/classes", obj{"school_year": 2027, "name": "9º A"}, 201)
	if n := len(get().Items); n != before {
		t.Errorf("registou %d mudanças a mais", n-before)
	}

	call[obj](coord, "PATCH", d.course, obj{"teacher_id": coord.me().ID}, 200)
	call[obj](admin, "PATCH", ws, obj{"pass_mark": 700}, 200)
	call[obj](coord, "PATCH", ws+"/classes/"+d.classID, obj{"archived": true}, 200)
	call[obj](coord, "PATCH", ws+"/classes/"+d.classID, obj{"archived": false}, 200)
	call[obj](admin, "DELETE", ws+"/students/"+id(d.students[0]), nil, 204)
	call[obj](admin, "DELETE", ws+"/classes/"+d.classID, nil, 204) // com a matéria: é uma linha só
	call[obj](admin, "DELETE", ws+"/members/"+ana.me().ID, nil, 200)
	want := []string{"left", "class_deleted", "student_deleted", "class_reopened", "class_archived", "rules_changed", "course_handed"}
	if got := actions(7); !slices.Equal(got, want) {
		t.Errorf("mudanças: %v", got)
	}
	items := get().Items
	if e := items[0]; *e.Actor != "Diana Prado" || *e.Target != "Ana Reis" {
		t.Errorf("saída: %+v", e)
	}
	if e := items[6]; *e.Previous != "Ana Reis" {
		t.Errorf("entrega: %+v", e)
	}

	// Quem exclui a conta deixa de ter nome aqui.
	call[obj](ana, "DELETE", "/api/me", obj{"email": ana.email}, 204)
	if e := get().Items[0]; e.Target != nil {
		t.Errorf("ficou o nome: %+v", e)
	}

	// Ao fim de um ano desaparece, e a mudança seguinte apaga-o.
	wsID := ws[len("/api/workspaces/"):]
	execSQL(t, "update history set at = now() - interval '13 months' where workspace_id = $1", wsID)
	if n := len(get().Items); n != 0 {
		t.Errorf("ainda se veem %d linhas antigas", n)
	}
	call[obj](admin, "PATCH", ws, obj{"pass_mark": 600}, 200)
	if n := count(t, "select count(*) from history where workspace_id = $1", wsID); n != 1 {
		t.Errorf("ficaram %d linhas", n)
	}
}

func TestScreenHistory(t *testing.T) {
	t.Parallel()
	for _, s := range []screen{phone, desktop} {
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			m := newMarina(t)
			call[obj](m.admin, "PATCH", "/api/me", obj{"name": "Diana Prado"}, 200)
			rui := invite(t, m.admin, m.school, newEmail(), "teacher")
			call[obj](rui, "PATCH", "/api/me", obj{"name": "Rui Nunes"}, 200)
			for i := range 20 {
				call[obj](m.admin, "PATCH", m.school, obj{"pass_mark": 500 + i}, 200)
			}
			p := newTab(t, s, m.admin)
			p.open(team(m.school))
			p.click("button", "Mudar papel: Rui Nunes")
			p.choose("Papel", "Coordenação")
			p.click("button", "Salvar")
			p.sees(p.Locator(".team > [role=status]"), "O papel de Rui Nunes agora é")
			p.click("button", "Tirar: Marina Alves")
			p.click("button", "Tirar da equipe")
			p.click("button", "Entregar: 7º A, Matemática")
			p.choose("Quem passa a dar a matéria", "Rui Nunes")
			p.click("button", "Entregar")
			p.sees(p.Locator(".team > [role=status]"), "agora é de Rui Nunes")

			box := p.role("region", "Histórico")
			p.click("button", "Ver histórico")
			rows := box.GetByRole("listitem")
			must(t, expectUI.Locator(rows).ToHaveCount(20))
			for i, want := range []string{
				"Diana Prado passou 7º A, Matemática de Marina Alves para Rui Nunes.",
				"Diana Prado tirou Marina Alves da equipe.",
				"Diana Prado mudou o papel de Rui Nunes: de Professor ou professora para Coordenação.",
				"Diana Prado mudou o nome ou as regras da escola.",
			} {
				p.sees(rows.Nth(i), want)
			}
			p.click("button", "Ver mais")
			p.sees(rows.Last(), "Diana Prado entrou na equipe: Administração.")
			p.sees(box, "Rui Nunes entrou na equipe: Professor ou professora.")
			p.hidden(p.role("button", "Ver mais"))
			if n, err := rows.Count(); err != nil || n != 28 {
				t.Errorf("linhas: %s", fmt.Sprint(n, err))
			}

			// A coordenação não o vê.
			c := newTab(t, s, rui)
			c.open(team(m.school))
			c.heading("Equipe")
			c.hidden(c.role("region", "Histórico"))
		})
	}
}
