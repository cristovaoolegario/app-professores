//go:build e2e

package e2e

import (
	"testing"

	pw "github.com/mxschmitt/playwright-go"
)

func (m marina) content(day string) string {
	m.t.Helper()
	l, _ := m.lessonOn(day)
	if l == nil || l.ContentTaught == nil {
		return ""
	}
	return *l.ContentTaught
}

// Escreve o conteúdo sem internet, também numa aula que o servidor ainda não conhece.
func TestOfflineContent(t *testing.T) {
	t.Parallel()
	for _, s := range []screen{phone, desktop} {
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			m := newMarina(t)
			p := prepared(t, s, m.client, "2027-06-08 07:10")
			bar, box := p.Locator("#net"), p.Locator(".content")
			p.network(false)
			p.open(m.tuesday())
			p.click("button", "Todo mundo veio")
			p.sees(p.Locator(".done"), "por enviar")
			must(t, p.field("Escrever o que foi dado").Fill("Frações"))
			p.sees(box, "Guardado neste aparelho, por enviar.")
			p.sees(bar, "1 chamada e 1 conteúdo de aula por enviar.")

			p.open(m.tuesday())
			p.value(p.field("Escrever o que foi dado"), "Frações")
			must(t, p.field("Escrever o que foi dado").Fill("Frações e decimais"))
			p.sees(box, "Guardado neste aparelho, por enviar.")
			p.click("button", "Ver")
			p.sees(p.Locator("dialog[open]"), "Terça, 8 de junho, 7:30, o que foi dado")
			p.sees(p.Locator("dialog[open]"), "Neste aparelho, “Frações e decimais”.")
			p.click("button", "Fechar")
			if l, _ := m.lessonOn("2027-06-08"); l != nil {
				t.Fatal("chegou ao servidor sem rede")
			}

			p.network(true)
			p.back()
			p.sees(box, "Salvo.")
			p.hidden(bar)
			if l, _ := m.lessonOn("2027-06-08"); l == nil || l.AttendanceTakenAt == nil || m.content("2027-06-08") != "Frações e decimais" {
				t.Fatalf("no servidor: %+v", l)
			}

			// Outra vez sem rede: já traz o que se enviou, e corrige-se a partir daí.
			p.open("/hoje")
			p.ready()
			p.network(false)
			p.open(m.tuesday())
			p.value(p.field("Escrever o que foi dado"), "Frações e decimais")
			must(t, p.field("Escrever o que foi dado").Fill(""))
			p.sees(bar, "1 conteúdo de aula por enviar.")
			p.network(true)
			p.back()
			p.hidden(bar)
			if got := m.content("2027-06-08"); got != "" {
				t.Errorf("ficou %q", got)
			}
		})
	}
}

// O mesmo texto mudado em dois aparelhos: a pessoa escolhe com qual fica.
func TestOfflineContentConflict(t *testing.T) {
	t.Parallel()
	for _, keepMine := range []bool{true, false} {
		m := newMarina(t)
		lesson := m.school + "/lessons/" + id(call[obj](m.client, "POST", m.maths+"/lessons", obj{"held_on": "2027-06-08", "starts_at": "07:30", "periods": 2}, 201))
		call[obj](m.client, "PUT", lesson+"/attendance", obj{"marks": obj{}}, 200)
		p := prepared(t, phone, m.client, "2027-06-08 10:00")
		p.open(m.tuesday()) // guarda a aula já registada
		p.sees(p.Locator(".done"), "Chamada feita")
		p.network(false)
		p.open(m.tuesday())
		must(t, p.field("Escrever o que foi dado").Fill("Do celular"))
		p.sees(p.Locator("#net"), "1 conteúdo de aula por enviar.")
		call[obj](m.client, "PATCH", lesson, obj{"content_taught": "Do computador"}, 200)

		p.network(true)
		p.back()
		p.sees(p.Locator("#net"), "1 conteúdo de aula precisa da sua atenção.")
		p.sees(p.Locator(".content"), "Precisa da sua atenção")
		if got := m.content("2027-06-08"); got != "Do computador" {
			t.Fatalf("apagou o do outro aparelho: %q", got)
		}
		p.click("button", "Ver")
		p.sees(p.Locator("dialog[open]"), "Neste aparelho, “Do celular”.")
		p.sees(p.Locator("dialog[open]"), "No outro, “Do computador”.")
		button, want := "Ficar com a outra", "Do computador"
		if keepMine {
			button, want = "Ficar com esta", "Do celular"
		}
		p.click("button", button+": 7º A, Matemática, Terça, 8 de junho, 7:30, o que foi dado")
		p.hidden(p.Locator("#net"))
		p.value(p.field("Escrever o que foi dado"), want)
		if got := m.content("2027-06-08"); got != want {
			t.Errorf("ficou %q, esperava %q", got, want)
		}
	}
}

func (p *tab) editAssessment(s screen, title string) {
	p.t.Helper()
	if s == desktop {
		p.click("button", "Editar "+title)
		return
	}
	must(p.t, p.Locator(".assessments button").Filter(pw.LocatorFilterOptions{HasText: title}).Click())
	p.click("button", "Editar avaliação")
}

func (g gradebook) titled(title string) obj {
	g.t.Helper()
	var found obj
	for _, a := range call[[]obj](g.client, "GET", g.course+"/assessments", nil, 200) {
		if a["title"] == title {
			if found != nil {
				g.t.Errorf("há duas %q", title)
			}
			found = a
		}
	}
	return found
}

// Cria uma avaliação sem internet, lança notas nela, corrige-a e corrige outra que já existia.
func TestOfflineAssessment(t *testing.T) {
	t.Parallel()
	for _, s := range []screen{phone, desktop} {
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			g := newGradebook(t)
			p := prepared(t, s, g.client, "2026-06-09 10:00")
			bar := p.Locator("#net")
			dialog := p.Locator("dialog[open]")
			p.network(false)
			p.open(g.screen)
			p.click("button", "Nova avaliação")
			p.fill("Nome", "Simulado")
			p.click("button", "Criar")
			must(t, expectUI.Locator(dialog).ToHaveCount(0))
			p.sees(bar, "1 avaliação por enviar.")
			grade := func(name, value string) {
				t.Helper()
				f := p.field("Simulado, " + name)
				must(t, f.Fill(value))
				must(t, f.Blur())
			}
			grade("Alice Moreira", "9")
			grade("Beatriz Nunes", "6")
			p.sees(bar, "1 avaliação e 2 notas por enviar.")

			// Ao voltar está tudo lá, e ainda se corrige.
			p.open(g.screen)
			p.editAssessment(s, "Simulado")
			p.fill("Vale até", "8")
			p.click("button", "Salvar")
			p.sees(dialog.GetByRole("alert"), "Já há notas lançadas acima desse valor.")
			p.fill("Vale até", "20")
			p.fill("Peso", "2")
			p.click("button", "Salvar")
			must(t, expectUI.Locator(dialog).ToHaveCount(0))
			p.value(p.field("Simulado, Alice Moreira"), "9")
			grade("Alice Moreira", "18")
			p.editAssessment(s, "Trabalho")
			p.fill("Nome", "Trabalho em grupo")
			p.click("button", "Salvar")
			must(t, expectUI.Locator(dialog).ToHaveCount(0))
			p.sees(bar, "2 avaliações e 2 notas por enviar.")
			p.click("button", "Ver")
			p.sees(dialog, "Neste aparelho, Simulado, 09/06, peso 2, vale 20,0.")
			p.sees(dialog, "Neste aparelho, Trabalho em grupo, 15/05, peso 2, vale 10,0.")
			p.sees(dialog, "Alice Moreira: 18,0; Beatriz Nunes: 6,0.")
			p.click("button", "Fechar")
			if n := len(call[[]obj](g.client, "GET", g.course+"/assessments", nil, 200)); n != 3 {
				t.Fatalf("chegou ao servidor sem rede: %d", n)
			}

			p.network(true)
			p.back()
			p.hidden(bar)
			a := g.titled("Simulado")
			if a == nil || a["max_score"] != 2000.0 || a["weight"] != 2.0 || a["term_id"] != g.terms[1] || a["held_on"] != "2026-06-09" {
				t.Fatalf("no servidor: %v", a)
			}
			if x, y := g.saved(id(a), 0), g.saved(id(a), 1); x != 1800 || y != 600 {
				t.Errorf("notas: %d e %d", x, y)
			}
			if g.titled("Trabalho em grupo") == nil {
				t.Error("a correção não chegou")
			}
			p.sees(p.student("Alice Moreira"), "8,1") // (8×2 + 7,5×3 + 9×2) / 7 = 8,07

			// Outra vez sem rede: a cópia já a traz.
			p.network(false)
			p.open(g.screen + "?avaliacao=" + id(a))
			p.value(p.field("Simulado, Alice Moreira"), "18")
			// Uma que nunca saiu daqui também se apaga sem internet; as do servidor, não.
			p.click("button", "Nova avaliação")
			p.fill("Nome", "Engano")
			p.click("button", "Criar")
			p.sees(bar, "1 avaliação por enviar.")
			p.editAssessment(s, "Engano")
			p.click("button", "Apagar avaliação")
			must(t, expectUI.Locator(dialog).ToHaveCount(0))
			must(t, expectUI.Locator(bar).Not().ToContainText("por enviar"))
			must(t, expectUI.Locator(p.GetByText("Engano")).ToHaveCount(0))
		})
	}
}

// A mesma avaliação corrigida em dois aparelhos: a pessoa escolhe.
func TestOfflineAssessmentConflict(t *testing.T) {
	t.Parallel()
	for _, keepMine := range []bool{true, false} {
		g := newGradebook(t)
		p := prepared(t, desktop, g.client, "2026-06-09 10:00")
		p.network(false)
		p.open(g.screen)
		p.editAssessment(desktop, "Trabalho")
		p.fill("Nome", "Trabalho A")
		p.click("button", "Salvar")
		must(t, expectUI.Locator(p.Locator("dialog[open]")).ToHaveCount(0)) // a tentativa sem rede acabou
		p.sees(p.Locator("#net"), "1 avaliação por enviar.")
		call[obj](g.client, "PATCH", g.space+"/assessments/"+g.work, obj{"title": "Trabalho B", "weight": 4}, 200)

		p.network(true)
		p.back()
		p.sees(p.Locator("#net"), "1 avaliação precisa da sua atenção.")
		if g.titled("Trabalho B") == nil {
			t.Fatal("apagou a do outro aparelho")
		}
		p.click("button", "Ver")
		p.sees(p.Locator("dialog[open]"), "Neste aparelho, Trabalho A, 15/05, peso 2, vale 10,0.")
		p.sees(p.Locator("dialog[open]"), "No outro, Trabalho B, 15/05, peso 4, vale 10,0.")
		button, want := "Ficar com a outra", "Trabalho B"
		if keepMine {
			button, want = "Ficar com esta", "Trabalho A"
		}
		p.click("button", button+": 7º A, Matemática, Trabalho A")
		p.hidden(p.Locator("#net"))
		p.sees(p.Locator("thead"), want)
		if g.titled(want) == nil {
			t.Errorf("não ficou %q", want)
		}
	}
}

// Duas recuperações no mesmo período não podem ser: a daqui espera pela pessoa, com as notas dela.
func TestOfflineAssessmentRefused(t *testing.T) {
	t.Parallel()
	g := newGradebook(t)
	p := prepared(t, desktop, g.client, "2026-06-09 10:00")
	p.network(false)
	p.open(g.screen)
	p.click("button", "Nova avaliação")
	p.fill("Nome", "Recuperação")
	must(t, p.field("É a recuperação do bimestre").Check())
	p.click("button", "Criar")
	f := p.field("Recuperação, Caio Ferraz")
	must(t, f.Fill("7"))
	must(t, f.Blur())
	f = p.field("Prova bimestral, Beatriz Nunes")
	must(t, f.Fill("8"))
	must(t, f.Blur())
	p.sees(p.Locator("#net"), "1 avaliação e 2 notas por enviar.")
	g.assessment(obj{"term_id": g.terms[1], "title": "Outra recuperação", "kind": "recovery"})

	p.network(true)
	p.back()
	p.sees(p.Locator("#net"), "1 avaliação precisa da sua atenção.")
	p.click("button", "Ver")
	box := p.Locator("dialog[open]")
	p.sees(box, "Já há uma recuperação neste período.")
	p.sees(box, "Se a apagar, 1 nota dela por enviar também se perde.")
	// As outras seguem, mas o aviso aparece antes: espera que a nota saia da fila.
	_, err := p.WaitForFunction(`() => !localStorage.getItem("chamadas").includes("Prova bimestral")`, nil)
	must(t, err)
	if v := g.saved(g.exam, 1); v != 800 {
		t.Errorf("a nota da prova ficou %d", v)
	}
	p.click("button", "Apagar deste aparelho: 7º A, Matemática, Recuperação")
	p.hidden(p.Locator("#net"))
	p.sees(p.Locator("thead"), "Outra recuperação")
	if g.titled("Recuperação") != nil {
		t.Error("chegou ao servidor")
	}
}

// A API não cria duas vezes a mesma avaliação, nem apaga em silêncio o que outro aparelho gravou.
func TestAssessmentBase(t *testing.T) {
	t.Parallel()
	g := newGradebook(t)
	const own = "6a1f0c1e-1b7d-4f0e-9a53-0d6f2f8f1a"
	body := func(more obj) obj {
		out := obj{"id": own + g.terms[0][:2], "term_id": g.terms[1], "title": "Simulado", "held_on": "2026-06-09", "weight": 1, "max_score": 1000, "kind": "regular"}
		for k, v := range more {
			out[k] = v
		}
		return out
	}
	url := g.course + "/assessments"
	first := id(call[obj](g.client, "POST", url, body(nil), 201))
	if again := id(call[obj](g.client, "POST", url, body(nil), 201)); again != first || first != body(nil)["id"] {
		t.Errorf("IDs: %s e %s", first, again)
	}
	g.titled("Simulado")
	call[obj](g.client, "POST", url, body(obj{"title": "Outro"}), 412)
	call[obj](g.client, "POST", url, body(obj{"id": "x"}), 400)
	call[obj](g.admin, "POST", url, body(nil), 403)

	base := obj{"title": "Simulado", "held_on": "2026-06-09", "weight": 1, "max_score": 1000, "kind": "regular"}
	patch := func(in obj, status int) {
		t.Helper()
		call[obj](g.client, "PATCH", g.space+"/assessments/"+first, in, status)
	}
	patch(obj{"weight": 2, "base": base}, 200)
	patch(obj{"weight": 2, "base": base}, 200) // repetido
	patch(obj{"weight": 3, "base": base}, 412)
	patch(obj{"held_on": nil, "base": base}, 412)
	patch(obj{"weight": 3}, 200) // sem base, como sempre
	call[obj](g.admin, "PATCH", g.space+"/assessments/"+first, obj{"weight": 4, "base": base}, 403)

	// Um ID que já existe noutro espaço não se vê nem se muda.
	other := newGradebook(t)
	call[obj](other.client, "POST", other.course+"/assessments", obj{"id": first, "term_id": other.terms[1], "title": "Simulado"}, 409)
}

func TestContentBase(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	lesson := m.school + "/lessons/" + id(call[obj](m.client, "POST", m.maths+"/lessons", obj{"held_on": "2027-06-08", "starts_at": "07:30"}, 201))
	patch := func(in obj, status int) { t.Helper(); call[obj](m.client, "PATCH", lesson, in, status) }
	patch(obj{"content_taught": "A", "base": nil}, 200)
	patch(obj{"content_taught": "A", "base": nil}, 200) // repetido
	patch(obj{"content_taught": "B", "base": nil}, 412)
	patch(obj{"content_taught": "B", "base": "A"}, 200)
	patch(obj{"content_taught": nil, "base": "A"}, 412)
	patch(obj{"content_taught": nil, "base": "B"}, 200)
	patch(obj{"base": "B"}, 422)
	patch(obj{"content_taught": "C"}, 200) // sem base, como sempre
	call[obj](m.admin, "PATCH", lesson, obj{"content_taught": "D", "base": "C"}, 403)
}
