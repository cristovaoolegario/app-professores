package api

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"app-professores/internal/web"
)

// limiter conta pedidos por IP numa janela fixa, em memória. Chega para um só
// processo.
type limiter struct {
	proxy  bool // quem liga é o nosso proxy; o IP da pessoa vem no cabeçalho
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
		if !l.allow(clientIP(r, l.proxy)) {
			web.Login(w, http.StatusTooManyRequests, web.LoginPage{Error: "Muitas tentativas. Espere alguns minutos."})
			return
		}
		next(w, r)
	}
}

// clientIP diz de onde vem o pedido. O proxy acrescenta ao fim de
// X-Forwarded-For o IP de quem lhe ligou; o que está antes pode ser inventado.
// Em IPv6 conta a rede /64: uma só casa tem todos esses endereços.
func clientIP(r *http.Request, proxy bool) string {
	ip := r.RemoteAddr
	if host, _, err := net.SplitHostPort(ip); err == nil {
		ip = host
	}
	if list := r.Header.Values("X-Forwarded-For"); proxy && len(list) > 0 {
		last := list[len(list)-1]
		ip = strings.TrimSpace(last[strings.LastIndex(last, ",")+1:])
	}
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return ip
	}
	if addr = addr.Unmap(); addr.Is6() {
		if network, err := addr.WithZone("").Prefix(64); err == nil {
			return network.String()
		}
	}
	return addr.String()
}
