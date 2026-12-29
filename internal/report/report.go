// Package report escreve no Word os pareceres prontos de uma turma.
package report

import (
	"fmt"

	"app-professores/internal/docx"
)

// Paper é o que se repete em cada folha.
type Paper struct {
	School string // vazio numa aula particular
	About  string // "Matemática, 7º A, 2º bimestre de 2027"
}

// Report é o parecer de um aluno.
type Report struct {
	Student string
	Numbers string // "Média: 7,7. Faltas: 2 de 30 aulas."; vazio = não os pôr
	Body    string
	Signed  string // "Marina Alves, Matemática"
}

// Word escreve os pareceres: uma folha por aluno, com cabeçalho e assinatura em
// cada uma, ou todos seguidos, assinados
// uma vez, ou onde muda quem os escreveu.
func Word(p Paper, reports []Report, onePerPage bool) ([]byte, error) {
	var d docx.Document
	for i, r := range reports {
		if i == 0 || onePerPage {
			head(&d, p, i > 0)
		}
		size := `<w:sz w:val="26"/>`
		if onePerPage {
			size = `<w:sz w:val="30"/>`
		}
		d.Para(docx.Together+`<w:spacing w:before="320" w:after="120"/>`, docx.Run(r.Student, docx.Bold+size))
		if r.Numbers != "" {
			d.Para(docx.Together+`<w:spacing w:after="120"/>`, docx.Run(r.Numbers, ""))
		}
		d.Para("", docx.Run(r.Body, ""))
		if i == len(reports)-1 || onePerPage || reports[i+1].Signed != r.Signed {
			d.Para(`<w:keepLines/><w:spacing w:before="960"/>`, docx.Run(r.Signed, ""))
		}
	}
	return d.Pack()
}

func head(d *docx.Document, p Paper, newPage bool) {
	brk := ""
	if newPage {
		brk = "<w:pageBreakBefore/>"
	}
	if p.School != "" {
		d.Para(brk, docx.Run(p.School, docx.Bold))
		brk = ""
	}
	d.Para(brk, docx.Run(p.About, ""))
}

// Numbers escreve a média (em centésimos, nil se não houver) e as faltas do período.
func Numbers(average *int, missed, given int) string {
	out := ""
	if average != nil {
		n := *average
		out = fmt.Sprintf("Média: %d,%02d. ", n/100, n%100)
		if n%10 == 0 {
			out = fmt.Sprintf("Média: %d,%d. ", n/100, n%100/10)
		}
	}
	switch {
	case given == 0:
		return trimEnd(out)
	case missed == 0:
		return out + fmt.Sprintf("Sem faltas em %s.", lessons(given))
	default:
		return out + fmt.Sprintf("Faltas: %d de %s.", missed, lessons(given))
	}
}

func trimEnd(s string) string {
	if s == "" {
		return s
	}
	return s[:len(s)-1]
}

func lessons(n int) string {
	if n == 1 {
		return "1 aula"
	}
	return fmt.Sprintf("%d aulas", n)
}
