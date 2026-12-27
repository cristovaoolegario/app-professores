//go:build e2e

// Package e2e testa o binário real contra Postgres e Mailpit, só por HTTP.
// Cria uma base e um utilizador próprios e apaga-os no fim.
package e2e

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

var (
	baseURL   string
	adminURL  string // base de teste, como dono
	apiBinary string
	apiEnv    []string
	google    *fakeGoogle
	mailpit   = env("E2E_MAILPIT_URL", "http://127.0.0.1:8025")
)

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

func TestMain(m *testing.M) {
	code, err := setup(m)
	if err != nil {
		fmt.Fprintln(os.Stderr, "preparar E2E:", err)
		code = 1
	}
	os.Exit(code)
}

func setup(m *testing.M) (code int, err error) {
	ctx := context.Background()
	server, err := url.Parse(env("E2E_ADMIN_DATABASE_URL", "postgres://postgres:dev@127.0.0.1:5432/postgres"))
	if err != nil {
		return 0, err
	}
	conn, err := pgx.Connect(ctx, server.String())
	if err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, conn.Close(ctx)) }()

	name := "e2e_" + strings.ToLower(rand.Text()[:10])
	if _, err := conn.Exec(ctx, "create database "+name); err != nil {
		return 0, err
	}
	defer func() {
		_, e := conn.Exec(ctx, "drop database "+name+" with (force)")
		_, e2 := conn.Exec(ctx, "drop role if exists "+name)
		err = errors.Join(err, e, e2)
	}()
	server.Path = "/" + name
	adminURL = server.String()

	dir, err := os.MkdirTemp("", "e2e")
	if err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	apiBinary = filepath.Join(dir, "api")
	if runtime.GOOS == "windows" {
		apiBinary += ".exe"
	}
	build := []string{"build", "-o", apiBinary}
	if os.Getenv("E2E_RACE") != "" { // precisa de um compilador de C
		build = append(build, "-race")
	}
	if out, err := exec.Command("go", append(build, "../cmd/api")...).CombinedOutput(); err != nil {
		return 0, fmt.Errorf("go build: %w\n%s", err, out)
	}

	addr, err := freeAddr()
	if err != nil {
		return 0, err
	}
	baseURL = "http://" + addr
	if os.Getenv("E2E_SLOW") != "" {
		network, err := slowNetwork(baseURL)
		if err != nil {
			return 0, err
		}
		defer network.Close()
		baseURL = network.URL
	}
	google = newFakeGoogle()
	defer google.Close()
	app := *server
	app.User = url.UserPassword(name, name)
	apiEnv = append(os.Environ(), "ADMIN_DATABASE_URL="+adminURL, "DATABASE_URL="+app.String(),
		"APP_DB_PASSWORD=", "ADDR="+addr, "APP_URL="+baseURL,
		"SMTP_ADDR="+env("E2E_SMTP_ADDR", "127.0.0.1:1025"), "SMTP_USER=",
		"GOOGLE_CLIENT_ID="+googleID, "GOOGLE_CLIENT_SECRET="+googleSecret, "GOOGLE_FAKE_URL="+google.URL)
	if out, err := apiCommand("migrate"); err != nil {
		return 0, fmt.Errorf("migrate: %w\n%s", err, out)
	}
	// Um login só desta execução, com os direitos de app_user: não mexe na
	// senha do app_user, que é comum a todas as bases do servidor.
	if _, err := conn.Exec(ctx, fmt.Sprintf("create role %s login password '%s' in role app_user", name, name)); err != nil {
		return 0, err
	}

	serve := exec.Command(apiBinary, "serve")
	serve.Env = apiEnv
	var log bytes.Buffer
	serve.Stdout, serve.Stderr = &log, &log
	if err := serve.Start(); err != nil {
		return 0, err
	}
	defer func() {
		_ = serve.Process.Kill()
		_ = serve.Wait()
		if strings.Contains(log.String(), "WARNING: DATA RACE") {
			fmt.Println("FALHOU: a API mexeu na mesma memória ao mesmo tempo (procure DATA RACE)")
			code = 1
		}
		if code != 0 {
			fmt.Printf("log da API:\n%s", log.String())
		}
	}()
	if err := waitReady(); err != nil {
		return 1, err
	}
	code = m.Run()
	stopBrowsers()
	return code, nil
}

func apiCommand(args ...string) (string, error) {
	cmd := exec.Command(apiBinary, args...)
	cmd.Env = apiEnv
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func freeAddr() (string, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	return l.Addr().String(), l.Close()
}

func waitReady() error {
	for range 100 {
		if r, err := http.Get(baseURL + "/healthz"); err == nil {
			_ = r.Body.Close()
			if r.StatusCode == http.StatusOK {
				return nil
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	return errors.New("a API não respondeu em 10 s")
}

// client é um navegador: guarda cookies e não segue redirecionamentos.
// Cada um liga de um IP local diferente, para não gastarem o mesmo limite por IP.
type client struct {
	t     *testing.T
	http  *http.Client
	email string
}

var clients atomic.Uint32

func newClient(t *testing.T) *client {
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	n := clients.Add(1)
	dialer := net.Dialer{LocalAddr: &net.TCPAddr{IP: net.IPv4(127, 0, byte(1+n/250), byte(1+n%250))}}
	transport := &http.Transport{DialContext: dialer.DialContext}
	t.Cleanup(transport.CloseIdleConnections)
	return &client{t: t, http: &http.Client{Jar: jar, Transport: transport, Timeout: 20 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

// newEmail não usa "u": o acaso já escreveu "null" num, e jsLeak apanhou-o na tela.
func newEmail() string { return randomName() + "@exemplo.com" }

func randomID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b) // nunca falha
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

func randomName() string { return strings.ReplaceAll(strings.ToLower(rand.Text()), "u", "8") }

func signIn(t *testing.T, email string) *client {
	t.Helper()
	c := newClient(t)
	c.email = email
	c.form("/auth/link", url.Values{"email": {email}}, http.StatusAccepted)
	c.form("/auth/session", url.Values{"token": {loginToken(t, email)}}, http.StatusSeeOther)
	return c
}

func (c *client) do(req *http.Request, want int) []byte {
	c.t.Helper()
	resp, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		c.t.Fatal(err)
	}
	if resp.StatusCode != want {
		c.t.Fatalf("%s %s: veio %d, esperava %d: %s", req.Method, req.URL.Path, resp.StatusCode, want, body)
	}
	return body
}

func (c *client) form(path string, v url.Values, want int) {
	c.t.Helper()
	req, err := http.NewRequest("POST", baseURL+path, strings.NewReader(v.Encode()))
	if err != nil {
		c.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	c.do(req, want)
}

type obj = map[string]any

// call faz um pedido JSON e devolve o corpo descodificado (nil se vazio).
func call[T any](c *client, method, path string, in any, want int) (out T) {
	c.t.Helper()
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			c.t.Fatal(err)
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, baseURL+path, body)
	if err != nil {
		c.t.Fatal(err)
	}
	if b := c.do(req, want); len(b) > 0 {
		if err := json.Unmarshal(b, &out); err != nil {
			c.t.Fatalf("%s %s: %v: %s", method, path, err, b)
		}
	}
	return out
}

type me struct {
	ID, Email, Name string
	Workspaces      []struct{ ID, Kind, Name, Role string }
	Invites         []struct {
		ID, Role      string
		WorkspaceName string `json:"workspace_name"`
	}
}

func (c *client) me() me {
	c.t.Helper()
	return call[me](c, "GET", "/api/me", nil, 200)
}

// personal devolve o caminho do espaço pessoal.
func (c *client) personal() string {
	c.t.Helper()
	for _, w := range c.me().Workspaces {
		if w.Kind == "personal" {
			return "/api/workspaces/" + w.ID
		}
	}
	c.t.Fatal("sem espaço pessoal")
	return ""
}

// mailTo devolve o texto do e-mail mais recente para este endereço.
func mailTo(t *testing.T, email string) string {
	t.Helper()
	get := func(path string, out any) {
		resp, err := http.Get(mailpit + path)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			t.Fatal(err)
		}
	}
	for range 50 {
		var found struct{ Messages []struct{ ID string } }
		get("/api/v1/search?query="+url.QueryEscape(`to:"`+email+`"`), &found)
		if len(found.Messages) > 0 {
			var msg struct{ Text string }
			get("/api/v1/message/"+found.Messages[0].ID, &msg)
			return msg.Text
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("o e-mail não chegou")
	return ""
}

var tokenInLink = regexp.MustCompile(`/entrar\?token=([A-Z0-9]+)`)

func loginToken(t *testing.T, email string) string {
	t.Helper()
	m := tokenInLink.FindStringSubmatch(mailTo(t, email))
	if m == nil {
		t.Fatal("o e-mail não traz o link")
	}
	return m[1]
}
