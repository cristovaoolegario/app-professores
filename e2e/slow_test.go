//go:build e2e

package e2e

import (
	"log"
	"math/rand/v2"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"strings"
	"time"
)

// slowNetwork põe à frente da API uma rede que atrasa cada pedido e cada resposta das
// telas ao acaso, até E2E_SLOW (por exemplo, 300ms). As respostas chegam fora de ordem,
// como com sinal fraco. Os pedidos feitos só pela API não esperam.
func slowNetwork(target string) (*httptest.Server, error) {
	longest, err := time.ParseDuration(os.Getenv("E2E_SLOW"))
	if err != nil {
		return nil, err
	}
	to, err := url.Parse(target)
	if err != nil {
		return nil, err
	}
	pause := func(r *http.Request) {
		// Cada cliente de teste tem o seu IP; o navegador liga de 127.0.0.1.
		if strings.HasPrefix(r.URL.Path, "/api/") && strings.HasPrefix(r.RemoteAddr, "127.0.0.1:") {
			time.Sleep(rand.N(longest)) // #nosec G404 -- não é para segredos
		}
	}
	proxy := &httputil.ReverseProxy{
		// Mantém o IP de quem liga, para o limite por IP continuar a ser de cada um.
		Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
			host, _, err := net.SplitHostPort(r.RemoteAddr)
			if err != nil {
				return nil, err
			}
			return from(host).RoundTrip(r)
		}),
		Rewrite: func(p *httputil.ProxyRequest) {
			p.SetURL(to)
			p.Out.Host = p.In.Host
			p.Out.RemoteAddr = p.In.RemoteAddr
		},
		ModifyResponse: func(r *http.Response) error {
			pause(r.Request)
			return nil
		},
		// Quem saiu da página a meio não é um erro.
		ErrorLog: log.New(os.Stderr, "rede lenta: ", 0),
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
			w.WriteHeader(http.StatusBadGateway)
		},
	}
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pause(r)
		proxy.ServeHTTP(w, r)
	})), nil
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// from liga a partir deste IP local.
func from(ip string) *http.Transport {
	dialer := net.Dialer{LocalAddr: &net.TCPAddr{IP: net.ParseIP(ip)}}
	return &http.Transport{DialContext: dialer.DialContext, DisableKeepAlives: true}
}
