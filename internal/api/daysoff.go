package api

import (
	"github.com/jackc/pgx/v5/pgtype"

	"app-professores/internal/store"
)

const maxDaysOffPerList = 50

type dayOffInput struct {
	Name     string      `json:"name"`
	StartsOn pgtype.Date `json:"starts_on"`
	EndsOn   pgtype.Date `json:"ends_on"` // omitido: um dia só
}

func (in *dayOffInput) check() (err error) {
	if !in.EndsOn.Valid {
		in.EndsOn = in.StartsOn
	}
	in.Name, err = text("name", in.Name)
	return err
}

func listDaysOff(r *request) (any, error) { return r.q.ListDaysOff(r.Context()) }

// createDaysOff recebe uma lista: os feriados do ano entram todos ou nenhum.
func createDaysOff(r *request) (any, error) {
	var in []dayOffInput
	if err := r.decode(&in); err != nil {
		return nil, err
	}
	if err := r.manager(); err != nil {
		return nil, err
	}
	if len(in) == 0 || len(in) > maxDaysOffPerList {
		return nil, invalid("de 1 a 50 dias ou períodos por lista")
	}
	out := make([]store.CreateDayOffRow, 0, len(in))
	for _, d := range in {
		if err := d.check(); err != nil {
			return nil, err
		}
		day, err := r.q.CreateDayOff(r.Context(), store.CreateDayOffParams{Name: d.Name, StartsOn: d.StartsOn, EndsOn: d.EndsOn})
		if err != nil {
			return nil, err
		}
		out = append(out, day)
	}
	return created{out}, nil
}

func putDayOff(r *request) (any, error) {
	id, err := r.id("id")
	if err != nil {
		return nil, err
	}
	var in dayOffInput
	if err := r.decode(&in); err != nil {
		return nil, err
	}
	if err := r.manager(); err != nil {
		return nil, err
	}
	if err := in.check(); err != nil {
		return nil, err
	}
	return r.q.UpdateDayOff(r.Context(), store.UpdateDayOffParams{ID: id, Name: in.Name, StartsOn: in.StartsOn, EndsOn: in.EndsOn})
}

func deleteDayOff(r *request) (any, error) {
	if err := r.manager(); err != nil {
		return nil, err
	}
	return r.remove(r.q.DeleteDayOff)
}
