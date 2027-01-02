//go:build e2e

// Package leitor prova o leitor dos cartões-resposta com fotografias simuladas.
// Só precisa do navegador: nem da base de dados nem da API.
package leitor

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"

	"app-professores/site"

	pw "github.com/mxschmitt/playwright-go"
)

var (
	siteURL string
	browser pw.Browser
)

func TestMain(m *testing.M) {
	code, err := setup(m)
	if err != nil {
		fmt.Fprintln(os.Stderr, "preparar o leitor:", err)
		code = 1
	}
	os.Exit(code)
}

func setup(m *testing.M) (int, error) {
	dir, err := os.MkdirTemp("", "leitor")
	if err != nil {
		return 0, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	if err := site.Build(dir); err != nil {
		return 0, err
	}
	s := httptest.NewServer(http.FileServer(http.Dir(dir)))
	defer s.Close()
	siteURL = s.URL

	if err := pw.Install(&pw.RunOptions{Browsers: []string{"chromium"}}); err != nil {
		return 0, err
	}
	driver, err := pw.Run()
	if err != nil {
		return 0, err
	}
	defer func() { _ = driver.Stop() }()
	if browser, err = driver.Chromium.Launch(); err != nil {
		return 0, err
	}
	defer func() { _ = browser.Close() }()
	return m.Run(), nil
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// run corre uma função na página do ensaio e guarda em out o JSON que ela devolve.
func run(t *testing.T, script string, arg, out any) {
	t.Helper()
	page, err := browser.NewPage()
	must(t, err)
	defer func() { _ = page.Close() }()
	_, err = page.Goto(siteURL + "/cartao/")
	must(t, err)
	got, err := page.Evaluate(script, arg)
	must(t, err)
	text, ok := got.(string)
	if !ok {
		t.Fatalf("a página devolveu %v", got)
	}
	must(t, json.Unmarshal([]byte(text), out))
}

// measure lê fotografias simuladas e conta o que o leitor acertou.
const measure = `async ({ from, to, seed, hard, shape }) => {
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
		for (const w of wrong) out.Wrong.push(` + "`cartão ${n}, questão ${w.question}: era ${w.asked || \"em branco\"}, leu ${w.read || \"em branco\"}`" + `);
	}
	return JSON.stringify(out);
}`

type count struct {
	Photos, Unread, Right, Doubt, Fixed, Slowest int
	Wrong                                        []string
}

// O leitor pode não ler uma foto má e pode ter dúvidas. O que não pode é dizer com
// certeza o que não está no papel: um só erro chumba.
// LEITOR_AMOSTRA escolhe outras fotos.
func TestPhotos(t *testing.T) {
	seed := 2
	if s := os.Getenv("LEITOR_AMOSTRA"); s != "" {
		var err error
		seed, err = strconv.Atoi(s)
		must(t, err)
	}
	const cards, parts = 40, 2
	for _, shape := range []string{"tall", "wide"} {
		for _, c := range []struct {
			name          string
			hard          bool
			unread, doubt float64 // o máximo, em parte do total
		}{{"boas", false, 0, 0.005}, {"difíceis", true, 0.1, 0.03}} {
			for part := range parts {
				t.Run(fmt.Sprintf("%s/%s/%d", shape, c.name, part+1), func(t *testing.T) {
					t.Parallel()
					var got count
					run(t, measure, map[string]any{"from": 1, "to": cards, "seed": seed + part, "hard": c.hard, "shape": shape}, &got)
					t.Logf("%+v", got)
					marks := got.Right + got.Doubt + got.Fixed + len(got.Wrong)
					if got.Photos != cards || len(got.Wrong) > 0 || float64(got.Unread) > c.unread*cards || float64(got.Doubt) > c.doubt*float64(marks) {
						t.Errorf("fotografias a mais por ler, dúvidas a mais ou erros: %+v", got)
					}
				})
			}
		}
	}
}

// Dois cartões na mesma foto leem-se de uma vez, mesmo um em pé e outro deitado.
func TestPair(t *testing.T) {
	t.Parallel()
	var got []string
	run(t, `async () => {
		const [{ photo }, { read, toGray }, { formOf, compare }] = await Promise.all(["simular", "leitor", "ensaio"].map((m) => import("./" + m + ".js")));
		const canvas = Object.assign(document.createElement("canvas"), { width: 1600, height: 2800 });
		for (const [n, shape, y] of [[2, "wide", 0], [11, "tall", 1200]]) canvas.getContext("2d").drawImage(await createImageBitmap(await photo(n, 1, false, shape)), 0, y);
		const { cards } = read(await toGray(await new Promise((r) => canvas.toBlob(r, "image/jpeg"))), formOf);
		return JSON.stringify(cards.map((c) => c.number + " " + c.form.name + ", erros: " + compare(c).wrong.length).sort());
	}`, nil, &got)
	if want := `["11 Em pé, erros: 0" "2 Deitado, erros: 0"]`; fmt.Sprintf("%q", got) != want {
		t.Errorf("veio %q, esperava %s", got, want)
	}
}
