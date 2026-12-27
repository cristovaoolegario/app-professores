//go:build e2e

package e2e

import (
	"strings"
	"testing"
)

// O aviso lê-se sem conta, antes de entrar, e também a partir dos Ajustes.
func TestScreenPrivacy(t *testing.T) {
	t.Parallel()
	p := newTab(t, phone, nil)
	p.open("/entrar")
	p.click("link", "Aviso de privacidade")
	p.atPath("/privacidade")
	p.heading("Aviso de privacidade")
	p.sees(p.Locator("main"), "Rascunho.")
	p.sees(p.Locator("main"), "Contato para assuntos de privacidade: a preencher")
	p.click("link", "‹ Voltar ao app")
	p.atPath("/entrar")

	c := signIn(t, newEmail())
	for _, width := range []int{320, 1440} {
		p := newTab(t, screen{"", width, 800}, c)
		p.open("/ajustes")
		p.click("link", "Aviso de privacidade")
		p.heading("Aviso de privacidade")
		wide, err := p.Evaluate(`() => document.documentElement.scrollWidth > innerWidth`)
		must(t, err)
		if wide == true {
			t.Errorf("sai do ecrã a %d px", width)
		}
		p.click("link", "‹ Voltar ao app")
		p.atPath("/hoje")
	}
}

// O e-mail dos colegas só chega a quem gere a escola.
func TestMemberEmails(t *testing.T) {
	t.Parallel()
	admin, ws := createSchool(t, "Colégio Exemplo")
	coord := invite(t, admin, ws, newEmail(), "coordinator")
	ana := invite(t, admin, ws, newEmail(), "teacher")
	for _, who := range []struct {
		c    *client
		want int
	}{{admin, 3}, {coord, 3}, {ana, 1}} {
		n := 0
		for _, m := range call[[]obj](who.c, "GET", ws+"/members", nil, 200) {
			if m["email"] != "" {
				n++
				if who.want == 1 && m["email"] != who.c.email {
					t.Errorf("a professora vê %v", m["email"])
				}
			}
		}
		if n != who.want {
			t.Errorf("e-mails: %d, esperava %d", n, who.want)
		}
	}
}

// As cópias antigas saem do aparelho quando o app volta a abrir.
func TestOfflineOldCopies(t *testing.T) {
	t.Parallel()
	c := signIn(t, newEmail())
	p := prepared(t, phone, c, "2027-06-08 07:10")
	size := func() any {
		t.Helper()
		n, err := p.Evaluate(`async () => (await (await caches.open("dados")).keys()).filter((k) => k.url.includes("/week/")).map((k) => k.url.slice(-10)).sort().join(" ")`)
		must(t, err)
		return n
	}
	if got := size(); got != "2027-05-31 2027-06-07 2027-06-14" {
		t.Fatalf("semanas guardadas: %v", got)
	}
	p.at("2027-06-29 07:10")
	p.open("/ajustes") // basta pedir /me
	must(t, expectUI.Locator(p.GetByLabel("O seu nome")).ToBeVisible())
	// As semanas novas podem ainda estar a chegar: só interessa que as antigas saíram.
	if got := size().(string); strings.Contains(got, "2027-05-31") || strings.Contains(got, "2027-06-07") || strings.Contains(got, "2027-06-14") {
		t.Errorf("ficaram semanas antigas: %v", got)
	}
}
