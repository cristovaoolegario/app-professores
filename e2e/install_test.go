//go:build e2e

package e2e

import (
	"encoding/json"
	"fmt"
	"image/png"
	"net/http"
	"testing"

	pw "github.com/mxschmitt/playwright-go"
)

// O navegador encontra e entende o manifesto, antes e depois de entrar, com o
// que o Chrome exige para instalar. O Chromium dos testes não sabe instalar:
// Page.getInstallabilityErrors diz sempre que está tudo bem.
func TestInstallable(t *testing.T) {
	t.Parallel()
	c := signIn(t, newEmail())
	for path, who := range map[string]*client{"/entrar": nil, "/hoje": c} {
		p := newTab(t, phone, who)
		p.open(path)
		cdp, err := p.Context().NewCDPSession(p.Page)
		must(t, err)
		got, err := cdp.Send("Page.getAppManifest", map[string]any{})
		must(t, err)
		raw, err := json.Marshal(got)
		must(t, err)
		var m struct {
			URL      string
			Errors   []any
			Manifest struct {
				Name, Display, StartURL, Scope string
				Icons                          []struct{ Sizes string }
			}
		}
		must(t, json.Unmarshal(raw, &m))
		if m.URL != baseURL+"/static/app.webmanifest" || len(m.Errors) > 0 {
			t.Errorf("%s: manifesto %q, erros %v", path, m.URL, m.Errors)
		}
		if a := m.Manifest; a.Name == "" || a.Display != "kStandalone" ||
			a.StartURL != baseURL+"/hoje" || a.Scope != baseURL+"/" || len(a.Icons) < 3 {
			t.Errorf("%s: %+v", path, a)
		}
	}
}

func TestManifestFiles(t *testing.T) {
	t.Parallel()
	get := func(path, kind string) *http.Response {
		resp, err := http.Get(baseURL + path)
		must(t, err)
		t.Cleanup(func() { _ = resp.Body.Close() })
		if got := resp.Header.Get("Content-Type"); resp.StatusCode != 200 || got != kind {
			t.Errorf("%s: %d, %q", path, resp.StatusCode, got)
		}
		return resp
	}
	type link struct{ URL string }
	var m struct {
		StartURL  string `json:"start_url"`
		Icons     []struct{ Src, Sizes, Type string }
		Shortcuts []link
	}
	must(t, json.NewDecoder(get("/static/app.webmanifest", "application/manifest+json").Body).Decode(&m))
	sizes := map[string]string{"/static/apple-touch-icon.png": "180x180"}
	for _, i := range m.Icons {
		sizes[i.Src] = i.Sizes
	}
	for src, want := range sizes {
		img, err := png.DecodeConfig(get(src, "image/png").Body)
		must(t, err)
		if got := fmt.Sprintf("%dx%d", img.Width, img.Height); got != want {
			t.Errorf("%s: %s, o manifesto diz %s", src, got, want)
		}
	}
	get("/static/icon.svg", "image/svg+xml")

	// Cada entrada do app é uma tela que existe.
	c := signIn(t, newEmail())
	for _, s := range append(m.Shortcuts, link{m.StartURL}) {
		c.get(s.URL, 200)
	}
}

func TestScreenInstall(t *testing.T) {
	t.Parallel()
	c := signIn(t, newEmail())
	section := func(p *tab) pw.Locator { return p.role("region", "Instalar no aparelho") }
	open := func(script string) *tab {
		p := newTab(t, phone, c)
		must(t, p.AddInitScript(pw.Script{Content: pw.String(script)}))
		p.open("/ajustes")
		p.heading("Ajustes")
		return p
	}

	// Sem aviso do navegador ficam as instruções; quando ele chega, o botão.
	p := open("")
	p.sees(section(p), "No menu do navegador")
	p.hidden(p.GetByText("Instalar o app"))
	_, err := p.Evaluate(`() => {
		const event = new Event("beforeinstallprompt", { cancelable: true });
		event.prompt = async () => { window.asked = (window.asked ?? 0) + 1; };
		dispatchEvent(event);
	}`)
	must(t, err)
	p.hidden(p.GetByText("No menu do navegador"))
	p.click("button", "Instalar o app")
	p.hidden(p.GetByText("Instalar o app"))
	asked, err := p.Evaluate("window.asked")
	must(t, err)
	if fmt.Sprint(asked) != "1" {
		t.Errorf("pedidos ao navegador: %v", asked)
	}
	_, err = p.Evaluate(`() => { dispatchEvent(new Event("appinstalled")); }`)
	must(t, err)
	p.sees(section(p), "Instalado. Procure o ícone Diário no aparelho.")

	iphone := open(`Object.defineProperty(navigator, "userAgent", { get: () => "Mozilla/5.0 (iPhone; CPU iPhone OS 20_0 like Mac OS X)" })`)
	iphone.sees(section(iphone), "Adicionar à Tela de Início")
	iphone.sees(section(iphone), "entre com o Google")

	// Dentro do app instalado não há nada a convidar.
	inside := open(`Object.defineProperty(navigator, "standalone", { get: () => true })`)
	must(t, expectUI.Locator(section(inside)).ToHaveCount(0))
}
