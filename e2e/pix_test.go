//go:build e2e

package e2e

import (
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

	pw "github.com/mxschmitt/playwright-go"
)

var marinaPix = obj{"pix_kind": "email", "pix_key": "marina@exemplo.com", "pix_name": "Marina Álves", "pix_city": "São Paulo", "due_day": 10}

func TestBillingSettings(t *testing.T) {
	t.Parallel()
	c := signIn(t, newEmail())
	lia := newPrivate(c, "Lia")
	late := func(date string) string {
		t.Helper()
		out := ""
		for _, b := range call[obj](c, "GET", lia.ws+"/pending?date="+date, nil, 200)["bills"].([]any) {
			b := b.(obj)
			out += fmt.Sprint(b["class_name"], " ", b["month"], " ", b["due_on"], ";")
			if len(b) != 6 { // nem o valor nem mais nada: Hoje pode estar à vista da turma
				t.Errorf("campos a mais em Hoje: %v", b)
			}
		}
		return out
	}
	settings := func() obj {
		t.Helper()
		return call[obj](c, "GET", lia.ws+"/billing", nil, 200)["settings"].(obj)
	}
	put := func(status int, change obj) {
		t.Helper()
		in := obj{}
		for k, v := range marinaPix {
			in[k] = v
		}
		for k, v := range change {
			in[k] = v
		}
		call[obj](c, "PUT", lia.ws+"/billing/settings", in, status)
	}
	equal := func(what, got, want string) {
		t.Helper()
		if got != want {
			t.Errorf("%s: %q, esperava %q", what, got, want)
		}
	}

	// Sem nada guardado, vence a 10 do mês seguinte, também na passagem do ano.
	expect(t, settings(), obj{"pix_key": "", "due_day": 10.0})
	lia.taught("2025-12-02", obj{})
	expect(t, lia.month("2025-12"), obj{"due_on": "2026-01-10"})
	equal("sem valor", late("2026-02-01"), "") // ainda não se sabe quanto é
	call[obj](c, "PUT", lia.course+"/prices/2025-01-01", obj{"cents": 8000}, 200)
	equal("no dia", late("2026-01-10"), "")
	equal("no dia seguinte", late("2026-01-11"), "Lia 2025-12-01 2026-01-10;")

	put(200, obj{"due_day": 5})
	equal("a 5", late("2026-01-06"), "Lia 2025-12-01 2026-01-05;")
	put(200, nil)
	expect(t, settings(), marinaPix2())

	call[obj](c, "PUT", lia.course+"/payments/2025-12", obj{"cents": 8000, "paid_on": "2026-01-20"}, 200)
	equal("pago", late("2026-02-01"), "")
	lia.taught("2025-12-09", obj{}) // mais uma: falta essa
	equal("pago em parte", late("2026-02-01"), "Lia 2025-12-01 2026-01-10;")

	for _, bad := range []obj{
		{"due_day": 0}, {"due_day": 29}, {"pix_kind": "outra"}, {"pix_kind": "cpf"}, {"pix_key": ""}, {"pix_key": "a@b"},
		{"pix_key": strings.Repeat("a", 70) + "@exemplo.com"}, {"pix_name": " "}, {"pix_city": ""},
		{"pix_kind": "phone", "pix_key": "11912345678"}, {"pix_name": strings.Repeat("a", 101)},
	} {
		put(422, bad)
	}
	put(200, obj{"pix_kind": "phone", "pix_key": "+5511912345678"})
	put(200, obj{"pix_kind": "cnpj", "pix_key": "12ABC34501DE35"})
	put(200, nil)
	has(t, c.export(), "Aulas particulares/recebimento.csv", "E-mail|marina@exemplo.com|Marina Álves|São Paulo|10")

	// Ninguém mais vê nem muda; uma escola não cobra aulas.
	other := signIn(t, newEmail())
	call[obj](other, "PUT", lia.ws+"/billing/settings", marinaPix, 404)
	expect(t, call[obj](other, "GET", other.personal()+"/billing", nil, 200)["settings"].(obj), obj{"pix_key": ""})
	m := newMarina(t)
	for _, who := range []*client{m.client, m.admin} {
		call[obj](who, "PUT", m.school+"/billing/settings", marinaPix, 403)
		if got := call[obj](who, "GET", m.school+"/pending", nil, 200)["bills"].([]any); len(got) != 0 {
			t.Errorf("cobrança numa escola: %v", got)
		}
	}

	before := count(t, "select count(*) from billing_settings where pix_name = 'Marina Álves' and workspace_id = $1", strings.TrimPrefix(lia.ws, "/api/workspaces/"))
	call[obj](c, "DELETE", "/api/me", obj{"email": c.email}, 204)
	after := count(t, "select count(*) from billing_settings where workspace_id = $1", strings.TrimPrefix(lia.ws, "/api/workspaces/"))
	if before != 1 || after != 0 {
		t.Errorf("chave Pix: %d antes de excluir a conta, %d depois", before, after)
	}
}

// marinaPix2 é marinaPix como o JSON a devolve.
func marinaPix2() obj {
	out := obj{}
	for k, v := range marinaPix {
		out[k] = v
	}
	out["due_day"] = 10.0
	return out
}

// readPix desfaz um código Pix copia e cola e confirma o CRC, sem usar o do app.
func readPix(t *testing.T, code string) map[string]string {
	t.Helper()
	body, sum := code[:len(code)-4], code[len(code)-4:]
	crc := uint16(0xffff)
	for _, b := range []byte(body) {
		crc ^= uint16(b) << 8
		for range 8 {
			if crc&0x8000 != 0 {
				crc = crc<<1 ^ 0x1021
			} else {
				crc <<= 1
			}
		}
	}
	if want := fmt.Sprintf("%04X", crc); sum != want {
		t.Errorf("CRC %s, esperava %s em %s", sum, want, code)
	}
	out := map[string]string{}
	var read func(prefix, s string)
	read = func(prefix, s string) {
		for len(s) > 0 {
			if len(s) < 4 {
				t.Fatalf("código Pix cortado: %s", code)
			}
			n, err := strconv.Atoi(s[2:4])
			if err != nil || len(s) < 4+n {
				t.Fatalf("código Pix mal formado em %q: %s", s, code)
			}
			id, value := prefix+s[:2], s[4:4+n]
			if id == "26" || id == "62" {
				read(id+".", value)
			} else {
				out[id] = value
			}
			s = s[4+n:]
		}
	}
	read("", code)
	return out
}

func TestPixCode(t *testing.T) {
	t.Parallel()
	c := signIn(t, newEmail())
	p := newTab(t, desktop, c)
	p.open("/cobranca")
	p.heading("Cobrança")
	run := func(js string, arg any) string {
		t.Helper()
		out, err := p.Evaluate("async (x) => { const m = await import('/static/pix.js'); return "+js+"; }", arg)
		must(t, err)
		return out.(string)
	}
	got := readPix(t, run("m.brcode(x, 123405)", obj{"pix_key": "marina@exemplo.com", "pix_name": "Conceição d'Ávila Gonçalves de Sousa", "pix_city": "São José do Rio Preto"}))
	for id, want := range map[string]string{
		"00": "01", "26.00": "br.gov.bcb.pix", "26.01": "marina@exemplo.com", "52": "0000", "53": "986", "54": "1234.05", "58": "BR",
		"59": "CONCEICAO D'AVILA GONCALV", "60": "SAO JOSE DO RIO", "62.05": "***",
	} {
		if got[id] != want {
			t.Errorf("campo %s: %q, esperava %q", id, got[id], want)
		}
	}
	// A chave mais comprida ainda cabe no campo, que só tem dois dígitos para o tamanho.
	long := strings.Repeat("a", 65) + "@exemplo.com"
	if got := readPix(t, run("m.brcode(x, 5)", obj{"pix_key": long, "pix_name": "A", "pix_city": "B"})); got["26.01"] != long || got["54"] != "0.05" {
		t.Errorf("chave comprida: %v", got)
	}
	for _, x := range [][3]string{
		{"email", " Marina@Exemplo.com ", "marina@exemplo.com"}, {"email", "marina", ""}, {"email", "a@b", ""},
		{"phone", "(11) 91234-5678", "+5511912345678"}, {"phone", "+55 55 91234-5678", "+5555912345678"}, {"phone", "55 91234-5678", "+5555912345678"}, {"phone", "91234-5678", ""},
		{"cpf", "123.456.789-09", "12345678909"}, {"cpf", "123.456.789-00", ""}, {"cpf", "111.111.111-11", ""}, {"cpf", "marina 12345678909", ""},
		{"cnpj", "11.222.333/0001-81", "11222333000181"}, {"cnpj", "11.222.333/0001-80", ""}, {"cnpj", "12.abc.345/01de-35", "12ABC34501DE35"},
		{"random", "123E4567-e89b-12d3-a456-426614174000", "123e4567-e89b-12d3-a456-426614174000"}, {"random", "123", ""},
	} {
		if got := run("m.cleanKey(x[0], x[1])", []any{x[0], x[1]}); got != x[2] {
			t.Errorf("chave %s %q: %q, esperava %q", x[0], x[1], got, x[2])
		}
	}
}

func TestScreenCharge(t *testing.T) {
	t.Parallel()
	for _, s := range []screen{phone, desktop} {
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			c := signIn(t, newEmail())
			lia := newPrivate(c, "Lia")
			call[obj](c, "PUT", lia.course+"/prices/2025-01-01", obj{"cents": 9500}, 200)
			call[obj](c, "PUT", lia.course+"/prices/2025-04-20", obj{"cents": 10000}, 200)
			for _, day := range []string{"2025-04-07", "2025-04-14", "2025-04-28", "2025-05-05"} {
				lia.taught(day, obj{})
			}
			p := newTab(t, s, c)
			p.at("2025-06-09 12:00")
			must(t, p.Context().GrantPermissions([]string{"clipboard-read", "clipboard-write"}))
			must(t, p.Context().Route("https://wa.me/**", func(r pw.Route) { _ = r.Fulfill(pw.RouteFulfillOptions{Body: "WhatsApp"}) }))
			d := p.Locator("dialog[open]")
			inside := func(role, name string) pw.Locator {
				return d.GetByRole(pw.AriaRole(role), pw.LocatorGetByRoleOptions{Name: name, Exact: pw.Bool(true)})
			}
			copied := func() string {
				t.Helper()
				text, err := p.Evaluate("navigator.clipboard.readText()")
				must(t, err)
				return strings.ReplaceAll(text.(string), "\r\n", "\n")
			}
			message := func() string {
				t.Helper()
				v, err := p.field("Mensagem").InputValue()
				must(t, err)
				return v
			}

			// Hoje avisa, sem dizer quanto é, e leva direto a cobrar.
			p.open("/hoje")
			stopped := p.role("region", "Está parado")
			p.sees(stopped, "Pagamento de abril atrasado")
			p.sees(stopped, "Venceu em 10/05")
			if text := strings.Join(texts(t, stopped), ""); strings.Contains(text, "R$") || strings.Contains(text, "maio") {
				t.Errorf("Hoje mostra o valor, ou o que ainda não venceu: %s", text)
			}
			must(t, expectUI.Locator(p.Locator("nav .badge")).ToHaveText("1"))
			must(t, stopped.GetByRole("link").Filter(pw.LocatorFilterOptions{HasText: "Pagamento"}).Click())

			// A primeira vez pede como se recebe; depois abre a mensagem.
			p.sees(d, "Antes da primeira cobrança, diga como quer receber.")
			p.atPath("/cobranca")
			p.choose("Tipo de chave", "CPF")
			p.fill("Chave Pix", "123.456.789-00")
			p.fill("Nome de quem recebe", "Marina Álves")
			p.fill("Cidade", "São Paulo")
			p.value(p.field("Dia do vencimento"), "10")
			must(t, inside("button", "Salvar e cobrar").Click())
			p.sees(d.GetByRole("alert"), "Não parece uma chave do tipo CPF.")
			p.fill("Chave Pix", "123.456.789-09")
			must(t, inside("button", "Salvar e cobrar").Click())
			p.sees(d, "Abril, R$ 290,00, venceu em 10/05, há 30 dias")
			want := "Olá! O pagamento das aulas particulares de Lia em abril venceu em 10/05 e ainda não o recebi. Se já pagou, desconsidere esta mensagem.\n\n" +
				"2 aulas de R$ 95,00: dias 7 e 14.\n1 aula de R$ 100,00: dia 28.\nTotal: R$ 290,00.\n\n" +
				"Pix (CPF): 12345678909, em nome de Marina Álves.\n\nQualquer dúvida, é só falar."
			if got := message(); got != want {
				t.Errorf("mensagem de atraso:\n%s\nesperava:\n%s", got, want)
			}

			// O que se muda no texto é o que se copia e o que vai para o WhatsApp.
			edited := "Oi, Rui & Ana!\n100% certo? #abril"
			p.fill("Mensagem", edited)
			must(t, inside("button", "Copiar").Click())
			p.sees(d, "Mensagem copiada.")
			if got := copied(); got != edited {
				t.Errorf("copiou %q", got)
			}
			must(t, inside("button", "Copiar o código").Click())
			p.sees(d, "Código copiado.")
			if pix := readPix(t, copied()); pix["54"] != "290.00" || pix["26.01"] != "12345678909" || pix["59"] != "MARINA ALVES" || pix["60"] != "SAO PAULO" {
				t.Errorf("código Pix: %v", pix)
			}
			whats, err := p.Context().ExpectPage(func() error { return inside("link", "Abrir no WhatsApp").Click() })
			must(t, err)
			u, err := url.Parse(whats.URL())
			must(t, err)
			if u.Host != "wa.me" || u.Path != "/" || u.Query().Get("text") != edited {
				t.Errorf("WhatsApp: %s", whats.URL())
			}
			must(t, whats.Close())
			must(t, inside("button", "Fechar").Click())

			// Um mês fechado que ainda não venceu, e o mês a meio.
			p.click("button", "Cobrar: Lia, Reforço, maio")
			p.sees(d, "Maio, R$ 100,00, vence amanhã, 10/06")
			if got := message(); !strings.HasPrefix(got, "Olá! Segue a conta das aulas particulares de Lia em maio.\n") || !strings.Contains(got, "Total: R$ 100,00, até 10/06.") {
				t.Errorf("mensagem de maio:\n%s", got)
			}
			must(t, inside("button", "Fechar").Click())
			lia.taught("2025-06-02", obj{})

			// Paga-se maio, desfaz-se, e volta-se a pagar abril.
			old := p.role("region", "De meses anteriores")
			p.click("button", "Marcar como pago: Lia, Reforço, maio")
			p.sees(p.role("status", ""), "Lia, maio: pago hoje.")
			must(t, expectUI.Locator(old.GetByRole("listitem")).ToHaveCount(1))
			p.click("button", "Desfazer pagamento: Lia, Reforço, maio")
			must(t, expectUI.Locator(old.GetByRole("listitem")).ToHaveCount(2))
			must(t, expectUI.Locator(p.Locator(".undo")).ToHaveCount(0))
			p.click("button", "Marcar como pago: Lia, Reforço, abril")
			must(t, expectUI.Locator(old.GetByRole("listitem")).ToHaveCount(1))

			// Depois de pago, mais uma aula: a mensagem pede só o que falta.
			lia.taught("2025-04-29", obj{})
			p.open("/cobranca")
			p.sees(old, "Recebeu R$ 290,00, faltam R$ 100,00")
			p.click("button", "Cobrar: Lia, Reforço, abril")
			if got := message(); !strings.HasPrefix(got, "Olá! Falta uma parte do pagamento das aulas particulares de Lia em abril, que venceu em 10/05.") ||
				!strings.Contains(got, "Total: R$ 390,00. Já recebi R$ 290,00.\nFalta: R$ 100,00.") {
				t.Errorf("mensagem do que falta:\n%s", got)
			}
			code, err := d.GetByLabel("Código Pix copia e cola").InputValue()
			must(t, err)
			if pix := readPix(t, code); pix["54"] != "100.00" {
				t.Errorf("código do que falta: %v", pix)
			}
			must(t, inside("button", "Fechar").Click())
			p.click("button", "Cobrar: Lia, Reforço, junho")
			if got := message(); !strings.Contains(got, "de Lia em junho, até hoje.") {
				t.Errorf("mensagem do mês a meio:\n%s", got)
			}
			must(t, inside("button", "Fechar").Click())

			// Com o vencimento a 9, maio vence hoje.
			if s == phone {
				p.click("button", "Pix e vencimento")
			} else {
				p.sees(p.role("region", "Como recebe"), "12345678909")
				p.click("button", "Mudar o Pix e o vencimento")
			}
			p.value(p.field("Chave Pix"), "12345678909")
			p.fill("Dia do vencimento", "9")
			must(t, inside("button", "Salvar").Click())
			p.closed()
			p.sees(old, "Vence hoje, 09/06")

			// Outra matéria da mesma aluna: os nomes passam a distingui-las.
			class := call[obj](c, "GET", lia.ws+"/billing", nil, 200)["months"].([]any)[0].(obj)["class_id"]
			call[obj](c, "POST", lia.ws+"/courses", obj{"class_id": class, "subject": "Física"}, 201)
			p.open("/cobranca")
			p.sees(old, "Lia (Reforço), abril")
			if got := texts(t, p.role("region", "Contas do mês").Locator(".what strong")); !slices.Equal(got, []string{"Lia (Física)", "Lia (Reforço)"}) {
				t.Errorf("duas matérias: %q", got)
			}
		})
	}
}
