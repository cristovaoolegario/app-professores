package api

import (
	"testing"
	"time"
)

func TestLimiter(t *testing.T) {
	now := time.Unix(0, 0)
	l := newLimiter(2, time.Minute)
	l.now = func() time.Time { return now }
	for i, want := range []bool{true, true, false} {
		if got := l.allow("a"); got != want {
			t.Errorf("pedido %d: %v", i+1, got)
		}
	}
	if !l.allow("b") {
		t.Error("um IP não pode gastar o limite de outro")
	}
	now = now.Add(time.Minute)
	if !l.allow("a") {
		t.Error("a janela devia ter recomeçado")
	}
}
