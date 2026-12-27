package backup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// Corre dias inteiros num instante: o relógio só anda quando se espera.
func TestDaily(t *testing.T) {
	zone := time.FixedZone("BRT", -3*60*60)
	at := func(s string) time.Time {
		v, err := time.ParseInLocation("2006-01-02 15:04", "2027-06-"+s, zone)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	cases := []struct {
		name, start, latest string
		fail                []int // tentativas que falham
		stop                int   // para depois de tantas tentativas
		tries, alerts       []string
	}{
		{"sem cópias faz já", "10 14:00", "", nil, 3, []string{"10 14:00", "11 03:30", "12 03:30"}, nil},
		{"com cópia de hoje espera", "10 14:00", "10 03:30", nil, 2, []string{"11 03:30", "12 03:30"}, nil},
		{"esteve desligado", "10 14:00", "08 03:30", nil, 2, []string{"10 14:00", "11 03:30"}, nil},
		{"falha, insiste e avisa uma vez", "10 03:00", "09 03:30", []int{0, 1}, 4,
			[]string{"10 03:30", "10 04:30", "10 05:30", "11 03:30"}, []string{"10 03:30"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			now := at(c.start)
			var latest time.Time
			if c.latest != "" {
				latest = at(c.latest)
			}
			var tries, alerts []string
			d := Daily{At: 3*time.Hour + 30*time.Minute, Zone: zone,
				now: func() time.Time { return now },
				sleep: func(ctx context.Context, d time.Duration) error {
					now = now.Add(max(d, 0))
					return ctx.Err()
				},
				Create: func(context.Context) error {
					n := len(tries)
					tries = append(tries, now.Format("02 15:04"))
					if len(tries) == c.stop {
						defer cancel()
					}
					if slices.Contains(c.fail, n) {
						return errors.New("sem espaço")
					}
					return nil
				},
				Alert: func(context.Context, error) { alerts = append(alerts, now.Format("02 15:04")) },
			}
			if err := d.Run(ctx, latest); !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
			if !slices.Equal(tries, c.tries) || !slices.Equal(alerts, c.alerts) {
				t.Errorf("tentativas %v, avisos %v", tries, alerts)
			}
		})
	}
}

func TestLatest(t *testing.T) {
	dir := t.TempDir()
	if at, err := Latest(dir); err != nil || !at.IsZero() {
		t.Errorf("pasta vazia: %v, %v", at, err)
	}
	for _, name := range []string{"copia-20270601T063000Z.dump.age", "copia-20270603T063000Z.dump.age", ".incompleta-1", "notas.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if at, err := Latest(dir); err != nil || at.Format(time.DateOnly) != "2027-06-03" {
		t.Errorf("veio %v, %v", at, err)
	}
}
