// Package docx escreve documentos simples do Word, só com a biblioteca padrão.
package docx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"strings"
)

// Medidas em vigésimos de ponto: A4 com margens de 2 cm.
const (
	pageWidth, pageHeight, margin = 11906, 16838, 1134
	// TextWidth é a largura do texto.
	TextWidth = pageWidth - 2*margin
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

// Document é o corpo do documento, em XML.
type Document struct{ bytes.Buffer }

// Run escreve um texto; props são as propriedades dele.
func Run(text, props string) string {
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

// Para escreve um parágrafo; props são as propriedades dele, pela ordem do esquema.
func (d *Document) Para(props string, runs ...string) {
	d.WriteString("<w:p>")
	if props != "" {
		d.WriteString("<w:pPr>" + props + "</w:pPr>")
	}
	d.WriteString(strings.Join(runs, "") + "</w:p>")
}

// Tabs põe as paragens de um parágrafo, feitas com Stop.
func Tabs(stops ...string) string { return "<w:tabs>" + strings.Join(stops, "") + "</w:tabs>" }

// Stop é uma paragem: kind é left ou right, leader é none ou underscore.
func Stop(kind, leader string, at int) string {
	return fmt.Sprintf(`<w:tab w:val=%q w:leader=%q w:pos="%d"/>`, kind, leader, at)
}

// Indented recolhe o texto; hanging é o que a primeira linha anda para trás.
func Indented(left, hanging int) string {
	return fmt.Sprintf(`<w:ind w:left="%d" w:hanging="%d"/>`, left, hanging)
}

// Bold é negrito, nas propriedades de Run.
const Bold = "<w:b/>"

// Together deixa um parágrafo na mesma página que o parágrafo a seguir.
const Together = "<w:keepNext/><w:keepLines/>"

// Pack devolve o ficheiro .docx.
func (d *Document) Pack() ([]byte, error) {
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
