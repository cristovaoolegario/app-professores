package exam

import (
	"fmt"
	"regexp"
	"strings"

	"app-professores/internal/docx"
)

// Paper é o que identifica a prova no papel.
type Paper struct {
	School string // vazio numa aula particular
	About  string // "Matemática, 7º A, 23/06/2026"
	Topic  string
}

const indent = 425 // onde começa o texto de uma questão

type document struct{ docx.Document }

func (d *document) head(p Paper, title, mark string) {
	right := docx.Tabs(docx.Stop("right", "none", docx.TextWidth))
	if p.School == "" { // a linha de cima leva o que houver
		d.Para(right, docx.Run(p.About, ""), docx.Run("\t"+mark, ""))
	} else {
		d.Para(right, docx.Run(p.School, docx.Bold), docx.Run("\t"+mark, ""))
		d.Para("", docx.Run(p.About, ""))
	}
	d.Para(`<w:spacing w:before="240" w:after="240"/><w:jc w:val="center"/>`,
		docx.Run(title+": "+p.Topic, docx.Bold+`<w:sz w:val="30"/>`))
}

var gap = regexp.MustCompile(`_{2,}`)

func (d *document) question(n int, q Question, keep string) {
	text := q.Text
	if q.Kind == Fill {
		text = gap.ReplaceAllString(text, "____________")
	}
	d.Para(keep+docx.Tabs(docx.Stop("left", "none", indent))+`<w:spacing w:before="200"/>`+docx.Indented(indent, indent),
		docx.Run(fmt.Sprintf("%d.\t", n), docx.Bold), docx.Run(text, ""), docx.Run("\u00a0("+strings.ReplaceAll(points(q.Points), " ", "\u00a0")+")", ""))
}

// points escreve "1,5 ponto" ou "2 pontos".
func points(value int) string {
	n := strings.Replace(strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", float64(value)/100), "0"), "."), ".", ",", 1)
	if value < 200 {
		return n + " ponto"
	}
	return n + " pontos"
}

// rows escreve as linhas de uma questão, com o texto recolhido depois da marca.
func (d *document) rows(marks, texts []string) {
	const mark = 480
	for i := range texts {
		keep := docx.Together
		if i == len(texts)-1 {
			keep = "<w:keepLines/>"
		}
		d.Para(keep+docx.Tabs(docx.Stop("left", "none", indent+mark))+docx.Indented(indent+mark, mark), docx.Run(marks[i]+"\t"+texts[i], ""))
	}
}

// Student escreve a prova para distribuir. version é "A" ou "B".
func Student(p Paper, questions []Question, version string) ([]byte, error) {
	shift := 1 // quanto a coluna da direita anda, em Match
	if version == "B" {
		questions, _ = B(questions)
		shift = 2
	}
	var d document
	d.head(p, "Prova", "Versão "+version)
	d.Para(docx.Tabs(docx.Stop("left", "underscore", 6000), docx.Stop("left", "none", 6150), docx.Stop("left", "underscore", 7300), docx.Stop("left", "none", 7450), docx.Stop("right", "underscore", docx.TextWidth)),
		docx.Run("Nome \t\tNº \t\tNota \t", ""))
	for i, q := range questions {
		keep := docx.Together
		if len(q.Options) == 0 && q.Kind != Open {
			keep = "<w:keepLines/>"
		}
		d.question(i+1, q, keep)
		var marks, texts []string
		for j, o := range q.Options {
			switch q.Kind {
			case Choice:
				marks, texts = append(marks, "("+letter(j)+")"), append(texts, o.Text)
			case TF:
				marks, texts = append(marks, "(\u00a0\u00a0\u00a0)"), append(texts, o.Text)
			}
		}
		d.rows(marks, texts)
		if q.Kind == Match && len(q.Options) > 0 {
			d.columns(q.Options, shift)
		}
		for j := range q.Lines {
			keep := docx.Together
			if j == q.Lines-1 {
				keep = ""
			}
			d.Para(keep+docx.Tabs(docx.Stop("right", "underscore", docx.TextWidth))+`<w:spacing w:before="140" w:after="0"/>`+fmt.Sprintf(`<w:ind w:left="%d"/>`, indent), docx.Run("\t", ""))
		}
	}
	return d.Pack()
}

// columns escreve as duas colunas para ligar, a da direita fora de ordem.
func (d *document) columns(options []Option, shift int) {
	right := Shuffled(options, shift)
	const half = (docx.TextWidth - indent) / 2
	_, _ = fmt.Fprintf(d, `<w:tbl><w:tblPr><w:tblW w:w="%d" w:type="dxa"/><w:tblInd w:w="%d" w:type="dxa"/><w:tblLayout w:type="fixed"/></w:tblPr><w:tblGrid><w:gridCol w:w="%d"/><w:gridCol w:w="%d"/></w:tblGrid>`,
		2*half, indent, half, half)
	for i, o := range options {
		keep := docx.Together
		if i == len(options)-1 {
			keep = ""
		}
		d.WriteString("<w:tr><w:trPr><w:cantSplit/></w:trPr>")
		for _, cell := range []struct{ props, text string }{
			{docx.Tabs(docx.Stop("right", "none", half-900)), o.Text + "\t•"}, {"", "•  " + right[i].Pair}} {
			_, _ = fmt.Fprintf(d, `<w:tc><w:tcPr><w:tcW w:w="%d" w:type="dxa"/></w:tcPr>`, half)
			d.Para(keep+cell.props, docx.Run(cell.text, ""))
			d.WriteString("</w:tc>")
		}
		d.WriteString("</w:tr>")
	}
	d.WriteString("</w:tbl>")
}

// Shuffled troca a ordem da coluna da direita, sempre da mesma maneira. Com dois
// pares só há uma troca possível.
func Shuffled(options []Option, shift int) []Option {
	if len(options) < 3 {
		shift = 1
	}
	return turn(options, shift)
}

// Key escreve o gabarito das duas versões, só para o professor.
func Key(p Paper, questions []Question) ([]byte, error) {
	b, from := B(questions)
	place := map[int]int{} // da questão na versão A para o lugar na B
	for i, a := range from {
		place[a] = i
	}
	var d document
	d.head(p, "Gabarito", "Só para o professor")
	for i, q := range questions {
		d.question(i+1, q, docx.Together)
		line := func(label, text string) {
			d.Para("<w:keepLines/>"+fmt.Sprintf(`<w:ind w:left="%d"/>`, indent), docx.Run(label, docx.Bold), docx.Run(text, ""))
		}
		line("Resposta: ", q.answer())
		inB := fmt.Sprintf("Na versão B é a questão %d", place[i]+1)
		if q.Kind == Choice || q.Kind == TF {
			inB += ", resposta " + b[place[i]].answer()
		}
		line("", inB)
		if q.Solution != "" {
			line("Resolução: ", q.Solution)
		}
		for j, o := range q.Options {
			if q.Kind == Choice && !o.Right && o.Mistake != "" {
				line("Marcou "+letter(j)+": ", o.Mistake)
			}
		}
	}
	return d.Pack()
}
