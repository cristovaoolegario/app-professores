//go:build e2e

package e2e

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"

	pw "github.com/mxschmitt/playwright-go"
)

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
