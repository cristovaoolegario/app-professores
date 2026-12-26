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
	ok, err := p.Evaluate(`async () => {
		for (let i = 0; i < 150; i++) {
			const worker = (await navigator.serviceWorker.getRegistration())?.active;
			if (localStorage.getItem("preparado") && worker?.state === "activated") return true;
			await new Promise((r) => setTimeout(r, 100));
		}
		return false;
	}`)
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
			p.sees(p.Locator(".content"), "Escreva depois de a chamada ser enviada.")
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

// O que fica no aparelho é de uma pessoa só, sem notas, e sai com ela.
func TestOfflinePrivacy(t *testing.T) {
	t.Parallel()
	m := newMarina(t)
	p := prepared(t, phone, m.client, "2027-06-08 07:10")
	saved := func() string {
		t.Helper()
		all, err := p.Evaluate(`async () => {
			const c = await caches.open("dados");
			const texts = await Promise.all((await c.keys()).map(async (k) => k.url + " " + await (await c.match(k)).text()));
			return texts.join("\n") + JSON.stringify(localStorage);
		}`)
		must(t, err)
		return all.(string)
	}
	me := m.me().ID
	all := saved()
	if !strings.Contains(all, "Caio Ferraz") || strings.Contains(all, "average") || strings.Contains(all, "/scores") {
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
	if all := saved(); strings.Contains(all, "Caio") || strings.Contains(all, me) {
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
