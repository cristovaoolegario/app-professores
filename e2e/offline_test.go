//go:build e2e

package e2e

import (
	"strings"
	"testing"

	pw "github.com/mxschmitt/playwright-go"
)

// back diz à página que a internet voltou, como faz o navegador.
func (p *tab) back() {
	p.t.Helper()
	_, err := p.Evaluate(`() => { dispatchEvent(new Event("online")); }`)
	must(p.t, err)
}

func (p *tab) network(on bool) {
	p.t.Helper()
	must(p.t, p.Context().SetOffline(!on))
}

// prepared abre Hoje com internet e espera que tudo fique guardado no aparelho.
func prepared(t *testing.T, s screen, c *client, when string) *tab {
	t.Helper()
	p := newTabWith(t, s, c, pw.ServiceWorkerPolicyAllow)
	p.allowErrors = true // sem rede, o Chromium regista cada pedido falhado
	p.at(when)
	p.open("/hoje")
	p.ready()
	return p
}

func (p *tab) ready() {
	p.t.Helper()
	ok, err := p.Evaluate(`async (longest) => {
		for (const start = performance.now(); performance.now() - start < longest;) {
			const worker = (await navigator.serviceWorker.getRegistration())?.active;
			if (localStorage.getItem("preparado") && worker?.state === "activated") return true;
			await new Promise((r) => setTimeout(r, 100));
		}
		return false;
	}`, (patience * 3 / 2).Milliseconds())
	must(p.t, err)
	if ok != true {
		p.t.Fatal("não ficou pronto para abrir sem internet")
	}
}

// Abre o app sem internet, faz a chamada, fecha, e ela segue quando a rede volta.
func TestOfflineAttendance(t *testing.T) {
	t.Parallel()
	for _, s := range []screen{phone, desktop} {
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			m := newMarina(t)
			p := prepared(t, s, m.client, "2027-06-07 20:00") // na véspera
			bar := p.Locator("#net")
			p.hidden(bar)

			p.network(false)
			p.at("2027-06-08 07:10")
			p.open("/hoje")
			p.heading("Bom dia, Marina")
			p.sees(bar, "Sem internet, com o que ficou guardado.")
			p.click("link", "Fazer a chamada")
			p.sees(p.row("Caio Ferraz"), "2 faltas, o limite é 2")
			p.click("button", "Caio Ferraz, presente")
			p.click("button", "Terminar: 1 falta")
			p.sees(p.Locator(".done"), "Guardada neste aparelho, por enviar: 1 falta")
			p.hidden(p.GetByText("Escreva depois"))
			p.sees(bar, "1 chamada por enviar.")
			if l, _ := m.lessonOn("2027-06-08"); l != nil {
				t.Fatal("chegou ao servidor sem rede")
			}

			// Desfazer e corrigir também funcionam sem rede.
			p.click("button", "Desfazer")
			p.sees(bar, "Sem internet")
			must(t, expectUI.Locator(bar).Not().ToContainText("por enviar"))
			p.click("button", "Enzo Cardoso, presente")
			p.click("button", "Terminar: 2 faltas")
			p.sees(p.Locator(".done"), "por enviar: 2 faltas")
			p.click("button", "Enzo Cardoso, faltou")
			p.click("button", "Terminar: 1 falta")

			// Fica guardada de uma página para a outra, e Hoje e a Semana sabem dela.
			p.open("/hoje")
			p.sees(p.role("region", "O seu dia").GetByRole("listitem").First(), "Por enviar")
			p.open("/semana")
			p.heading("Semana")
			p.open(m.tuesday())
			p.sees(p.Locator(".done"), "por enviar: 1 falta")
			p.sees(p.row("Caio Ferraz"), "4 faltas, o limite é 2")
			p.click("button", "Ver")
			p.sees(p.Locator("dialog[open]"), "7º A, Matemática, Terça, 8 de junho, 7:30")
			p.sees(p.Locator("dialog[open]"), "Neste aparelho, faltou: Caio Ferraz.")
			p.click("button", "Fechar")

			p.network(true)
			p.back()
			p.sees(p.Locator(".done"), "Chamada feita: 1 falta")
			p.hidden(bar)
			l, marks := m.lessonOn("2027-06-08")
			if l == nil || l.AttendanceTakenAt == nil || l.Periods != 2 || len(marks) != 1 || marks["Caio Ferraz"] != "absent" {
				t.Fatalf("no servidor: %+v %v", l, marks)
			}
			must(t, p.GetByLabel("Escrever o que foi dado").Fill("Frações"))
			p.sees(p.Locator(".content"), "Salvo.")

			// Outra vez sem rede: as cópias já trazem a chamada enviada.
			p.network(false)
			p.open("/hoje")
			p.sees(p.role("region", "O seu dia").GetByRole("listitem").First(), "Chamada feita")
			p.open("/turmas") // esta tela precisa de internet
			p.sees(p.GetByRole("alert"), "Sem ela, só abrem Hoje")
		})
	}
}

// Dois aparelhos com chamadas diferentes: ninguém perde a sua sem escolher.
func TestOfflineConflict(t *testing.T) {
	t.Parallel()
	for _, keepMine := range []bool{true, false} {
		m := newMarina(t)
		p := prepared(t, phone, m.client, "2027-06-08 07:10")
		p.network(false)
		p.open(m.tuesday())
		p.click("button", "Caio Ferraz, presente")
		p.click("button", "Terminar: 1 falta")
		p.sees(p.Locator(".done"), "por enviar")

		other := newTab(t, desktop, m.client)
		other.at("2027-06-08 07:20")
		other.open(m.tuesday())
		other.click("button", "Enzo Cardoso, presente")
		other.click("button", "Terminar: 1 falta")
		other.sees(other.Locator(".done"), "Chamada feita: 1 falta")

		p.network(true)
		p.back()
		p.sees(p.Locator("#net"), "1 chamada precisa da sua atenção.")
		if _, marks := m.lessonOn("2027-06-08"); marks["Enzo Cardoso"] != "absent" || len(marks) != 1 {
			t.Fatalf("apagou a do outro aparelho: %v", marks)
		}
		p.click("button", "Ver")
		box := p.Locator("dialog[open]")
		p.sees(box, "Neste aparelho, faltou: Caio Ferraz.")
		p.sees(box, "No outro, faltou: Enzo Cardoso.")
		const lesson = ": 7º A, Matemática, Terça, 8 de junho, 7:30"
		want := "Enzo Cardoso"
		if keepMine {
			want = "Caio Ferraz"
			p.click("button", "Ficar com esta"+lesson)
		} else {
			p.click("button", "Ficar com a outra"+lesson)
		}
		must(t, expectUI.Locator(p.role("button", want+", faltou")).ToBeVisible())
		p.sees(p.Locator(".done"), "Chamada feita: 1 falta")
		p.hidden(p.Locator("#net"))
		if _, marks := m.lessonOn("2027-06-08"); marks[want] != "absent" || len(marks) != 1 {
			t.Errorf("ficou %v, esperava %s", marks, want)
		}
	}
}

// Lança notas sem internet, sai, volta, corrige, e elas seguem quando a rede volta.
func TestOfflineScores(t *testing.T) {
	t.Parallel()
	for _, s := range []screen{phone, desktop} {
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			g := newGradebook(t)
			p := prepared(t, s, g.client, "2026-06-09 10:00") // nunca abriu as notas
			bar := p.Locator("#net")
			p.network(false)
			p.open(g.screen)
			p.sees(p.Locator("h1"), "7º A")
			p.sees(p.student("Beatriz Nunes"), "7,5")
			exam := func(name string) pw.Locator { return p.field("Prova bimestral, " + name) }
			fill := func(name, value string) {
				t.Helper()
				must(t, exam(name).Fill(value))
				must(t, exam(name).Blur())
			}
			fill("Beatriz Nunes", "8,5")
			fill("Caio Ferraz", "9")
			fill("Davi Rocha", "")
			p.sees(p.Locator(".save-status"), "Guardado neste aparelho, por enviar.")
			p.sees(bar, "3 notas por enviar.")
			p.sees(p.student("Beatriz Nunes"), "por atualizar")
			must(t, expectUI.Locator(p.student("Alice Moreira")).Not().ToContainText("por atualizar"))

			// Hoje já não a dá por lançar, e ao voltar tudo está como ficou.
			p.open("/hoje")
			p.heading("Bom dia")
			must(t, expectUI.Locator(p.role("region", "Está parado")).Not().ToContainText("Prova bimestral"))
			p.open(g.screen + "?avaliacao=" + g.exam)
			p.value(exam("Beatriz Nunes"), "8,5")
			p.value(exam("Davi Rocha"), "")
			fill("Caio Ferraz", "7")
			p.click("button", "Ver")
			box := p.Locator("dialog[open]")
			p.sees(box, "7º A, Matemática, Prova bimestral")
			p.sees(box, "Beatriz Nunes: 8,5; Caio Ferraz: 7,0; Davi Rocha: sem nota.")
			p.click("button", "Fechar")
			if a, b := g.saved(g.exam, 1), g.saved(g.exam, 2); a != -1 || b != 550 {
				t.Fatalf("chegou ao servidor sem rede: %d e %d", a, b)
			}

			p.network(true)
			p.back()
			p.sees(p.Locator(".save-status"), "Salvo.")
			p.sees(p.student("Beatriz Nunes"), "8,1") // a média do servidor
			p.hidden(bar)
			if a, b, c := g.saved(g.exam, 1), g.saved(g.exam, 2), g.saved(g.exam, 3); a != 850 || b != 700 || c != -1 {
				t.Errorf("no servidor: %d, %d e %d", a, b, c)
			}

			// Outra vez sem rede: as cópias já trazem as notas enviadas.
			p.network(false)
			p.open(g.screen + "?avaliacao=" + g.exam)
			p.value(exam("Caio Ferraz"), "7")
			p.sees(p.student("Beatriz Nunes"), "8,1")
		})
	}
}

// A mesma nota mudada em dois aparelhos: a pessoa escolhe com qual fica.
func TestOfflineScoreConflict(t *testing.T) {
	t.Parallel()
	for _, keepMine := range []bool{true, false} {
		g := newGradebook(t)
		p := prepared(t, phone, g.client, "2026-06-09 10:00")
		p.network(false)
		p.open(g.screen + "?avaliacao=" + g.exam)
		for name, value := range map[string]string{"Caio Ferraz": "9", "Davi Rocha": "8"} {
			f := p.field("Prova bimestral, " + name)
			must(t, f.Fill(value))
			must(t, f.Blur())
		}
		p.sees(p.Locator("#net"), "2 notas por enviar.")
		g.score(g.exam, 2, 400) // o Caio, noutro aparelho

		p.network(true)
		p.back()
		p.sees(p.Locator("#net"), "1 nota precisa da sua atenção.")
		p.sees(p.student("Davi Rocha"), "7,2") // a que não tem problemas segue, e a média muda
		if a, b := g.saved(g.exam, 2), g.saved(g.exam, 3); a != 400 || b != 800 {
			t.Fatalf("no servidor: %d e %d", a, b)
		}
		p.click("button", "Ver")
		box := p.Locator("dialog[open]")
		p.sees(box, "Neste aparelho, 9,0.")
		p.sees(box, "No outro, 4,0.")
		button, want, text := "Ficar com a outra", 400, "4"
		if keepMine {
			button, want, text = "Ficar com esta", 900, "9"
		}
		p.click("button", button+": 7º A, Matemática, Prova bimestral, Caio Ferraz")
		must(t, expectUI.Locator(box).ToHaveCount(0))
		p.hidden(p.Locator("#net"))
		p.value(p.field("Prova bimestral, Caio Ferraz"), text)
		if v := g.saved(g.exam, 2); v != want {
			t.Errorf("ficou %d, esperava %d", v, want)
		}
	}
}

// A API recusa apagar em silêncio a nota que outro aparelho gravou.
func TestScoreBase(t *testing.T) {
	t.Parallel()
	g := newGradebook(t)
	url := g.space + "/assessments/" + g.exam + "/scores/" + g.studentsIDs[1]
	put := func(body obj, status int) { t.Helper(); call[obj](g.client, "PUT", url, body, status) }
	put(obj{"base": nil}, 422)
	put(obj{"value": "x"}, 422)
	put(obj{"value": 700, "base": "x"}, 422)
	put(obj{"value": 700, "base": 600}, 412)
	put(obj{"value": 700, "base": nil}, 200)
	put(obj{"value": 700, "base": nil}, 200) // repetido
	put(obj{"value": 800, "base": nil}, 412)
	put(obj{"value": 800, "base": 700}, 200)
	put(obj{"value": nil, "base": 700}, 412)
	put(obj{"value": nil, "base": 800}, 204)
	put(obj{"value": nil, "base": 800}, 204)
	put(obj{"value": 900}, 200) // sem base, como sempre
	put(obj{"value": nil}, 204)
	if v := g.saved(g.exam, 1); v != -1 {
		t.Errorf("ficou %d", v)
	}
	call[obj](g.admin, "PUT", url, obj{"value": 700, "base": nil}, 403)
}

// Quem coordena vê as notas dos outros, mas não as leva no aparelho.
func TestOfflineScoresOnlyMine(t *testing.T) {
	t.Parallel()
	g := newGradebook(t)
	p := prepared(t, phone, g.admin, "2026-06-09 10:00")
	p.open(g.screen)
	p.sees(p.student("Alice Moreira"), "7,7")
	if all := p.onDevice(); !strings.Contains(all, "/summary") || strings.Contains(all, "average") || strings.Contains(all, "/scores") {
		t.Errorf("guardado: %s", all)
	}
	p.network(false)
	p.open(g.screen)
	p.sees(p.GetByRole("alert"), "Não foi possível abrir esta tela.")
}

// onDevice devolve tudo o que o app guardou neste aparelho.
func (p *tab) onDevice() string {
	p.t.Helper()
	all, err := p.Evaluate(`async () => {
		const c = await caches.open("dados");
		const texts = await Promise.all((await c.keys()).map(async (k) => k.url + " " + await (await c.match(k)).text()));
		return texts.join("\n") + JSON.stringify(localStorage);
	}`)
	must(p.t, err)
	return all.(string)
}

// O que fica no aparelho é de uma pessoa só e sai com ela.
func TestOfflinePrivacy(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	p := prepared(t, phone, m.client, "2027-06-08 07:10")
	me := m.me().ID
	if all := p.onDevice(); !strings.Contains(all, "Caio Ferraz") || !strings.Contains(all, "/scores") {
		t.Errorf("guardado: %s", all)
	}

	p.network(false)
	p.open(m.tuesday())
	p.click("button", "Todo mundo veio")
	p.sees(p.Locator(".done"), "por enviar")
	p.open("/ajustes")
	p.click("button", "Sair")
	p.sees(p.GetByRole("alert"), "Há 1 chamada por enviar. Se sair agora, perde-se.")
	p.click("button", "Sair mesmo assim")
	p.sees(p.GetByRole("alert"), "Para sair é preciso internet.")
	p.network(true)
	p.open("/ajustes")
	_, err := p.WaitForFunction(`() => localStorage.getItem("chamadas") === "{}"`, nil) // foi enviada
	must(t, err)
	if l, _ := m.lessonOn("2027-06-08"); l == nil || l.AttendanceTakenAt == nil {
		t.Error("a chamada perdeu-se")
	}
	p.click("button", "Sair")
	p.atPath("/entrar")
	if all := p.onDevice(); strings.Contains(all, "Caio") || strings.Contains(all, "average") || strings.Contains(all, me) {
		t.Errorf("ficou depois de sair: %s", all)
	}
	p.network(false)
	p.open("/hoje")
	p.sees(p.GetByRole("alert"), "Não foi possível abrir esta tela.")
}

// A API recusa apagar em silêncio o que outro aparelho gravou.
func TestAttendanceBase(t *testing.T) {
	t.Parallel()
	c := signIn(t, newEmail())
	d := newDiary(c, c, c.personal())
	one, two := id(d.students[0]), id(d.students[1])
	put := func(body obj, status int) { t.Helper(); call[obj](c, "PUT", d.lesson+"/attendance", body, status) }
	put(obj{"marks": obj{two: "absent"}, "base": nil}, 412)
	put(obj{"marks": obj{two: "absent"}, "base": obj{}}, 412)
	put(obj{"marks": obj{two: "absent"}, "base": "x"}, 422)
	put(obj{"marks": obj{two: "absent"}, "base": obj{one: "absent"}}, 200)
	put(obj{"marks": obj{two: "absent"}, "base": obj{one: "absent"}}, 200) // repetido
	put(obj{"marks": obj{}}, 200)                                          // sem base, como sempre
	call[obj](c, "DELETE", d.lesson+"/attendance", nil, 204)
	put(obj{"marks": obj{one: "absent"}, "base": obj{}}, 412)
	put(obj{"marks": obj{one: "absent"}, "base": nil}, 200)

	m := newMarina(t)
	lesson := id(call[obj](m.client, "POST", m.maths+"/lessons", obj{"held_on": "2027-06-08", "starts_at": "07:30"}, 201))
	call[obj](m.admin, "PUT", m.school+"/lessons/"+lesson+"/attendance", obj{"marks": obj{}, "base": nil}, 403)
}
