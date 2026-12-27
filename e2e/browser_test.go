//go:build e2e

package e2e

import (
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	pw "github.com/mxschmitt/playwright-go"
)

// O Playwright e o Chromium são descarregados na primeira vez.
var driverOptions = sync.OnceValues(func() (*pw.RunOptions, error) {
	options := &pw.RunOptions{Browsers: []string{"chromium"}, OnlyInstallShell: true, Stdout: os.Stderr}
	return options, pw.Install(options)
})

type engine struct {
	pw.Browser
	stop func() error
}

// Cada navegador, com o seu processo do Playwright, serve um teste de cada vez.
// Com um só para todos, o playwright-go bloqueia às vezes no Windows: a rotina
// que lê as mensagens também escreve ao criar um contexto e, com o canal cheio,
// os dois lados ficam à espera.
var engines = func() chan *engine {
	c := make(chan *engine, 4)
	for range cap(c) {
		c <- nil // arranca quando for preciso
	}
	return c
}()

var busyEngines sync.Map // teste → *engine

func browserFor(t *testing.T) *engine {
	t.Helper()
	if e, ok := busyEngines.Load(t); ok {
		return e.(*engine)
	}
	e := <-engines
	t.Cleanup(func() {
		busyEngines.Delete(t)
		engines <- e
	})
	if e == nil {
		options, err := driverOptions()
		must(t, err)
		driver, err := pw.Run(options)
		must(t, err)
		b, err := driver.Chromium.Launch()
		must(t, err)
		e = &engine{b, driver.Stop}
	}
	busyEngines.Store(t, e)
	return e
}

func stopBrowsers() {
	for range cap(engines) {
		if e := <-engines; e != nil {
			_ = e.stop()
		}
	}
}

var jsLeak = regexp.MustCompile(`false|undefined|null|NaN|\[object`)

// Com a rede lenta (E2E_SLOW), uma busca de muitas semanas demora mais.
var patience = func() time.Duration {
	if os.Getenv("E2E_SLOW") != "" {
		return 40 * time.Second
	}
	return 10 * time.Second
}()

var expectUI = pw.NewPlaywrightAssertions(float64(patience.Milliseconds()))

type screen struct {
	name          string
	width, height int
}

var (
	phone   = screen{"celular", 390, 844}
	desktop = screen{"computador", 1440, 900}
)

type tab struct {
	pw.Page
	t *testing.T
	// Erros que o teste provoca de propósito.
	allowErrors bool
}

// newTab abre um navegador limpo, com a sessão de c se ele não for nil. Falha o
// teste se a página tiver erros de JavaScript ou recusas da CSP.
func newTab(t *testing.T, s screen, c *client) *tab {
	t.Helper()
	return newTabWith(t, s, c, pw.ServiceWorkerPolicyBlock) // os pedidos de um service worker fogem a Route
}

func newTabWith(t *testing.T, s screen, c *client, workers *pw.ServiceWorkerPolicy) *tab {
	t.Helper()
	ctx, err := browserFor(t).NewContext(pw.BrowserNewContextOptions{
		Viewport: &pw.Size{Width: s.width, Height: s.height},
		HasTouch: pw.Bool(s == phone), IsMobile: pw.Bool(s == phone),
		ServiceWorkers: workers,
		Locale:         pw.String("pt-BR"), TimezoneId: pw.String("America/Sao_Paulo"),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ctx.Close() })
	if c != nil {
		u, _ := url.Parse(baseURL)
		for _, cookie := range c.http.Jar.Cookies(u) {
			must(t, ctx.AddCookies([]pw.OptionalCookie{{Name: cookie.Name, Value: cookie.Value, URL: pw.String(baseURL)}}))
		}
	}
	page, err := ctx.NewPage()
	if err != nil {
		t.Fatal(err)
	}
	p := &tab{Page: page, t: t}
	var mu sync.Mutex
	var problems []string
	report := func(text string) {
		mu.Lock()
		defer mu.Unlock()
		problems = append(problems, text)
	}
	t.Cleanup(func() { // um valor de JavaScript que escapou para a tela
		if text, err := page.Locator("body").InnerText(); err == nil {
			if leak := jsLeak.FindString(text); leak != "" {
				t.Errorf("a tela mostra %q:\n%s", leak, text)
			}
		}
	})
	page.OnPageError(func(err error) { report(err.Error()) })
	page.OnConsole(func(m pw.ConsoleMessage) {
		if m.Type() == "error" {
			report(m.Text())
		}
	})
	t.Cleanup(func() {
		mu.Lock()
		defer mu.Unlock()
		if text := "erros na página:\n" + strings.Join(problems, "\n"); len(problems) > 0 && !p.allowErrors {
			t.Error(text)
		} else if len(problems) > 0 && t.Failed() {
			t.Log(text) // podem explicar a falha
		}
	})
	return p
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func (p *tab) open(path string) {
	p.t.Helper()
	if !strings.HasPrefix(path, "http") {
		path = baseURL + path
	}
	_, err := p.Goto(path)
	must(p.t, err)
}

// at põe o relógio da página nesta hora de São Paulo, parado.
func (p *tab) at(when string) {
	p.t.Helper()
	must(p.t, p.Clock().SetFixedTime(clock(p.t, when)))
}

func clock(t *testing.T, when string) time.Time {
	t.Helper()
	// Sem time.LoadLocation: o Windows não traz a base de fusos. Desde 2019 é sempre -03.
	d, err := time.Parse("2006-01-02 15:04 -07", when+" -03")
	must(t, err)
	return d
}

func (p *tab) role(role, name string) pw.Locator {
	return p.GetByRole(pw.AriaRole(role), pw.PageGetByRoleOptions{Name: name, Exact: pw.Bool(true)})
}

func (p *tab) click(role, name string) {
	p.t.Helper()
	if err := p.role(role, name).Click(); err != nil {
		p.t.Fatalf("carregar em %q: %v", name, err)
	}
}

func (p *tab) sees(l pw.Locator, text string) {
	p.t.Helper()
	if err := expectUI.Locator(l).ToContainText(text); err != nil {
		p.t.Errorf("esperava %q: %v", text, err)
	}
}

func (p *tab) heading(name string) {
	p.t.Helper()
	if err := expectUI.Locator(p.role("heading", name)).ToBeVisible(); err != nil {
		body, _ := p.Locator("body").InnerText()
		p.t.Fatalf("falta o título %q: %v\n%s", name, err, body)
	}
}

func (p *tab) atPath(path string) {
	p.t.Helper()
	if err := expectUI.Page(p.Page).ToHaveURL(baseURL + path); err != nil {
		p.t.Fatalf("esperava %s: %v", path, err)
	}
}

// texts devolve os textos dos elementos, com os espaços reduzidos.
func texts(t *testing.T, l pw.Locator) []string {
	t.Helper()
	all, err := l.AllInnerTexts()
	must(t, err)
	for i := range all {
		all[i] = strings.Join(strings.Fields(all[i]), " ")
	}
	return all
}
