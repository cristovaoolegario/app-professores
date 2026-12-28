package exam

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"testing"
)

func sample() []Question {
	return []Question{
		{Kind: Choice, Points: 150, Text: "Qual destas frações é equivalente a 2/3?", Solution: "Multiplicar os dois por 2.", Options: []Option{
			{Text: "3/4", Mistake: "Somou 1 em cima e embaixo"}, {Text: "4/6", Right: true}, {Text: "2/6"}, {Text: "4/3", Mistake: "Só multiplicou em cima"}}},
		{Kind: TF, Points: 150, Text: "Marque V nas frases verdadeiras e F nas falsas.", Options: []Option{
			{Text: "1/2 é igual a 4/8", Right: true}, {Text: "3/5 é igual a 6/15"}, {Text: "10/20 é igual a 1/2", Right: true}}},
		{Kind: Fill, Points: 150, Text: "Três quartos é o mesmo que ___ doze avos.", Answer: "Nove"},
		{Kind: Match, Points: 150, Text: "Ligue cada fração à sua equivalente.", Options: []Option{
			{Text: "1/2", Pair: "5/10"}, {Text: "1/3", Pair: "3/9"}, {Text: "3/4", Pair: "6/8"}}},
		{Kind: Open, Points: 400, Text: "Quem comeu mais?\nExplique <com> \"palavras\" & contas.", Answer: "Os dois comeram o mesmo.", Lines: 4},
	}
}

var paper = Paper{School: "Colégio Exemplo", About: "Matemática, 7º A, 23/06/2027", Topic: "Frações equivalentes"}

func TestB(t *testing.T) {
	b, from := B(sample())
	if !slices.Equal(from, []int{2, 3, 4, 0, 1}) {
		t.Errorf("ordem: %v", from)
	}
	if got := []string{b[3].answer(), b[4].answer()}; !slices.Equal(got, []string{"A", "F, V, V"}) {
		t.Errorf("respostas: %v", got)
	}
	if a := sample(); a[0].answer() != "B" || a[1].answer() != "V, F, V" {
		t.Error("a versão A mudou")
	}
	for _, text := range []string{"Todas as anteriores", "As alternativas A e B", "a e c", "Nenhuma das ACIMA"} {
		q := sample()[:1]
		q[0].Options[3].Text = text
		if b, _ := B(q); b[0].answer() != "B" {
			t.Errorf("%q: a ordem das alternativas mudou", text)
		}
	}
	for n := range 3 { // nenhuma, uma, duas
		if b, _ := B(sample()[:n]); len(b) != n {
			t.Errorf("com %d questões vieram %d", n, len(b))
		}
	}
}

func TestClean(t *testing.T) {
	got, err := Clean([]Question{{Kind: Fill, Points: 50, Text: " a ___ ", Answer: " b ", Lines: 9}, {Kind: Choice, Points: 50, Answer: "x"}})
	if err != nil || got[0].Text != "a ___" || got[0].Answer != "b" || got[0].Lines != 0 || got[1].Answer != "" || got[1].Options == nil {
		t.Errorf("%+v, %v", got, err)
	}
	long := strings.Repeat("a", 4001)
	two := []Option{{Text: "a", Right: true}, {Text: "b", Right: true}}
	for name, c := range map[string]struct {
		q    Question
		want error
	}{
		"tipo":        {Question{Kind: "x", Points: 1}, errKind},
		"sem pontos":  {Question{Kind: Fill}, errPoints},
		"sem linhas":  {Question{Kind: Open, Points: 1}, errLines},
		"linhas":      {Question{Kind: Open, Points: 1, Lines: 21}, errLines},
		"opções":      {Question{Kind: Choice, Points: 1, Options: make([]Option, 6)}, errOptions},
		"onde não há": {Question{Kind: Fill, Points: 1, Options: make([]Option, 1)}, errOptions},
		"duas certas": {Question{Kind: Choice, Points: 1, Options: two}, errRight},
		"nenhuma":     {Question{Kind: Choice, Points: 1, Options: two[:0:0]}, nil},
		"sem certa":   {Question{Kind: Choice, Points: 1, Options: make([]Option, 2)}, errRight},
		"texto":       {Question{Kind: Fill, Points: 1, Text: long}, errText},
		"frase":       {Question{Kind: TF, Points: 1, Options: []Option{{Text: long}}}, errText},
	} {
		if _, err := Clean([]Question{c.q}); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, esperava %v", name, err, c.want)
		}
	}
	if _, err := Clean(make([]Question, 61)); !errors.Is(err, errQuestions) {
		t.Errorf("61 questões: %v", err)
	}
}

func TestPoints(t *testing.T) {
	for value, want := range map[int]string{50: "0,5 ponto", 100: "1 ponto", 150: "1,5 ponto", 200: "2 pontos", 1000: "10 pontos", 225: "2,25 pontos"} {
		if got := points(value); got != want {
			t.Errorf("%d: %q, esperava %q", value, got, want)
		}
	}
}

// lines abre o ficheiro como o Word: confirma que todas as partes são XML válido
// e devolve o texto, um parágrafo por linha.
func lines(t *testing.T, data []byte) []string {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		d := xml.NewDecoder(r)
		var line strings.Builder
		for {
			token, err := d.Token()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatalf("%s: %v", f.Name, err)
			}
			switch e := token.(type) {
			case xml.CharData:
				line.Write(e)
			case xml.StartElement:
				if e.Name.Local == "tab" || e.Name.Local == "br" {
					line.WriteByte(' ')
				}
			case xml.EndElement:
				switch e.Name.Local {
				case "pPr": // as paragens não são texto
					line.Reset()
				case "p":
					out = append(out, strings.Join(strings.Fields(line.String()), " "))
					line.Reset()
				}
			}
		}
	}
	return out
}

func TestWord(t *testing.T) {
	a, err := Student(paper, sample(), "A")
	if err != nil {
		t.Fatal(err)
	}
	b, err := Student(paper, sample(), "B")
	if err != nil {
		t.Fatal(err)
	}
	key, err := Key(paper, sample())
	if err != nil {
		t.Fatal(err)
	}
	if dir := os.Getenv("EXAM_DIR"); dir != "" { // para os abrir no Word
		for name, data := range map[string][]byte{"prova": a, "versao-b": b, "gabarito": key} {
			if err := os.WriteFile(dir+"/"+name+".docx", data, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	for name, c := range map[string]struct {
		data []byte
		want []string
	}{
		"A": {a, []string{
			"Colégio Exemplo Versão A", "Matemática, 7º A, 23/06/2027", "Prova: Frações equivalentes", "Nome Nº Nota",
			"1. Qual destas frações é equivalente a 2/3? (1,5 ponto)", "(A) 3/4", "(B) 4/6", "(C) 2/6", "(D) 4/3",
			"2. Marque V nas frases verdadeiras e F nas falsas. (1,5 ponto)", "( ) 1/2 é igual a 4/8", "( ) 3/5 é igual a 6/15", "( ) 10/20 é igual a 1/2",
			"3. Três quartos é o mesmo que ____________ doze avos. (1,5 ponto)",
			"4. Ligue cada fração à sua equivalente. (1,5 ponto)", "1/2 •", "• 3/9", "1/3 •", "• 6/8", "3/4 •", "• 5/10",
			`5. Quem comeu mais? Explique <com> "palavras" & contas. (4 pontos)`, "", "", "", ""}},
		"B": {b, []string{
			"Colégio Exemplo Versão B", "Matemática, 7º A, 23/06/2027", "Prova: Frações equivalentes", "Nome Nº Nota",
			"1. Três quartos é o mesmo que ____________ doze avos. (1,5 ponto)",
			"2. Ligue cada fração à sua equivalente. (1,5 ponto)", "1/2 •", "• 6/8", "1/3 •", "• 5/10", "3/4 •", "• 3/9",
			`3. Quem comeu mais? Explique <com> "palavras" & contas. (4 pontos)`, "", "", "", "",
			"4. Qual destas frações é equivalente a 2/3? (1,5 ponto)", "(A) 4/6", "(B) 2/6", "(C) 4/3", "(D) 3/4",
			"5. Marque V nas frases verdadeiras e F nas falsas. (1,5 ponto)", "( ) 3/5 é igual a 6/15", "( ) 10/20 é igual a 1/2", "( ) 1/2 é igual a 4/8"}},
		"gabarito": {key, []string{
			"Colégio Exemplo Só para o professor", "Matemática, 7º A, 23/06/2027", "Gabarito: Frações equivalentes",
			"1. Qual destas frações é equivalente a 2/3? (1,5 ponto)", "Resposta: B", "Na versão B é a questão 4, resposta A", "Resolução: Multiplicar os dois por 2.",
			"Marcou A: Somou 1 em cima e embaixo", "Marcou D: Só multiplicou em cima",
			"2. Marque V nas frases verdadeiras e F nas falsas. (1,5 ponto)", "Resposta: V, F, V", "Na versão B é a questão 5, resposta F, V, V",
			"3. Três quartos é o mesmo que ____________ doze avos. (1,5 ponto)", "Resposta: Nove", "Na versão B é a questão 1",
			"4. Ligue cada fração à sua equivalente. (1,5 ponto)", "Resposta: 1/2 com 5/10; 1/3 com 3/9; 3/4 com 6/8", "Na versão B é a questão 2",
			`5. Quem comeu mais? Explique <com> "palavras" & contas. (4 pontos)`, "Resposta: Os dois comeram o mesmo.", "Na versão B é a questão 3"}},
	} {
		if got := lines(t, c.data); !slices.Equal(got, c.want) {
			t.Errorf("%s:\n%s\nesperava\n%s", name, strings.Join(got, "\n"), strings.Join(c.want, "\n"))
		}
	}

	// Sem escola, sem questões e com caracteres que o XML não aceita, continua válido.
	bad := []Question{{Kind: Fill, Points: 100, Text: "a\x00b\x0b"}, {Kind: Match, Points: 100, Options: []Option{{Text: "a", Pair: "b"}}}}
	for _, q := range [][]Question{nil, bad} {
		for _, write := range []func() ([]byte, error){
			func() ([]byte, error) { return Student(Paper{About: "x"}, q, "B") }, func() ([]byte, error) { return Key(Paper{About: "x"}, q) }} {
			data, err := write()
			if err != nil {
				t.Fatal(err)
			}
			if got := lines(t, data); !strings.HasPrefix(got[0], "x ") {
				t.Errorf("sem escola: %q", got)
			}
		}
	}
}
