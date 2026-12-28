// Package exam tem as questões de uma prova, a versão B dela e os documentos do
// Word. A tela (prova.js) mostra o mesmo antes de se baixar: o que mudar aqui na
// ordem ou nas respostas muda também lá.
package exam

import (
	"errors"
	"regexp"
	"slices"
	"strings"
)

// Kind é o tipo de uma questão.
type Kind string

// Os cinco tipos.
const (
	Choice Kind = "choice" // o aluno marca uma letra
	Open   Kind = "open"   // escreve nas linhas
	TF     Kind = "tf"     // V ou F em cada frase
	Fill   Kind = "fill"   // completa a frase
	Match  Kind = "match"  // liga duas colunas
)

// Limites de uma prova.
const (
	maxQuestions = 60
	maxPoints    = 1_000_000 // centésimos, como nas notas
	maxText      = 4000      // bytes, por campo
	maxOption    = 1000
	maxLines     = 20
)

var maxOptions = map[Kind]int{Choice: 5, TF: 8, Match: 8, Open: 0, Fill: 0}

// Option é uma alternativa, uma frase ou um par, conforme o tipo.
type Option struct {
	Text    string `json:"text"`
	Pair    string `json:"pair,omitempty"`    // a outra metade, em Match
	Right   bool   `json:"right,omitempty"`   // a certa, em Choice; verdadeira, em TF
	Mistake string `json:"mistake,omitempty"` // o que errou quem a marcou, em Choice
}

// Question é uma questão. Pode estar por acabar: a prova escreve-se aos poucos.
type Question struct {
	Kind     Kind     `json:"kind"`
	Points   int      `json:"points"` // centésimos
	Text     string   `json:"text"`
	Options  []Option `json:"options"`
	Answer   string   `json:"answer"` // em Open e Fill
	Lines    int      `json:"lines"`  // em Open
	Solution string   `json:"solution"`
}

var (
	errQuestions = errors.New("questions: até 60")
	errKind      = errors.New("questions.kind: tipo desconhecido")
	errPoints    = errors.New("questions.points: um número acima de zero")
	errLines     = errors.New("questions.lines: de 1 a 20")
	errOptions   = errors.New("questions.options: demais para este tipo")
	errRight     = errors.New("questions.options.right: uma só alternativa certa")
	errText      = errors.New("questions: texto longo demais")
)

// Clean apara e valida as questões, e tira de cada uma o que não é do tipo dela.
func Clean(in []Question) ([]Question, error) {
	if len(in) > maxQuestions {
		return nil, errQuestions
	}
	out := make([]Question, len(in))
	for i, q := range in {
		most, known := maxOptions[q.Kind]
		switch {
		case !known:
			return nil, errKind
		case q.Points < 1 || q.Points > maxPoints:
			return nil, errPoints
		case q.Kind == Open && (q.Lines < 1 || q.Lines > maxLines):
			return nil, errLines
		case len(q.Options) > most:
			return nil, errOptions
		}
		c := Question{Kind: q.Kind, Points: q.Points, Text: strings.TrimSpace(q.Text), Solution: strings.TrimSpace(q.Solution), Options: []Option{}}
		if q.Kind == Open || q.Kind == Fill {
			c.Answer = strings.TrimSpace(q.Answer)
		}
		if q.Kind == Open {
			c.Lines = q.Lines
		}
		if max(len(c.Text), len(c.Solution), len(c.Answer)) > maxText {
			return nil, errText
		}
		right := 0
		for _, o := range q.Options {
			clean := Option{Text: strings.TrimSpace(o.Text)}
			switch q.Kind {
			case Match:
				clean.Pair = strings.TrimSpace(o.Pair)
			case Choice:
				clean.Right, clean.Mistake = o.Right, strings.TrimSpace(o.Mistake)
			default:
				clean.Right = o.Right
			}
			if max(len(clean.Text), len(clean.Pair), len(clean.Mistake)) > maxOption {
				return nil, errText
			}
			if clean.Right {
				right++
			}
			c.Options = append(c.Options, clean)
		}
		if q.Kind == Choice && len(q.Options) > 0 && right != 1 {
			return nil, errRight
		}
		out[i] = c
	}
	return out, nil
}

// turn passa os primeiros para o fim.
func turn[T any](list []T, by int) []T {
	if len(list) == 0 {
		return nil
	}
	by %= len(list)
	return slices.Concat(list[by:], list[:by])
}

// positional apanha alternativas que falam das outras: "todas as anteriores", "A e B".
// Nessas questões, a versão B não muda a ordem.
var positional = regexp.MustCompile(`(?i)anterior|acima|abaixo|alternativa|\b[a-e] e [a-e]\b`)

// B devolve as mesmas questões por outra ordem, sempre a mesma, com as
// alternativas também trocadas. from diz de que questão da versão A vem cada uma.
func B(questions []Question) (out []Question, from []int) {
	for i := range questions {
		from = append(from, i)
	}
	from = turn(from, len(questions)/2)
	for _, i := range from {
		q := questions[i]
		fixed := slices.ContainsFunc(q.Options, func(o Option) bool { return positional.MatchString(o.Text) })
		if (q.Kind == Choice || q.Kind == TF) && !fixed {
			q.Options = turn(q.Options, 1)
		}
		out = append(out, q)
	}
	return out, from
}

func letter(i int) string { return "ABCDEFGH"[i : i+1] }

// answer é a resposta certa, como sai no gabarito.
func (q Question) answer() string {
	var parts []string
	for i, o := range q.Options {
		switch {
		case q.Kind == Match:
			parts = append(parts, o.Text+" com "+o.Pair)
		case q.Kind == TF && o.Right:
			parts = append(parts, "V")
		case q.Kind == TF:
			parts = append(parts, "F")
		case o.Right:
			parts = append(parts, letter(i))
		}
	}
	switch q.Kind {
	case Match:
		return strings.Join(parts, "; ")
	case Open, Fill:
		return q.Answer
	default:
		return strings.Join(parts, ", ")
	}
}
