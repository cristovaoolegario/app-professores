package exam

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"regexp"
	"strings"
)

// Paper é o que identifica a prova no papel.
type Paper struct {
	School string // vazio numa aula particular
	About  string // "Matemática, 7º A, 23/06/2026"
	Topic  string
}

// Medidas em vigésimos de ponto: A4 com margens de 2 cm.
const (
	pageWidth, pageHeight, margin = 11906, 16838, 1134
	textWidth                     = pageWidth - 2*margin
	indent                        = 425 // onde começa o texto de uma questão
)

const wordNS = `xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"`

const xmlHead = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"

// parts são os ficheiros que não mudam. Sem fontes nem imagens: abre igual no
// Word, no LibreOffice e no Google Docs.
var parts = []struct{ name, body string }{
	{"[Content_Types].xml", `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
		`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
		`<Default Extension="xml" ContentType="application/xml"/>` +
		`<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>` +
		`<Override PartName="/word/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"/></Types>`},
	{"_rels/.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
		`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`},
	{"word/_rels/document.xml.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
		`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/></Relationships>`},
	{"word/styles.xml", `<w:styles ` + wordNS + `><w:docDefaults><w:rPrDefault><w:rPr>` +
		`<w:rFonts w:ascii="Arial" w:hAnsi="Arial" w:eastAsia="Arial" w:cs="Arial"/><w:sz w:val="22"/><w:szCs w:val="22"/><w:lang w:val="pt-BR"/>` +
		`</w:rPr></w:rPrDefault><w:pPrDefault><w:pPr><w:spacing w:after="60" w:line="276" w:lineRule="auto"/></w:pPr></w:pPrDefault></w:docDefaults>` +
		`<w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/></w:style></w:styles>`},
}

type document struct{ bytes.Buffer }

// run escreve um texto; props são as propriedades dele.
func run(text, props string) string {
	var b bytes.Buffer
	b.WriteString("<w:r>")
	if props != "" {
		b.WriteString("<w:rPr>" + props + "</w:rPr>")
	}
	for i, line := range strings.Split(text, "\n") {
		if i > 0 {
			b.WriteString("<w:br/>")
		}
		for j, piece := range strings.Split(line, "\t") {
			if j > 0 {
				b.WriteString("<w:tab/>")
			}
			b.WriteString(`<w:t xml:space="preserve">`)
			_ = xml.EscapeText(&b, []byte(piece)) // um Buffer não falha
			b.WriteString("</w:t>")
		}
	}
	b.WriteString("</w:r>")
	return b.String()
}

// para escreve um parágrafo; props são as propriedades dele, pela ordem do esquema.
func (d *document) para(props string, runs ...string) {
	d.WriteString("<w:p>")
	if props != "" {
		d.WriteString("<w:pPr>" + props + "</w:pPr>")
	}
	d.WriteString(strings.Join(runs, "") + "</w:p>")
}

func tabs(stops ...string) string { return "<w:tabs>" + strings.Join(stops, "") + "</w:tabs>" }

func stop(kind, leader string, at int) string {
	return fmt.Sprintf(`<w:tab w:val=%q w:leader=%q w:pos="%d"/>`, kind, leader, at)
}

func indented(left, hanging int) string {
	return fmt.Sprintf(`<w:ind w:left="%d" w:hanging="%d"/>`, left, hanging)
}

const bold = "<w:b/>"

const together = "<w:keepNext/><w:keepLines/>" // na mesma página que o parágrafo a seguir

func (d *document) head(p Paper, title, mark string) {
	right := tabs(stop("right", "none", textWidth))
	if p.School == "" { // a linha de cima leva o que houver
		d.para(right, run(p.About, ""), run("\t"+mark, ""))
	} else {
		d.para(right, run(p.School, bold), run("\t"+mark, ""))
		d.para("", run(p.About, ""))
	}
	d.para(`<w:spacing w:before="240" w:after="240"/><w:jc w:val="center"/>`,
		run(title+": "+p.Topic, bold+`<w:sz w:val="30"/>`))
}

var gap = regexp.MustCompile(`_{2,}`)

func (d *document) question(n int, q Question, keep string) {
	text := q.Text
	if q.Kind == Fill {
		text = gap.ReplaceAllString(text, "____________")
	}
	d.para(keep+tabs(stop("left", "none", indent))+`<w:spacing w:before="200"/>`+indented(indent, indent),
		run(fmt.Sprintf("%d.\t", n), bold), run(text, ""), run("\u00a0("+strings.ReplaceAll(points(q.Points), " ", "\u00a0")+")", ""))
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
		keep := together
		if i == len(texts)-1 {
			keep = "<w:keepLines/>"
		}
		d.para(keep+tabs(stop("left", "none", indent+mark))+indented(indent+mark, mark), run(marks[i]+"\t"+texts[i], ""))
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
	d.para(tabs(stop("left", "underscore", 6000), stop("left", "none", 6150), stop("left", "underscore", 7300), stop("left", "none", 7450), stop("right", "underscore", textWidth)),
		run("Nome \t\tNº \t\tNota \t", ""))
	for i, q := range questions {
		keep := together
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
			keep := together
			if j == q.Lines-1 {
				keep = ""
			}
			d.para(keep+tabs(stop("right", "underscore", textWidth))+`<w:spacing w:before="140" w:after="0"/>`+fmt.Sprintf(`<w:ind w:left="%d"/>`, indent), run("\t", ""))
		}
	}
	return d.pack()
}

// columns escreve as duas colunas para ligar, a da direita fora de ordem.
func (d *document) columns(options []Option, shift int) {
	right := Shuffled(options, shift)
	const half = (textWidth - indent) / 2
	_, _ = fmt.Fprintf(d, `<w:tbl><w:tblPr><w:tblW w:w="%d" w:type="dxa"/><w:tblInd w:w="%d" w:type="dxa"/><w:tblLayout w:type="fixed"/></w:tblPr><w:tblGrid><w:gridCol w:w="%d"/><w:gridCol w:w="%d"/></w:tblGrid>`,
		2*half, indent, half, half)
	for i, o := range options {
		keep := together
		if i == len(options)-1 {
			keep = ""
		}
		d.WriteString("<w:tr><w:trPr><w:cantSplit/></w:trPr>")
		for _, cell := range []struct{ props, text string }{
			{tabs(stop("right", "none", half-900)), o.Text + "\t•"}, {"", "•  " + right[i].Pair}} {
			_, _ = fmt.Fprintf(d, `<w:tc><w:tcPr><w:tcW w:w="%d" w:type="dxa"/></w:tcPr>`, half)
			d.para(keep+cell.props, run(cell.text, ""))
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
		d.question(i+1, q, together)
		line := func(label, text string) {
			d.para("<w:keepLines/>"+fmt.Sprintf(`<w:ind w:left="%d"/>`, indent), run(label, bold), run(text, ""))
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
	return d.pack()
}

func (d *document) pack() ([]byte, error) {
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	body := fmt.Sprintf(`<w:document %s><w:body>%s<w:sectPr><w:pgSz w:w="%d" w:h="%d"/><w:pgMar w:top="%d" w:right="%[5]d" w:bottom="%[5]d" w:left="%[5]d" w:header="567" w:footer="567" w:gutter="0"/></w:sectPr></w:body></w:document>`,
		wordNS, d.String(), pageWidth, pageHeight, margin)
	for _, part := range append(parts[:len(parts):len(parts)], struct{ name, body string }{"word/document.xml", body}) {
		f, err := z.Create(part.name)
		if err != nil {
			return nil, err
		}
		if _, err := f.Write([]byte(xmlHead + part.body)); err != nil {
			return nil, err
		}
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
