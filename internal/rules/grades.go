// Package rules calcula médias e faltas. Não acede ao banco.
//
// Notas são inteiros em centésimos (750 = 7,5). Os cálculos usam frações
// exatas e arredondam uma só vez, no fim, para uma casa decimal (meio para
// cima). A aprovação compara o valor arredondado, o mesmo que o professor vê.
package rules

import "math/big"

// Scale é a nota máxima da escala (10,0).
const Scale = 1000

// Recovery diz como a recuperação altera a média do período.
type Recovery string

const (
	ReplaceIfHigher Recovery = "replace_if_higher"
	MeanWithTerm    Recovery = "mean_with_term" // nunca baixa a média
)

// Assessment é uma avaliação de um aluno. Value nil = ainda por lançar.
type Assessment struct {
	Weight int
	Max    int
	Value  *int
}

// Term é o resultado de um bimestre ou trimestre.
type Term struct {
	Average int  // centésimos, múltiplo de 10
	Graded  bool // false = nenhuma nota lançada; Average não vale
	Pending int  // avaliações por lançar (ficam fora da média)
}

// TermAverage devolve a média ponderada do período. recovery é a nota da
// recuperação na escala 0–1000, ou nil.
func TermAverage(items []Assessment, recovery *int, rule Recovery) Term {
	var t Term
	sum, weights := new(big.Rat), int64(0)
	for _, a := range items {
		if a.Value == nil {
			t.Pending++
			continue
		}
		if a.Weight <= 0 || a.Max <= 0 {
			continue
		}
		n := big.NewRat(int64(*a.Value)*Scale, int64(a.Max))
		sum.Add(sum, n.Mul(n, big.NewRat(int64(a.Weight), 1)))
		weights += int64(a.Weight)
	}
	if weights == 0 {
		return t
	}
	avg := sum.Quo(sum, big.NewRat(weights, 1))
	if recovery != nil {
		rec := big.NewRat(int64(*recovery), 1)
		if rule == MeanWithTerm {
			rec.Add(rec, avg).Quo(rec, big.NewRat(2, 1))
		}
		if rec.Cmp(avg) > 0 {
			avg = rec
		}
	}
	t.Average, t.Graded = roundTenth(avg), true
	return t
}

// YearAverage é a média simples dos períodos fechados.
func YearAverage(closed []int) (avg int, ok bool) {
	if len(closed) == 0 {
		return 0, false
	}
	var sum int64
	for _, v := range closed {
		sum += int64(v)
	}
	return roundTenth(big.NewRat(sum, int64(len(closed)))), true
}

// Outlook é a situação do aluno para fechar o ano.
type Outlook struct {
	Remaining int  // períodos que faltam
	Needed    int  // média necessária em cada um; 0 = já garantido
	Reachable bool // false = nem com nota máxima
	Passed    bool // só vale quando Remaining == 0
}

// Project calcula quanto o aluno precisa por período restante.
func Project(closed []int, totalTerms, passMark int) Outlook {
	o := Outlook{Remaining: max(totalTerms-len(closed), 0), Reachable: true}
	if o.Remaining == 0 {
		avg, ok := YearAverage(closed)
		o.Passed = ok && avg >= passMark
		o.Reachable = o.Passed
		return o
	}
	missing := passMark * totalTerms
	for _, v := range closed {
		missing -= v
	}
	if missing <= 0 {
		return o
	}
	// Arredonda para cima ao décimo: prometer menos do que o preciso é pior.
	step := o.Remaining * 10
	o.Needed = (missing + step - 1) / step * 10
	o.Reachable = o.Needed <= Scale
	return o
}

// roundTenth arredonda centésimos não negativos ao décimo, meio para cima.
func roundTenth(r *big.Rat) int {
	q := new(big.Rat).Quo(r, big.NewRat(10, 1))
	q.Add(q, big.NewRat(1, 2))
	return int(new(big.Int).Quo(q.Num(), q.Denom()).Int64()) * 10
}
