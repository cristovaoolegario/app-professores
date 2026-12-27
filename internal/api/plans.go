package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"app-professores/internal/store"
)

const (
	maxPlanSteps = 30
	maxPlanText  = 4000 // em bytes, por campo
	maxStepTime  = 600  // minutos
)

type planStep struct {
	Title   string `json:"title"`
	Minutes int    `json:"minutes"`
	Text    string `json:"text"`
}

func listPlans(r *request) (any, error) {
	course, err := r.course()
	if err != nil {
		return nil, err
	}
	return r.q.ListPlans(r.Context(), course.ID)
}

// putPlan grava o plano de uma aula, que pode ainda não estar registada. base é
// o rev que quem envia tinha; null se não havia plano. Se já for outro, 412.
func putPlan(r *request) (any, error) {
	course, day, err := r.courseAnd("day", time.DateOnly)
	if err != nil {
		return nil, err
	}
	var in struct {
		Theme string      `json:"theme"`
		Steps []planStep  `json:"steps"`
		Bring string      `json:"bring"`
		Base  pgtype.UUID `json:"base"`
	}
	if err := r.decode(&in); err != nil {
		return nil, err
	}
	theme, err := text("theme", in.Theme)
	if err != nil {
		return nil, err
	}
	steps, err := planSteps(in.Steps)
	if err != nil {
		return nil, err
	}
	bring := strings.TrimSpace(in.Bring)
	if len(bring) > maxPlanText {
		return nil, invalid("bring: texto longo demais")
	}
	at := r.PathValue("time")
	rev, err := r.q.PutPlan(r.Context(), store.PutPlanParams{
		CourseID: course.ID, HeldOn: day, StartsAt: at, Theme: theme, Steps: steps, Bring: bring, Base: in.Base,
	})
	if errors.Is(err, pgx.ErrNoRows) { // há outro plano: ou é este, repetido, ou mudou
		rev, err = r.q.SamePlan(r.Context(), store.SamePlanParams{
			CourseID: course.ID, HeldOn: day, StartsAt: at, Theme: theme, Steps: steps, Bring: bring,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apiError{http.StatusPreconditionFailed, "o plano mudou noutro aparelho"}
		}
	}
	return map[string]any{"rev": rev}, err
}

func planSteps(in []planStep) (json.RawMessage, error) {
	if len(in) > maxPlanSteps {
		return nil, invalid("steps: passos a mais")
	}
	out := make([]planStep, len(in))
	for i, s := range in {
		title, err := text("steps.title", s.Title)
		if err != nil {
			return nil, err
		}
		if s.Minutes < 1 || s.Minutes > maxStepTime {
			return nil, invalid("steps.minutes: de 1 a 600")
		}
		if len(s.Text) > maxPlanText {
			return nil, invalid("steps.text: texto longo demais")
		}
		out[i] = planStep{title, s.Minutes, strings.TrimSpace(s.Text)}
	}
	return json.Marshal(out)
}

func deletePlan(r *request) (any, error) {
	course, day, err := r.courseAnd("day", time.DateOnly)
	if err != nil {
		return nil, err
	}
	at := r.PathValue("time")
	n, err := r.q.DeletePlan(r.Context(), store.DeletePlanParams{CourseID: course.ID, HeldOn: day, StartsAt: at})
	if err != nil || n > 0 {
		return nil, err
	}
	seen, err := r.q.PlanExists(r.Context(), store.PlanExistsParams{CourseID: course.ID, HeldOn: day, StartsAt: at})
	if err == nil && seen {
		err = errForbidden // vê o plano, mas não é o professor da matéria
	} else if err == nil {
		err = errNotFound
	}
	return nil, err
}
