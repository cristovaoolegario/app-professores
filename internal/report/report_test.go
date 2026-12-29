package report

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"strings"
	"testing"
)

func TestNumbers(t *testing.T) {
	n := func(v int) *int { return &v }
	for _, c := range []struct {
		average       *int
		missed, given int
		want          string
	}{
		{n(770), 2, 30, "Média: 7,7. Faltas: 2 de 30 aulas."}, {n(1000), 0, 30, "Média: 10,0. Sem faltas em 30 aulas."},
		{n(675), 1, 1, "Média: 6,75. Faltas: 1 de 1 aula."}, {n(5), 0, 0, "Média: 0,05."},
		{nil, 3, 9, "Faltas: 3 de 9 aulas."}, {nil, 0, 0, ""},
	} {
		if got := Numbers(c.average, c.missed, c.given); got != c.want {
			t.Errorf("%q, esperava %q", got, c.want)
		}
	}
}

func TestPages(t *testing.T) {
	reports := []Report{{"Alice Prado", "Média: 7,7.", "Resolve com segurança.\n\nAjuda a dupla.", "Marina Alves, Matemática"}, {"Bento Reis", "", "Melhorou.", "Marina Alves, Matemática"}, {"Clara Lima", "", "Explica bem.", "Marina Alves, Matemática"}}
	for name, c := range map[string]struct {
		school string
		one    bool
		breaks int
	}{"folhas": {"Colégio Exemplo", true, 2}, "sem-escola": {"", true, 2}, "seguidos": {"Colégio Exemplo", false, 0}} {
		data, err := Word(Paper{c.school, "Matemática, 7º A, 2º bimestre de 2027"}, reports, c.one)
		if err != nil {
			t.Fatal(err)
		}
		if dir := os.Getenv("REPORT_DIR"); dir != "" { // para os abrir no Word
			if err := os.WriteFile(dir+"/"+name+".docx", data, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			t.Fatal(err)
		}
		f, err := z.Open("word/document.xml")
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(f)
		if err != nil {
			t.Fatal(err)
		}
		if n := strings.Count(string(body), "<w:pageBreakBefore/>"); n != c.breaks {
			t.Errorf("%s: %d quebras de página, esperava %d", name, n, c.breaks)
		}
	}
}
