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
	// Cada navegador, com o seu processo, serve um teste de cada vez: com um só para
	// todos, o playwright-go bloqueia às vezes no Windows.
	engines = make(chan *engine, 4)
)

type engine struct {
	pw.Browser
	stop func() error
}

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
	for range cap(engines) {
		engines <- nil
	}
	code := m.Run()
	for range cap(engines) {
		if e := <-engines; e != nil {
			_ = e.stop()
		}
	}
	return code, nil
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
	e := <-engines
	defer func() { engines <- e }()
	if e == nil {
		driver, err := pw.Run()
		must(t, err)
		b, err := driver.Chromium.Launch()
		must(t, err)
		e = &engine{b, driver.Stop}
	}
	page, err := e.NewPage()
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
	const [{ photo }, { read, toGray }, { find, compare }, { forms }] = await Promise.all(["simular", "leitor", "ensaio", "cartao"].map((m) => import("./" + m + ".js")));
	const out = { Photos: 0, Unread: 0, Right: 0, Doubt: 0, Fixed: 0, Wrong: [], Slowest: 0 };
	for (let n = from; n <= to; n++) {
		const gray = await toGray(await photo(n, seed, hard, shape));
		const start = performance.now();
		const { cards } = read(gray, find);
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

// fails diz se algo passou do limite. doubt é uma parte de todas as respostas.
func (c count) fails(photos, unread int, doubt float64) bool {
	all := c.Right + c.Doubt + c.Fixed + len(c.Wrong)
	return c.Photos != photos || c.Unread > unread || len(c.Wrong) > 0 || float64(c.Doubt) > doubt*float64(all)
}

func (c count) failsExam(hard bool) bool {
	if hard {
		return c.fails(20, 4, 0.08)
	}
	return c.fails(20, 0, 0.02)
}

// sample escolhe as fotos: as de sempre, ou outras com LEITOR_AMOSTRA.
func sample(t *testing.T) int {
	s := os.Getenv("LEITOR_AMOSTRA")
	if s == "" {
		return 2
	}
	n, err := strconv.Atoi(s)
	must(t, err)
	return n
}

// O leitor pode não ler uma foto má e pode ter dúvidas. O que não pode é dizer com
// certeza o que não está no papel: um só erro chumba.
func TestPhotos(t *testing.T) {
	seed := sample(t)
	const cards, parts = 40, 2
	for _, shape := range []string{"tall", "wide"} {
		for _, c := range []struct {
			name          string
			hard          bool
			unread, doubt float64 // o máximo, em parte do total
		}{{"boas", false, 0, 0.005}, {"difíceis", true, 0.1, 0.06}} {
			for part := range parts {
				t.Run(fmt.Sprintf("%s/%s/%d", shape, c.name, part+1), func(t *testing.T) {
					t.Parallel()
					var got count
					run(t, measure, map[string]any{"from": 1, "to": cards, "seed": seed + part, "hard": c.hard, "shape": shape}, &got)
					t.Logf("%+v", got)
					if got.fails(cards, int(c.unread*cards), c.doubt) {
						t.Errorf("fotografias por ler a mais, dúvidas a mais ou erros: %+v", got)
					}
				})
			}
		}
	}
}

// measureExam lê provas inteiras: cada foto é de um aluno, de perto ou com a página toda.
const measureExam = `async ({ exam, mode, page, seed, hard, near }) => {
	const [{ shoot }, { read, toGray }, { check }, provas] = await Promise.all(["simular", "leitor", "ensaio", "provas"].map((m) => import("./" + m + ".js")));
	const out = { Photos: 0, Unread: 0, Right: 0, Doubt: 0, Fixed: 0, Wrong: [], Slowest: 0 };
	const sheet = provas.sheets(exam, mode)[page];
	const [[x, y], , [right, bottom]] = sheet.corners;
	const view = near ? { x: (x + right) / 2, y: (y + bottom) / 2 } : undefined;
	for (let student = 1; student <= 20; student++) {
		const marks = provas.truth(sheet.number, student);
		const shot = { seed: seed * 1000 + exam * 100 + page * 50 + student, hard, view, tall: !near, ...(near ? { picture: [1600, 1200] } : { picture: [1500, 2000], zooms: [[6, 0.5], [5, 1]] }) };
		const gray = await toGray(await shoot(sheet, marks, shot));
		const start = performance.now();
		const { cards } = read(gray, provas.find);
		out.Slowest = Math.max(out.Slowest, Math.round(performance.now() - start));
		out.Photos++;
		if (cards.length !== 1 || cards[0].number !== sheet.number) { out.Unread++; continue; }
		const { right, doubt, fixed, wrong } = check(marks.list, cards[0].answers);
		out.Right += right;
		out.Doubt += doubt;
		out.Fixed += fixed;
		for (const w of wrong) out.Wrong.push(` + "`aluno ${student}, ${w.question}: era ${w.asked || \"em branco\"}, leu ${w.read || \"em branco\"}`" + `);
	}
	return JSON.stringify(out);
}`

// O quadro na primeira página, com três provas de tamanhos diferentes.
func TestBox(t *testing.T) {
	for exam := range 3 {
		for _, near := range []bool{true, false} {
			for _, hard := range []bool{false, true} {
				t.Run(fmt.Sprintf("prova %d/perto %v/difíceis %v", exam+1, near, hard), func(t *testing.T) {
					t.Parallel()
					var got count
					run(t, measureExam, map[string]any{"exam": exam, "mode": "box", "page": 0, "seed": sample(t), "hard": hard, "near": near}, &got)
					t.Logf("%+v", got)
					if got.failsExam(hard) {
						t.Errorf("fotografias por ler a mais, dúvidas a mais ou erros: %+v", got)
					}
				})
			}
		}
	}
}

// A borda de uma sombra já passou por marca, numa prova a lápis desta amostra.
func TestShadow(t *testing.T) {
	t.Parallel()
	var got count
	run(t, measureExam, map[string]any{"exam": 2, "mode": "box", "page": 0, "seed": 6, "hard": true, "near": true}, &got)
	if got.failsExam(true) {
		t.Errorf("%+v", got)
	}
}

// As marcas em cada questão: a folha toda, e cada página à parte.
func TestMarks(t *testing.T) {
	for _, c := range []struct{ exam, page int }{{0, 0}, {0, 1}, {1, 0}, {2, 0}, {2, 1}, {2, 2}} {
		for _, hard := range []bool{false, true} {
			t.Run(fmt.Sprintf("prova %d/página %d/difíceis %v", c.exam+1, c.page+1, hard), func(t *testing.T) {
				t.Parallel()
				var got count
				run(t, measureExam, map[string]any{"exam": c.exam, "mode": "marks", "page": c.page, "seed": sample(t), "hard": hard, "near": false}, &got)
				t.Logf("%+v", got)
				if got.failsExam(hard) {
					t.Errorf("fotografias por ler a mais, dúvidas a mais ou erros: %+v", got)
				}
			})
		}
	}
}

// Uma prova para corrigir à mão não se pode tomar por uma folha de respostas.
func TestHand(t *testing.T) {
	t.Parallel()
	var got struct{ Photos, Read int }
	run(t, `async () => {
		const [{ shoot }, { read, toGray }, provas] = await Promise.all(["simular", "leitor", "provas"].map((m) => import("./" + m + ".js")));
		const out = { Photos: 0, Read: 0 };
		for (const exam of provas.exams.keys()) for (const page of provas.sheets(exam, "hand")) for (const hard of [false, true]) {
			const photo = await shoot({ ...page, groups: [] }, { way: "", list: [] }, { seed: 300 + out.Photos, hard, tall: true, picture: [1500, 2000], zooms: [[6, 0.5], [5, 1]] });
			out.Photos++;
			out.Read += read(await toGray(photo), provas.find).cards.length;
		}
		return JSON.stringify(out);
	}`, nil, &got)
	if got.Photos < 6 || got.Read != 0 {
		t.Errorf("%+v", got)
	}
}

// Dois cartões na mesma foto leem-se de uma vez, mesmo um em pé e outro deitado.
func TestPair(t *testing.T) {
	t.Parallel()
	var got []string
	run(t, `async () => {
		const [{ photo }, { read, toGray }, { find, compare }] = await Promise.all(["simular", "leitor", "ensaio"].map((m) => import("./" + m + ".js")));
		const canvas = Object.assign(document.createElement("canvas"), { width: 1600, height: 2800 });
		for (const [n, shape, y] of [[2, "wide", 0], [11, "tall", 1200]]) canvas.getContext("2d").drawImage(await createImageBitmap(await photo(n, 1, false, shape)), 0, y);
		const { cards } = read(await toGray(await new Promise((r) => canvas.toBlob(r, "image/jpeg"))), find);
		return JSON.stringify(cards.map((c) => c.number + " " + c.form.name + ", erros: " + compare(c).wrong.length).sort());
	}`, nil, &got)
	if want := `["11 Em pé, erros: 0" "2 Deitado, erros: 0"]`; fmt.Sprintf("%q", got) != want {
		t.Errorf("veio %q, esperava %s", got, want)
	}
}
