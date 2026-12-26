//go:build e2e

package e2e

import (
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	pw "github.com/mxschmitt/playwright-go"
)

// O navegador é um só para todos os testes; cada um abre um contexto isolado.
// O Playwright e o Chromium são descarregados na primeira vez.
var browser = sync.OnceValues(func() (pw.Browser, error) {
	options := &pw.RunOptions{Browsers: []string{"chromium"}, OnlyInstallShell: true, Stdout: os.Stderr}
	if err := pw.Install(options); err != nil {
		return nil, err
	}
	driver, err := pw.Run(options)
	if err != nil {
		return nil, err
	}
	stopBrowser = driver.Stop
	return driver.Chromium.Launch()
})

var stopBrowser = func() error { return nil }

var expectUI = pw.NewPlaywrightAssertions(10_000)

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
	b, err := browser()
	if err != nil {
		t.Fatal(err)
	}
	ctx, err := b.NewContext(pw.BrowserNewContextOptions{
		Viewport: &pw.Size{Width: s.width, Height: s.height},
		HasTouch: pw.Bool(s == phone), IsMobile: pw.Bool(s == phone),
		Locale: pw.String("pt-BR"), TimezoneId: pw.String("America/Sao_Paulo"),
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
	page.OnPageError(func(err error) { report(err.Error()) })
	page.OnConsole(func(m pw.ConsoleMessage) {
		if m.Type() == "error" {
			report(m.Text())
		}
	})
	t.Cleanup(func() {
		mu.Lock()
		defer mu.Unlock()
		if len(problems) > 0 && !p.allowErrors {
			t.Errorf("erros na página:\n%s", strings.Join(problems, "\n"))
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
