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
const measureCards = `async ({ from, to, seed, hard, shape }) => {
	const [{ photo }, { read, toGray }, { formOf, compare }, { forms }] = await Promise.all(["simular", "leitor", "ensaio", "cartao"].map((m) => import("./" + m + ".js")));
	const out = { Photos: 0, Unread: 0, Right: 0, Doubt: 0, Fixed: 0, Wrong: [], Slowest: 0 };
	for (let n = from; n <= to; n++) {
		const gray = await toGray(await photo(n, seed, hard, shape));
		const start = performance.now();
		const { cards } = read(gray, formOf);
		out.Slowest = Math.max(out.Slowest, Math.round(performance.now() - start));
		out.Photos++;
		if (cards.length !== 1 || cards[0].number !== n || cards[0].form !== forms[shape]) { out.Unread++; continue; }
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

// Os dois formatos do cartão: em pé e deitado.
var cardShapes = []string{"tall", "wide"}

func measure(t *testing.T, p *tab, from, to, seed int, hard bool, shape string) (c cardCount) {
	t.Helper()
	got, err := p.Evaluate(measureCards, map[string]any{"from": from, "to": to, "seed": seed, "hard": hard, "shape": shape})
	must(t, err)
	must(t, json.Unmarshal([]byte(got.(string)), &c))
	return c
}

// O leitor pode ter dúvidas, mas não pode dizer com certeza o que não é.
func TestCardReader(t *testing.T) {
	t.Parallel()
	u := siteURL(t)
	for _, shape := range cardShapes {
		t.Run(shape, func(t *testing.T) {
			t.Parallel()
			p := newTab(t, desktop, nil)
			p.open(u + "cartao/")
			for _, c := range []struct {
				name          string
				hard          bool
				unread, doubt int
			}{{"boas", false, 0, 9}, {"difíceis", true, 2, 25}} {
				got := measure(t, p, 1, 10, 1, c.hard, shape)
				t.Logf("%s: %+v", c.name, got)
				if len(got.Wrong) > 0 || got.Unread > c.unread || got.Doubt > c.doubt {
					t.Errorf("fotografias %s: %+v", c.name, got)
				}
			}
		})
	}
}

// Dois cartões na mesma foto leem-se de uma vez, mesmo um em pé e outro deitado.
func TestCardPair(t *testing.T) {
	t.Parallel()
	p := newTab(t, desktop, nil)
	p.open(siteURL(t) + "cartao/")
	got, err := p.Evaluate(`async () => {
		const [{ photo }, { read, toGray }, { formOf, compare }] = await Promise.all(["simular", "leitor", "ensaio"].map((m) => import("./" + m + ".js")));
		const canvas = Object.assign(document.createElement("canvas"), { width: 1600, height: 2800 });
		for (const [n, shape, y] of [[2, "wide", 0], [11, "tall", 1200]]) canvas.getContext("2d").drawImage(await createImageBitmap(await photo(n, 1, false, shape)), 0, y);
		const { cards } = read(await toGray(await new Promise((r) => canvas.toBlob(r, "image/jpeg"))), formOf);
		return cards.map((c) => c.number + " " + c.form.name + ":" + compare(c).wrong.length).sort().join(", ");
	}`)
	must(t, err)
	if got != "11 Em pé:0, 2 Deitado:0" {
		t.Errorf("cartões lidos: %v", got)
	}
}

// Escolher uma foto na página dá o resultado do cartão, e uma foto sem cartão di-lo.
func TestCardPage(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		screen
		shape, read string
	}{{phone, "tall", "em pé"}, {desktop, "wide", "deitado"}} {
		s := c.screen
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			p := newTab(t, s, nil)
			p.open(siteURL(t) + "cartao/")
			p.heading("Ensaio do cartão-resposta")
			got, err := p.Evaluate(`async (shape) => {
				const { photo } = await import("./simular.js");
				const bytes = new Uint8Array(await (await photo(3, 1, false, shape)).arrayBuffer());
				return btoa(Array.from(bytes, (b) => String.fromCharCode(b)).join(""));
			}`, c.shape)
			must(t, err)
			data, err := base64.StdEncoding.DecodeString(got.(string))
			must(t, err)
			file := filepath.Join(t.TempDir(), "cartao-3.jpg")
			must(t, os.WriteFile(file, data, 0o600))
			must(t, p.field("Escolher as fotos").SetInputFiles([]string{file, "../internal/web/static/icon-192.png"}))
			p.sees(p.Locator("#lidas"), "Cartão 3, "+c.read+": ")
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

// Imprimir dá a lista do que marcar e dois cartões por folha, metade de cada formato.
func TestCardPrint(t *testing.T) {
	t.Parallel()
	p := newTab(t, desktop, nil)
	must(t, p.AddInitScript(pw.Script{Content: pw.String("window.print = () => { window.printed = true; };")}))
	p.open(siteURL(t) + "cartao/")
	p.click("button", "Imprimir")
	must(t, expectUI.Locator(p.Locator("#papel .task")).ToHaveCount(20))
	must(t, expectUI.Locator(p.Locator("#papel .leaf")).ToHaveCount(10))
	must(t, expectUI.Locator(p.Locator("#papel .tall svg")).ToHaveCount(10))
	must(t, expectUI.Locator(p.Locator("#papel .wide svg")).ToHaveCount(10))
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
	for _, shape := range cardShapes {
		for _, hard := range []bool{false, true} {
			for part := range 2 {
				t.Run(fmt.Sprintf("%s %v %d", shape, hard, part), func(t *testing.T) {
					t.Parallel()
					p := newTab(t, desktop, nil)
					p.open(u + "cartao/")
					got := measure(t, p, 1, 40, seed+part, hard, shape)
					t.Logf("%s: %+v", t.Name(), got)
				})
			}
		}
	}
}
