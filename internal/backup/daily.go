package backup

import (
	"context"
	"time"
)

const (
	day   = 24 * time.Hour
	retry = time.Hour // depois de falhar
)

// Daily faz uma cópia por dia, à hora at (tempo desde a meia-noite) de zone, até
// ctx acabar. Ao arrancar sem uma cópia do último dia, faz logo uma. Se falhar,
// tenta de hora a hora e chama alert na primeira falha e depois uma vez por dia.
type Daily struct {
	At     time.Duration
	Zone   *time.Location
	Create func(context.Context) error
	Alert  func(context.Context, error)

	now   func() time.Time
	sleep func(context.Context, time.Duration) error
}

// Run só volta quando ctx acaba. latest é a última cópia que já existe.
func (d Daily) Run(ctx context.Context, latest time.Time) error {
	if d.now == nil {
		d.now, d.sleep = time.Now, sleep
	}
	var alerted time.Time
	next := d.now()
	if next.Sub(latest) < day {
		next = d.after(next)
	}
	for {
		if err := d.sleep(ctx, next.Sub(d.now())); err != nil {
			return err
		}
		err := d.Create(ctx)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		now := d.now()
		if err == nil {
			alerted, next = time.Time{}, d.after(now)
			continue
		}
		if now.Sub(alerted) >= day {
			d.Alert(ctx, err)
			alerted = now
		}
		next = now.Add(retry)
	}
}

// after é a próxima vez que são horas da cópia, depois de t.
func (d Daily) after(t time.Time) time.Time {
	local := t.In(d.Zone)
	for i := 0; ; i++ {
		at := time.Date(local.Year(), local.Month(), local.Day()+i, 0, 0, int(d.At.Seconds()), 0, d.Zone)
		if at.After(t) {
			return at
		}
	}
}

func sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
