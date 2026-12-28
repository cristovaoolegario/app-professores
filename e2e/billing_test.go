//go:build e2e

package e2e

import (
	"slices"
	"testing"
	"time"

	pw "github.com/mxschmitt/playwright-go"
)

// private é um aluno particular; taught dá uma aula com a chamada feita.
type private struct {
	c           *client
	ws, course  string
	id, student string
}

func newPrivate(c *client, name string) private {
	c.t.Helper()
	ws := c.personal()
	k := id(call[obj](c, "POST", ws+"/classes", obj{"school_year": 2027, "name": name}, 201))
	s := id(call[[]obj](c, "POST", ws+"/classes/"+k+"/students", obj{"names": []string{name}}, 201)[0])
	course := id(call[obj](c, "POST", ws+"/courses", obj{"class_id": k, "subject": "Reforço"}, 201))
	call[obj](c, "PATCH", ws+"/classes/"+k+"/students/"+s, obj{"joined_on": "2025-01-01"}, 200)
	return private{c: c, ws: ws, course: ws + "/courses/" + course, id: course, student: s}
}

func (p private) taught(day string, marks obj) (lesson string) {
	p.c.t.Helper()
	lesson = p.ws + "/lessons/" + id(call[obj](p.c, "POST", p.course+"/lessons", obj{"held_on": day, "starts_at": "16:30"}, 201))
	call[obj](p.c, "PUT", lesson+"/attendance", obj{"marks": marks}, 200)
	return lesson
}

// month devolve a conta de um mês, ou nil.
func (p private) month(m string) obj {
	p.c.t.Helper()
	for _, x := range call[obj](p.c, "GET", p.ws+"/billing", nil, 200)["months"].([]any) {
		if o := x.(obj); o["month"] == m+"-01" && o["course_id"] == p.id {
			return o
		}
	}
	return nil
}

func TestBilling(t *testing.T) {
	t.Parallel()
	c := signIn(t, newEmail())
	lia := newPrivate(c, "Lia")
	price := func(from string, cents any, status int) {
		t.Helper()
		call[obj](c, "PUT", lia.course+"/prices/"+from, obj{"cents": cents}, status)
	}
	pay := func(month string, cents, status int) {
		t.Helper()
		call[obj](c, "PUT", lia.course+"/payments/"+month, obj{"cents": cents, "paid_on": "2025-06-30"}, status)
	}
	lia.taught("2025-05-06", obj{})
	lia.taught("2025-06-03", obj{lia.student: "absent"})
	last := lia.taught("2025-06-17", obj{})
	call[obj](c, "POST", lia.course+"/lessons", obj{"held_on": "2025-06-24", "starts_at": "16:30"}, 201) // sem chamada: não conta
	expect(t, lia.month("2025-06"), obj{"total": 0.0, "unpriced": 2.0, "absences": 1.0})
	pay("2025-06", 0, 422)

	// O valor muda a meio de junho; maio fica como estava.
	price("2025-05-01", 8000, 200)
	price("2025-06-10", 9050, 200)
	expect(t, lia.month("2025-05"), obj{"total": 8000.0, "unpriced": 0.0})
	expect(t, lia.month("2025-06"), obj{"total": 17050.0, "unpriced": 0.0, "paid": 0.0, "paid_on": nil})
	price("2025-06-10", 9000, 200) // corrige
	price("2025-06-10", -1, 422)
	price("2025-06-10", nil, 422)
	price("amanha", 1, 422)

	pay("2025-06", 17050, 409) // o total que se viu já não é este
	pay("2025-06", 17000, 200)
	pay("2025-13", 1, 422)
	pay("2025-07", 8000, 404)
	expect(t, lia.month("2025-06"), obj{"paid": 17000.0, "paid_on": "2025-06-30"})
	lia.taught("2025-06-26", obj{}) // mais uma: o que se recebeu não muda
	expect(t, lia.month("2025-06"), obj{"total": 26000.0, "paid": 17000.0})
	call[obj](c, "DELETE", lia.course+"/payments/2025-06", nil, 204)
	call[obj](c, "DELETE", lia.course+"/payments/2025-06", nil, 404)

	// Uma aula que afinal não aconteceu deixa de se cobrar.
	call[obj](c, "DELETE", last+"/attendance", nil, 204)
	expect(t, lia.month("2025-06"), obj{"total": 17000.0})
	call[obj](c, "DELETE", lia.course+"/prices/2025-06-10", nil, 204)
	expect(t, lia.month("2025-06"), obj{"total": 16000.0})

	pay("2025-05", 8000, 200)
	files := c.export()
	has(t, files, "Aulas particulares/cobranca.csv", "Lia|Reforço|05/2025|1|80,00|80,00|30/06/2025", "Lia|Reforço|06/2025|2|160,00|0,00|")
	has(t, files, "Aulas particulares/valores.csv", "Lia|Reforço|01/05/2025|80,00")

	// Ninguém mais vê, e uma escola não tem cobrança.
	other := signIn(t, newEmail())
	call[obj](other, "GET", lia.ws+"/billing", nil, 404)
	call[obj](other, "PUT", other.personal()+"/courses/"+lia.id+"/prices/2025-05-01", obj{"cents": 1}, 404)
	m := newMarina(t)
	call[obj](m.client, "PUT", m.maths+"/prices/2027-05-01", obj{"cents": 1}, 403)
	call[obj](m.admin, "PUT", m.maths+"/prices/2027-05-01", obj{"cents": 1}, 403)
	if got := call[obj](m.admin, "GET", m.school+"/billing", nil, 200)["months"].([]any); len(got) != 0 {
		t.Errorf("cobrança numa escola: %v", got)
	}
	call[obj](c, "DELETE", "/api/me", obj{"email": c.email}, 204)
}

func TestScreenBilling(t *testing.T) {
	t.Parallel()
	for _, s := range []screen{phone, desktop} {
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			c := signIn(t, newEmail())
			lia := newPrivate(c, "Lia")
			newPrivate(c, "Rui")
			lia.taught("2025-05-27", obj{})
			lia.taught("2025-06-03", obj{})
			lia.taught("2025-06-10", obj{lia.student: "absent"})
			p := newTab(t, s, c)
			p.at("2025-06-20 12:00")
			p.allowErrors = true // o Chromium regista a resposta 409
			sums := p.role("region", "Contas do mês").Locator(".sums")
			row := func(name string) pw.Locator { return p.role("listitem", name+", Reforço, junho") }

			p.open("/turmas")
			p.click("link", "Cobrança das aulas particulares")
			p.atPath("/cobranca")
			p.heading("Cobrança")
			p.heading("Junho de 2025")
			p.sees(row("Lia"), "2 aulas: dias 3 e 10")
			p.sees(row("Lia"), "Com falta: 1 aula")
			p.sees(row("Lia"), "Falta o valor por aula")
			p.sees(row("Rui"), "Nenhuma aula dada")
			must(t, expectUI.Locator(p.role("button", "Marcar como pago: Lia, Reforço, junho")).ToHaveCount(0))

			p.click("button", "Definir o valor por aula: Lia, Reforço, junho")
			p.value(p.field("Vale a partir de"), "2025-06-03")
			p.fill("Valor de cada aula, em reais", "oitenta")
			p.click("button", "Salvar")
			p.sees(p.Locator("dialog[open]").GetByRole("alert"), "Escreva um valor até 9999,99")
			p.fill("Valor de cada aula, em reais", "80,50")
			p.fill("Vale a partir de", "2025-05-01")
			p.click("button", "Salvar")
			p.closed()
			if got := texts(t, sums.Locator("dd")); !slices.Equal(got, []string{"R$ 161,00", "R$ 0,00", "R$ 161,00"}) {
				t.Errorf("resumo: %q", got)
			}

			// Maio também ficou com valor, e está por receber.
			p.sees(p.role("region", "De meses anteriores"), "R$ 80,50")
			p.click("button", "Marcar como pago: Lia, Reforço, junho")
			p.sees(row("Lia"), "Pago em 20/06")
			if got := texts(t, sums.Locator("dd")); !slices.Equal(got, []string{"R$ 161,00", "R$ 161,00", "R$ 0,00"}) {
				t.Errorf("resumo depois de pago: %q", got)
			}

			// Mais uma aula com o mês pago: falta essa. Outra a seguir, com a tela aberta: não dá por pago sem mostrar.
			lia.taught("2025-06-17", obj{})
			p.open("/cobranca")
			p.sees(row("Lia"), "Recebeu R$ 161,00, faltam R$ 80,50")
			lia.taught("2025-06-19", obj{})
			p.click("button", "Marcar como pago: Lia, Reforço, junho")
			p.sees(p.Locator(".groups > .alert"), "As aulas deste mês mudaram.")
			p.open("/cobranca")
			// Com a rede lenta, não se pode desfazer o que ainda está a ser enviado.
			must(t, p.Route("**/payments/*", func(r pw.Route) {
				time.Sleep(time.Second)
				_ = r.Continue()
			}))
			p.click("button", "Marcar como pago: Lia, Reforço, junho")
			must(t, expectUI.Locator(p.role("button", "Desfazer pagamento: Lia, Reforço, junho")).ToBeDisabled())
			p.sees(row("Lia"), "Pago em 20/06")
			p.sees(row("Lia"), "R$ 322,00")
			must(t, p.Unroute("**/payments/*"))
			p.click("button", "Desfazer pagamento: Lia, Reforço, junho")
			p.sees(row("Lia"), "Vence em 10/07")

			// Outros meses, e apagar um valor.
			p.click("link", "Mês anterior")
			p.atPath("/cobranca?mes=2025-05")
			may := p.role("listitem", "Lia, Reforço, maio")
			p.sees(may, "1 aula: dia 27")
			must(t, may.GetByText("por aula").Click())
			p.click("button", "Apagar o valor desde 01/05")
			p.closed()
			p.sees(may, "Falta o valor por aula")
			p.click("link", "Próximo mês")
			p.atPath("/cobranca?mes=2025-06")
		})
	}
}
