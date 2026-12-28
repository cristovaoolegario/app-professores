//go:build e2e

package e2e

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	pw "github.com/mxschmitt/playwright-go"
)

// measureCards lê fotografias simuladas e conta o que o leitor acertou.
const measureCards = `async ({ from, to, seed, hard }) => {
	const [{ photo }, { read, toGray }, { formOf, compare }] = await Promise.all(["simular", "leitor", "ensaio"].map((m) => import("./" + m + ".js")));
	const out = { Photos: 0, Unread: 0, Right: 0, Doubt: 0, Fixed: 0, Wrong: [], Slowest: 0 };
	for (let n = from; n <= to; n++) {
		const gray = await toGray(await photo(n, seed, hard));
		const start = performance.now();
		const { cards } = read(gray, formOf);
		out.Slowest = Math.max(out.Slowest, Math.round(performance.now() - start));
		out.Photos++;
		if (cards.length !== 1 || cards[0].number !== n) { out.Unread++; continue; }
		const { right, doubt, fixed, wrong } = compare(cards[0]);
		out.Right += right;
		out.Doubt += doubt;
		out.Fixed += fixed;
		for (const w of wrong) out.Wrong.push(` + "`cartão ${n}, questão ${w.question}: era ${w.asked}, leu ${w.read}`" + `);
	}
	return JSON.stringify(out);
}`

type cardCount struct {
	Photos, Unread, Right, Doubt, Fixed, Slowest int
	Wrong                                        []string
}

func measure(t *testing.T, p *tab, from, to, seed int, hard bool) (c cardCount) {
	t.Helper()
	got, err := p.Evaluate(measureCards, map[string]any{"from": from, "to": to, "seed": seed, "hard": hard})
	must(t, err)
	must(t, json.Unmarshal([]byte(got.(string)), &c))
	return c
}

// O leitor pode ter dúvidas, mas não pode dizer com certeza o que não é.
func TestCardReader(t *testing.T) {
	t.Parallel()
	p := newTab(t, desktop, nil)
	p.open(siteURL(t) + "cartao/")
	for _, c := range []struct {
		name          string
		hard          bool
		unread, doubt int
	}{{"boas", false, 0, 9}, {"difíceis", true, 2, 25}} {
		got := measure(t, p, 1, 10, 1, c.hard)
		t.Logf("%s: %+v", c.name, got)
		if len(got.Wrong) > 0 || got.Unread > c.unread || got.Doubt > c.doubt {
			t.Errorf("fotografias %s: %+v", c.name, got)
		}
	}
}

// Uma folha com dois cartões lê-se de uma vez.
func TestCardPair(t *testing.T) {
	t.Parallel()
	p := newTab(t, desktop, nil)
	p.open(siteURL(t) + "cartao/")
	got, err := p.Evaluate(`async () => {
		const [{ photo }, { read, toGray }, { formOf, compare }] = await Promise.all(["simular", "leitor", "ensaio"].map((m) => import("./" + m + ".js")));
		const canvas = Object.assign(document.createElement("canvas"), { width: 1600, height: 2400 });
		for (const [i, n] of [2, 11].entries()) canvas.getContext("2d").drawImage(await createImageBitmap(await photo(n, 1, false)), 0, 1200 * i);
		const { cards } = read(await toGray(await new Promise((r) => canvas.toBlob(r, "image/jpeg"))), formOf);
		return cards.map((c) => c.number + ":" + compare(c).wrong.length).sort().join(" ");
	}`)
	must(t, err)
	if got != "11:0 2:0" {
		t.Errorf("cartões lidos: %v", got)
	}
}

// Escolher uma foto na página dá o resultado do cartão, e uma foto sem cartão di-lo.
func TestCardPage(t *testing.T) {
	t.Parallel()
	for _, s := range []screen{phone, desktop} {
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			p := newTab(t, s, nil)
			p.open(siteURL(t) + "cartao/")
			p.heading("Ensaio do cartão-resposta")
			got, err := p.Evaluate(`async () => {
				const { photo } = await import("./simular.js");
				const bytes = new Uint8Array(await (await photo(3, 1, false)).arrayBuffer());
				return btoa(Array.from(bytes, (b) => String.fromCharCode(b)).join(""));
			}`)
			must(t, err)
			data, err := base64.StdEncoding.DecodeString(got.(string))
			must(t, err)
			file := filepath.Join(t.TempDir(), "cartao-3.jpg")
			must(t, os.WriteFile(file, data, 0o600))
			must(t, p.field("Escolher as fotos").SetInputFiles([]string{file, "../internal/web/static/icon-192.png"}))
			p.sees(p.Locator("#lidas"), "Cartão 3: ")
			p.sees(p.Locator("#lidas"), "0 erros")
			p.sees(p.Locator("#lidas"), "só encontrei 0 dos 4 quadrados")
			p.sees(p.Locator("#resumo"), "2 fotos, 1 por ler")
			if s.name == phone.name {
				must(t, p.SetViewportSize(320, 700))
			}
			over, err := p.Evaluate("document.documentElement.scrollWidth - document.documentElement.clientWidth")
			must(t, err)
			if over != 0 {
				t.Errorf("sobram %v px na largura", over)
			}
		})
	}
}

// Imprimir dá a lista do que marcar e dois cartões por folha.
func TestCardPrint(t *testing.T) {
	t.Parallel()
	p := newTab(t, desktop, nil)
	must(t, p.AddInitScript(pw.Script{Content: pw.String("window.print = () => { window.printed = true; };")}))
	p.open(siteURL(t) + "cartao/")
	p.click("button", "Imprimir")
	must(t, expectUI.Locator(p.Locator("#papel .task")).ToHaveCount(20))
	must(t, expectUI.Locator(p.Locator("#papel .leaf")).ToHaveCount(10))
	must(t, expectUI.Locator(p.Locator("#papel svg")).ToHaveCount(20))
	pdf, err := p.PDF(pw.PagePdfOptions{PreferCSSPageSize: pw.Bool(true)})
	must(t, err)
	if dir := os.Getenv("CARD_DIR"); dir != "" {
		must(t, os.WriteFile(filepath.Join(dir, "cartoes.pdf"), pdf, 0o600))
	}
	if printed, err := p.Evaluate("window.printed"); err != nil || printed != true {
		t.Errorf("não mandou imprimir: %v, %v", printed, err)
	}
}

// A medição grande, à mão: CARD_DIR=pasta go test -tags e2e -run TestCardMeasure ./e2e
func TestCardMeasure(t *testing.T) {
	dir := os.Getenv("CARD_DIR")
	if dir == "" {
		t.Skip("só com CARD_DIR")
	}
	seed := 2
	if s := os.Getenv("CARD_SEED"); s != "" {
		var err error
		seed, err = strconv.Atoi(s)
		must(t, err)
	}
	u := siteURL(t)
	for _, hard := range []bool{false, true} {
		for part := range 2 {
			t.Run(fmt.Sprintf("%v %d", hard, part), func(t *testing.T) {
				t.Parallel()
				p := newTab(t, desktop, nil)
				p.open(u + "cartao/")
				got := measure(t, p, 1, 40, seed+part, hard)
				t.Logf("%+v", got)
			})
		}
	}
}
