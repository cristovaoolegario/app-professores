package api

import (
	"net"
	"net/http"
	"sync"
	"time"

	"app-professores/internal/web"
)

// limiter conta pedidos por IP numa janela fixa, em memória. Chega para um só
// processo. Atrás de um proxy, RemoteAddr é o proxy: rever no deploy.
type limiter struct {
	max    int
	window time.Duration
	now    func() time.Time

	mu    sync.Mutex
	reset time.Time
	seen  map[string]int
}

func newLimiter(max int, window time.Duration) *limiter {
	return &limiter{max: max, window: window, now: time.Now}
}

func (l *limiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now := l.now(); !now.Before(l.reset) {
		l.reset, l.seen = now.Add(l.window), map[string]int{}
	}
	l.seen[key]++
	return l.seen[key] <= l.max
}

func (l *limiter) wrap(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ip, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			ip = r.RemoteAddr
		}
		if !l.allow(ip) {
			web.Login(w, http.StatusTooManyRequests, web.LoginPage{Error: "Muitas tentativas. Espere alguns minutos."})
			return
		}
		next(w, r)
	}
}
