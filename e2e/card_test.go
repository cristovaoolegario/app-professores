//go:build e2e

package e2e

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	pw "github.com/mxschmitt/playwright-go"
)

// Escolher uma foto na página dá o resultado do cartão, e uma foto sem cartão di-lo.
func TestCardPage(t *testing.T) {
	t.Parallel()
	card := func(shape string) string {
		return "(await import('./simular.js')).photo(3, 1, false, '" + shape + "')"
	}
	exam := func(mode string) string {
		return `(async () => {
			const [{ shoot }, provas] = await Promise.all(["./simular.js", "./provas.js"].map((m) => import(m)));
			const sheet = provas.sheets(0, "` + mode + `")[0];
			return shoot(sheet, provas.truth(sheet.number, 7), { seed: 7, hard: false, tall: true, picture: [1500, 2000], zooms: [[6, 0.5]] });
		})()`
	}
	for _, c := range []struct {
		screen
		photo, read string
	}{
		{phone, card("tall"), "Cartão 3, em pé: "},
		{desktop, card("wide"), "Cartão 3, deitado: "},
		{desktop, exam("box"), "Prova bimestral, 8 questões, aluno 07: "},
		{desktop, exam("marks"), "Prova bimestral, 8 questões, página 1, aluno 07: "},
	} {
		s := c.screen
		t.Run(s.name+"/"+c.read, func(t *testing.T) {
			t.Parallel()
			p := newTab(t, s, nil)
			p.open(siteURL(t) + "cartao/")
			p.heading("Ensaio da correção por fotos")
			got, err := p.Evaluate(`async () => {
				const bytes = new Uint8Array(await (await ` + c.photo + `).arrayBuffer());
				return btoa(Array.from(bytes, (b) => String.fromCharCode(b)).join(""));
			}`)
			must(t, err)
			data, err := base64.StdEncoding.DecodeString(got.(string))
			must(t, err)
			file := filepath.Join(t.TempDir(), "foto.jpg")
			must(t, os.WriteFile(file, data, 0o600))
			must(t, p.field("Escolher as fotos").SetInputFiles([]string{file, "../internal/web/static/icon-192.png"}))
			p.sees(p.Locator("#lidas"), c.read)
			p.sees(p.Locator("#lidas"), "0 erros")
			p.sees(p.Locator("#lidas"), "só encontrei 0 dos 4 quadrados")
			p.sees(p.Locator("#resumo"), "2 fotos, 1 por ler")
			if strings.Contains(c.read, "página 1") {
				p.sees(p.Locator("#resumo"), "aluno 07: falta a página 2.")
			}
			if s.name == phone.name {
				must(t, p.SetViewportSize(320, 700))
			}
			over, err := p.Evaluate("document.documentElement.scrollWidth - document.documentElement.clientWidth")
			must(t, err)
			if dir := os.Getenv("CARD_DIR"); dir != "" {
				_, err := p.Screenshot(pw.PageScreenshotOptions{Path: pw.String(filepath.Join(dir, s.name+".png")), FullPage: pw.Bool(true)})
				must(t, err)
			}
			if over != 0 {
				t.Errorf("sobram %v px na largura", over)
			}
		})
	}
}

var pdfPage = regexp.MustCompile(`/Type\s*/Page\b`)

// Imprimir dá a lista do que marcar e, a seguir, os cartões, dois por folha e metade de
// cada formato, ou uma prova por aluno.
func TestCardPrint(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, mode string
		want       map[string]int
		pages      int // sem contar as da lista
	}{
		{"cartoes", "card", map[string]int{".task": 20, ".leaf": 10, ".tall svg": 10, ".wide svg": 10}, 10},
		{"quadro", "box", map[string]int{".task": 20, ".sheet": 40}, 40},
		{"marcas", "marks", map[string]int{".task": 20, ".sheet": 40}, 40},
		{"mao", "hand", map[string]int{".task": 0, ".sheet": 20}, 20},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			p := newTab(t, desktop, nil)
			must(t, p.AddInitScript(pw.Script{Content: pw.String("window.print = () => { window.printed = true; };")}))
			p.open(siteURL(t) + "cartao/")
			_, err := p.field("Como quer corrigir").SelectOption(pw.SelectOptionValues{Values: &[]string{c.mode}})
			must(t, err)
			p.click("button", "Imprimir")
			for what, n := range c.want {
				must(t, expectUI.Locator(p.Locator("#papel "+what)).ToHaveCount(n))
			}
			if printed, err := p.Evaluate("window.printed"); err != nil || printed != true {
				t.Errorf("não mandou imprimir: %v, %v", printed, err)
			}
			pdf, err := p.PDF(pw.PagePdfOptions{PreferCSSPageSize: pw.Bool(true)})
			must(t, err)
			if dir := os.Getenv("CARD_DIR"); dir != "" {
				must(t, os.WriteFile(filepath.Join(dir, c.name+".pdf"), pdf, 0o600))
			}
			// A lista, se houver, ocupa até cinco páginas. Mais do que isso é uma folha a transbordar.
			if got := len(pdfPage.FindAll(pdf, -1)); got < c.pages || got > c.pages+5 {
				t.Errorf("saíram %d páginas", got)
			}
		})
	}
}
