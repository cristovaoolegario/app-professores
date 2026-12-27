package api

import (
	"net/http/httptest"
	"testing"
)

func TestClientIP(t *testing.T) {
	cases := []struct {
		name, remote string
		forwarded    []string
		proxy        bool
		want         string
	}{
		{"direto", "203.0.113.7:5000", nil, false, "203.0.113.7"},
		{"direto ignora o cabeçalho", "203.0.113.7:5000", []string{"198.51.100.1"}, false, "203.0.113.7"},
		{"proxy", "10.0.0.2:5000", []string{"203.0.113.7"}, true, "203.0.113.7"},
		{"só vale o último", "10.0.0.2:5000", []string{"1.1.1.1", "2.2.2.2, 203.0.113.7"}, true, "203.0.113.7"},
		{"proxy sem cabeçalho", "10.0.0.2:5000", nil, true, "10.0.0.2"},
		{"IPv6 pela rede", "[2001:db8:1:2:3:4:5:6]:5000", nil, false, "2001:db8:1:2::/64"},
		{"IPv4 dentro de IPv6", "[::ffff:203.0.113.7]:5000", nil, false, "203.0.113.7"},
	}
	for _, c := range cases {
		r := httptest.NewRequest("POST", "/auth/link", nil)
		r.RemoteAddr = c.remote
		for _, v := range c.forwarded {
			r.Header.Add("X-Forwarded-For", v)
		}
		if got := clientIP(r, c.proxy); got != c.want {
			t.Errorf("%s: %q, esperava %q", c.name, got, c.want)
		}
	}
}
