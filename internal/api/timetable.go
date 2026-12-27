package api

import (
	"cmp"
	"encoding/json"
	"slices"

	"github.com/jackc/pgx/v5/pgtype"

	"app-professores/internal/store"
)

type slotInput struct {
	Weekday    int32       `json:"weekday"` // ISO: 1 = segunda
	StartsAt   string      `json:"starts_at"`
	EndsAt     string      `json:"ends_at"`
	ValidFrom  pgtype.Date `json:"valid_from"`  // omitido: hoje ao criar, igual ao editar
	ValidUntil pgtype.Date `json:"valid_until"` // omitido: sem fim
}

func listSlots(r *request) (any, error) { return r.q.ListSlots(r.Context()) }

func createSlot(r *request) (any, error) {
	course, err := r.course()
	if err != nil {
		return nil, err
	}
	var in slotInput
	if err := r.decode(&in); err != nil {
		return nil, err
	}
	slot, err := r.q.CreateSlot(r.Context(), store.CreateSlotParams{
		CourseID: course.ID, Weekday: in.Weekday, StartsAt: in.StartsAt, EndsAt: in.EndsAt,
		ValidFrom: in.ValidFrom, ValidUntil: in.ValidUntil,
	})
	return created{slot}, err
}

// putSlot corrige um horário, também nas semanas passadas. Se ele mudou a
// partir de um dia, o certo é pôr fim a este (valid_until) e criar outro.
func putSlot(r *request) (any, error) {
	id, err := r.id("id")
	if err != nil {
		return nil, err
	}
	var in slotInput
	if err := r.decode(&in); err != nil {
		return nil, err
	}
	return r.q.UpdateSlot(r.Context(), store.UpdateSlotParams{
		ID: id, Weekday: in.Weekday, StartsAt: in.StartsAt, EndsAt: in.EndsAt,
		ValidFrom: in.ValidFrom, ValidUntil: in.ValidUntil,
	})
}

// weekItem é uma aula da semana. Sem lesson_id ainda não foi registada; sem
// slot_id (e sem ends_at) foi marcada fora do horário.
type weekItem struct {
	Day               pgtype.Date        `json:"day"`
	StartsAt          string             `json:"starts_at"`
	EndsAt            *string            `json:"ends_at"`
	Periods           *int32             `json:"periods"` // só nas aulas fora do horário
	SlotID            pgtype.UUID        `json:"slot_id"`
	LessonID          pgtype.UUID        `json:"lesson_id"`
	CourseID          pgtype.UUID        `json:"course_id"`
	Subject           string             `json:"subject"`
	Color             string             `json:"color"`
	TeacherID         pgtype.UUID        `json:"teacher_id"`
	ClassID           pgtype.UUID        `json:"class_id"`
	ClassName         string             `json:"class_name"`
	SchoolName        *string            `json:"school_name"`
	Topic             *string            `json:"topic"`
	AttendanceTakenAt pgtype.Timestamptz `json:"attendance_taken_at"`
	CancelledAt       pgtype.Timestamptz `json:"cancelled_at"`
	CancelReason      *string            `json:"cancel_reason"`
	// O nome do feriado ou período sem aula. Só numa aula do horário ainda não
	// registada: o que alguém marcou ou deu nesse dia vale mais.
	DayOff *string `json:"day_off"`
	// O plano de aula, só para quem dá a matéria.
	Plan json.RawMessage `json:"plan"`
}

// getWeek junta o horário e as aulas registadas, de segunda a domingo.
func getWeek(r *request) (any, error) {
	ctx := r.Context()
	date, err := r.date()
	if err != nil {
		return nil, err
	}
	monday, err := r.q.WeekStart(ctx, date)
	if err != nil {
		return nil, err
	}
	slots, err := r.q.WeekSlots(ctx, monday)
	if err != nil {
		return nil, err
	}
	daysOff, err := r.q.WeekDaysOff(ctx, monday)
	if err != nil {
		return nil, err
	}
	items := make([]weekItem, 0, len(slots))
	scheduled := []pgtype.UUID{} // nunca nil: any(null) excluía todas as aulas
	for _, s := range slots {
		var off *string
		if s.LessonID.Valid {
			scheduled = append(scheduled, s.LessonID)
		} else {
			off = dayOff(daysOff, s.Day)
		}
		items = append(items, weekItem{
			Day: s.Day, StartsAt: s.StartsAt, EndsAt: &s.EndsAt, SlotID: s.SlotID, LessonID: s.LessonID,
			CourseID: s.CourseID, Subject: s.Subject, Color: s.Color, TeacherID: s.TeacherID,
			ClassID: s.ClassID, ClassName: s.ClassName, SchoolName: s.SchoolName,
			Topic: s.Topic, AttendanceTakenAt: s.AttendanceTakenAt,
			CancelledAt: s.CancelledAt, CancelReason: s.CancelReason, DayOff: off, Plan: s.Plan,
		})
	}
	extras, err := r.q.WeekExtraLessons(ctx, store.WeekExtraLessonsParams{Monday: monday, Scheduled: scheduled})
	if err != nil {
		return nil, err
	}
	for _, l := range extras {
		items = append(items, weekItem{
			Day: l.HeldOn, StartsAt: l.StartsAt, Periods: &l.Periods, LessonID: l.LessonID,
			CourseID: l.CourseID, Subject: l.Subject, Color: l.Color, TeacherID: l.TeacherID,
			ClassID: l.ClassID, ClassName: l.ClassName, SchoolName: l.SchoolName,
			Topic: l.Topic, AttendanceTakenAt: l.AttendanceTakenAt,
			CancelledAt: l.CancelledAt, CancelReason: l.CancelReason, Plan: l.Plan,
		})
	}
	slices.SortFunc(items, func(a, b weekItem) int {
		return cmp.Or(a.Day.Time.Compare(b.Day.Time), cmp.Compare(a.StartsAt, b.StartsAt),
			cmp.Compare(a.ClassName, b.ClassName), cmp.Compare(a.Subject, b.Subject))
	})
	plans, err := r.q.MakesPlans(ctx)
	if err != nil {
		return nil, err
	}
	return map[string]any{"monday": monday, "items": items, "makes_plans": plans}, nil
}

func dayOff(days []store.WeekDaysOffRow, day pgtype.Date) *string {
	for _, d := range days {
		if !day.Time.Before(d.StartsOn.Time) && !day.Time.After(d.EndsOn.Time) {
			return &d.Name
		}
	}
	return nil
}
