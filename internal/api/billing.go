package api

import (
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"app-professores/internal/store"
)

// getBilling devolve os meses com aulas dadas ou pagos, os valores por aula e como se recebe.
func getBilling(r *request) (any, error) {
	months, err := r.q.ListBilling(r.Context())
	if err != nil {
		return nil, err
	}
	prices, err := r.q.ListPrices(r.Context())
	if err != nil {
		return nil, err
	}
	settings, err := r.q.GetBillingSettings(r.Context())
	if err != nil {
		return nil, err
	}
	return map[string]any{"months": months, "prices": prices, "settings": settings}, nil
}

// putBillingSettings guarda a chave Pix e o dia do vencimento. O formato da
// chave é o banco que o confere.
func putBillingSettings(r *request) (any, error) {
	var in store.SetBillingSettingsParams
	if err := r.decode(&in); err != nil {
		return nil, err
	}
	var err error
	if in.PixName, err = text("pix_name", in.PixName); err != nil {
		return nil, err
	}
	if in.PixCity, err = text("pix_city", in.PixCity); err != nil {
		return nil, err
	}
	return r.q.SetBillingSettings(r.Context(), in)
}

// pathDate lê uma data do caminho, no formato layout.
func (r *request) pathDate(name, layout string) (pgtype.Date, error) {
	t, err := time.Parse(layout, r.PathValue(name))
	if err != nil {
		return pgtype.Date{}, invalid(name + ": data inválida")
	}
	return pgtype.Date{Time: t, Valid: true}, nil
}

func (r *request) courseAnd(name, layout string) (course store.GetCourseRow, date pgtype.Date, err error) {
	if course, err = r.course(); err == nil {
		date, err = r.pathDate(name, layout)
	}
	return course, date, err
}

// putPrice põe o valor por aula a partir de um dia, até ao valor seguinte.
func putPrice(r *request) (any, error) {
	course, from, err := r.courseAnd("from", time.DateOnly)
	if err != nil {
		return nil, err
	}
	var in struct {
		Cents *int32 `json:"cents"`
	}
	if err := r.decode(&in); err != nil {
		return nil, err
	}
	if in.Cents == nil {
		return nil, invalid("cents: obrigatório")
	}
	return r.q.SetPrice(r.Context(), store.SetPriceParams{CourseID: course.ID, ValidFrom: from, Cents: *in.Cents})
}

func deletePrice(r *request) (any, error) {
	course, from, err := r.courseAnd("from", time.DateOnly)
	if err != nil {
		return nil, err
	}
	n, err := r.q.DeletePrice(r.Context(), store.DeletePriceParams{CourseID: course.ID, ValidFrom: from})
	if err == nil && n == 0 {
		err = errNotFound
	}
	return nil, err
}

// putPayment marca um mês como pago por inteiro. cents é o total que a pessoa
// viu: se entretanto mudou, recusa, para não dar por pago o que não se mostrou.
func putPayment(r *request) (any, error) {
	course, month, err := r.courseAnd("month", "2006-01")
	if err != nil {
		return nil, err
	}
	var in struct {
		Cents  int32       `json:"cents"`
		PaidOn pgtype.Date `json:"paid_on"`
	}
	if err := r.decode(&in); err != nil {
		return nil, err
	}
	total, err := r.q.MonthTotal(r.Context(), store.MonthTotalParams{CourseID: course.ID, Month: month})
	if err != nil {
		return nil, err // sem aulas nesse mês: 404
	}
	if total != in.Cents {
		return nil, apiError{http.StatusConflict, "o total deste mês mudou"}
	}
	return r.q.SetPayment(r.Context(), store.SetPaymentParams{CourseID: course.ID, Month: month, Cents: total, PaidOn: in.PaidOn})
}

func deletePayment(r *request) (any, error) {
	course, month, err := r.courseAnd("month", "2006-01")
	if err != nil {
		return nil, err
	}
	n, err := r.q.DeletePayment(r.Context(), store.DeletePaymentParams{CourseID: course.ID, Month: month})
	if err == nil && n == 0 {
		err = errNotFound
	}
	return nil, err
}
