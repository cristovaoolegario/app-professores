package api

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5/pgconn"

	"app-professores/internal/store"
)

// file é uma resposta para descarregar.
type file struct {
	name, contentType string
	data              []byte
}

// exportMe junta num zip o que é da pessoa: o espaço das particulares, as
// escolas próprias e as escolas que ela administra. O diário de uma escola em
// que só dá aulas é da escola, mas as anotações que lá fez são dela.
func exportMe(r *request) (any, error) {
	ctx := r.Context()
	me, err := r.q.Me(ctx)
	if err != nil {
		return nil, err
	}
	workspaces, err := r.q.MyWorkspaces(ctx)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	out := zip.NewWriter(&buf)
	if err := addCSV(out, "conta.csv", []string{"Nome", "E-mail"}, [][]string{{me.Name, me.Email}}); err != nil {
		return nil, err
	}
	used := map[string]bool{}
	for _, w := range workspaces {
		if err := r.q.SetContext(ctx, store.SetContextParams{UserID: r.user.String(), WorkspaceID: w.ID.String()}); err != nil {
			return nil, err
		}
		dir := folder(w, used)
		if w.Role == store.MemberRoleAdmin {
			if err := r.exportWorkspace(out, dir); err != nil {
				return nil, err
			}
		}
		notes, err := r.q.ExportNotes(ctx)
		if err != nil {
			return nil, err
		}
		if len(notes) == 0 {
			continue
		}
		if err := addCSV(out, dir+"/anotacoes.csv", []string{"Turma", "Aluno", "Dia", "Tipo", "Anotação"}, notes); err != nil {
			return nil, err
		}
	}
	if err := out.Close(); err != nil {
		return nil, err
	}
	return file{"meus-dados.zip", "application/zip", buf.Bytes()}, nil
}

func (r *request) exportWorkspace(out *zip.Writer, dir string) error {
	ctx := r.Context()
	ws, err := r.q.GetWorkspace(ctx)
	if err != nil {
		return err
	}
	recovery := "Fica a maior das duas notas"
	if ws.Recovery == store.RecoveryRuleMeanWithTerm {
		recovery = "Média com a nota do período"
	}
	justified := "Não"
	if ws.JustifiedCounts {
		justified = "Sim"
	}
	rules := [][]string{
		{"Média para passar", strings.Replace(fmt.Sprintf("%.2f", float64(ws.PassMark)/100), ".", ",", 1)},
		{"Recuperação", recovery},
		{"Limite de faltas (%)", fmt.Sprint(ws.AbsenceLimitPercent)},
		{"Avisar a partir de (% do limite)", fmt.Sprint(ws.AbsenceWarnPercent)},
		{"Falta justificada conta", justified},
	}
	if err := addCSV(out, dir+"/regras.csv", []string{"Regra", "Valor"}, rules); err != nil {
		return err
	}
	for _, f := range []struct {
		name, header string
		query        func(context.Context) ([][]string, error)
	}{
		{"alunos", "Turma;Ano;Escola;Número;Aluno;Entrou;Saiu;Turma arquivada", r.q.ExportStudents},
		{"aulas", "Turma;Ano;Matéria;Dia;Hora;Horas-aula;Assunto;Conteúdo dado;Situação;Motivo", r.q.ExportLessons},
		{"planos", "Turma;Ano;Matéria;Dia;Hora;Tema;Roteiro;Levar", r.q.ExportPlans},
		{"provas", "Turma;Ano;Matéria;Dia;Prova;Vale;Questão;Tipo;Pontos;Enunciado;Respostas;Resolução", r.q.ExportExams},
		{"pareceres", "Turma;Ano;Matéria;Período;Aluno;Estado;Parecer", r.q.ExportReports},
		{"faltas", "Turma;Ano;Matéria;Dia;Hora;Aluno;Falta;Horas-aula", r.q.ExportAbsences},
		{"notas", "Turma;Ano;Matéria;Período;Avaliação;Tipo;Dia;Peso;Nota máxima;Aluno;Nota", r.q.ExportScores},
		{"horario", "Turma;Ano;Matéria;Dia da semana;Começa;Acaba;Vale desde;Até", r.q.ExportTimetable},
		{"calendario", "O quê;Começa;Acaba", r.q.ExportCalendar},
		{"equipe", "Nome;E-mail;Papel;Saiu", r.q.ExportMembers},
		{"cobranca", "Turma;Matéria;Mês;Aulas;Total;Pago;Pago em", r.q.ExportBilling},
		{"valores", "Turma;Matéria;Desde;Valor por aula", r.q.ExportPrices},
		{"recebimento", "Tipo de chave;Chave Pix;Nome de quem recebe;Cidade;Dia do vencimento", r.q.ExportBillingSettings},
	} {
		if f.name == "equipe" && ws.Kind != store.WorkspaceKindSchool {
			continue
		}
		if slices.Contains([]string{"cobranca", "valores", "recebimento"}, f.name) && ws.Kind != store.WorkspaceKindPersonal {
			continue
		}
		rows, err := f.query(ctx)
		if err != nil {
			return err
		}
		if err := addCSV(out, dir+"/"+f.name+".csv", strings.Split(f.header, ";"), rows); err != nil {
			return err
		}
	}
	return nil
}

// addCSV escreve como o Excel em português espera: UTF-8 com BOM e ponto e vírgula.
func addCSV(out *zip.Writer, name string, header []string, rows [][]string) error {
	f, err := out.Create(name)
	if err != nil {
		return err
	}
	if _, err := f.Write([]byte("\ufeff")); err != nil {
		return err
	}
	w := csv.NewWriter(f)
	w.Comma, w.UseCRLF = ';', true
	if err := w.Write(header); err != nil {
		return err
	}
	for _, row := range rows {
		safe := make([]string, len(row))
		for i, cell := range row {
			safe[i] = plainCell(cell)
		}
		if err := w.Write(safe); err != nil {
			return err
		}
	}
	w.Flush()
	return w.Error()
}

// plainCell impede que o Excel execute como fórmula um texto escrito por alguém.
func plainCell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

// folder dá um nome de pasta que serve em qualquer sistema, sem repetir.
func folder(w store.MyWorkspacesRow, used map[string]bool) string {
	name := "Aulas particulares"
	if w.Kind != store.WorkspaceKindPersonal {
		name = strings.TrimSpace(strings.Map(func(c rune) rune {
			if unicode.IsLetter(c) || unicode.IsDigit(c) || c == ' ' || c == '-' {
				return c
			}
			return '-'
		}, w.Name))
	}
	unique := name
	for n := 2; used[strings.ToLower(unique)]; n++ {
		unique = fmt.Sprintf("%s %d", name, n)
	}
	used[strings.ToLower(unique)] = true
	return unique
}

// deleteMe apaga a conta. Escrever o e-mail evita apagá-la sem querer.
func deleteMe(r *request) (any, error) {
	var in struct {
		Email string `json:"email"`
	}
	if err := r.decode(&in); err != nil {
		return nil, err
	}
	deleted, err := r.q.DeleteAccount(r.Context(), in.Email)
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "55000" {
		return nil, apiError{http.StatusConflict, "é o único admin de uma escola"}
	}
	if err == nil && !deleted {
		err = invalid("email: não é o desta conta")
	}
	return nil, err
}
