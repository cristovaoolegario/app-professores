//go:build e2e

package e2e

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

func TestLogin(t *testing.T) {
	t.Parallel()
	email := newEmail()
	c := newClient(t)
	call[obj](c, "GET", "/api/me", nil, 401)

	c.form("/auth/link", url.Values{"email": {strings.ToUpper(email)}}, 202)
	token := loginToken(t, email)

	// Abrir o link (ou o leitor de e-mail abri-lo sozinho) não o gasta.
	for range 2 {
		req, _ := http.NewRequest("GET", baseURL+"/entrar?token="+token, nil)
		if body := c.do(req, 200); !strings.Contains(string(body), token) {
			t.Error("a página não leva o token no formulário")
		}
	}
	call[obj](c, "GET", "/api/me", nil, 401)

	c.form("/auth/session", url.Values{"token": {token}}, 303)
	u, _ := url.Parse(baseURL)
	session := c.http.Jar.Cookies(u)[0].Value

	// Primeira entrada: conta e espaço pessoal, de que é admin.
	m := c.me()
	if m.Email != email || len(m.Workspaces) != 1 || m.Workspaces[0].Kind != "personal" || m.Workspaces[0].Role != "admin" {
		t.Errorf("conta inesperada: %+v", m)
	}
	call[obj](c, "PATCH", "/api/me", obj{"name": "Ana"}, 200)

	// O link só serve uma vez.
	newClient(t).form("/auth/session", url.Values{"token": {token}}, 401)

	// Entrar de novo é a mesma conta, sem outro espaço pessoal.
	again := signIn(t, email).me()
	if again.ID != m.ID || again.Name != "Ana" || len(again.Workspaces) != 1 {
		t.Errorf("segunda entrada: %+v", again)
	}

	// Sair mata a sessão no servidor, não só o cookie.
	c.form("/auth/logout", nil, 303)
	req, _ := http.NewRequest("GET", baseURL+"/api/me", nil)
	req.AddCookie(&http.Cookie{Name: "session", Value: session})
	newClient(t).do(req, 401)
}

func TestSessionCookieFlags(t *testing.T) {
	t.Parallel()
	email := newEmail()
	c := newClient(t)
	c.form("/auth/link", url.Values{"email": {email}}, 202)
	resp, err := c.http.PostForm(baseURL+"/auth/session", url.Values{"token": {loginToken(t, email)}})
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	cookie := resp.Cookies()[0]
	if !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode || cookie.Path != "/" {
		t.Errorf("cookie: %+v", cookie)
	}
}

func TestLoginRefusals(t *testing.T) {
	t.Parallel()
	c := newClient(t)
	c.form("/auth/link", url.Values{"email": {"não é e-mail"}}, 422)
	c.form("/auth/session", url.Values{"token": {"inventado"}}, 401)
	c.form("/auth/session", nil, 401)

	// Três links por e-mail em 15 minutos.
	email := newEmail()
	for range 3 {
		c.form("/auth/link", url.Values{"email": {email}}, 202)
	}
	c.form("/auth/link", url.Values{"email": {email}}, 429)

	// Um link expirado não serve.
	email = newEmail()
	c.form("/auth/link", url.Values{"email": {email}}, 202)
	execSQL(t, "update login_tokens set expires_at = now() where email = $1", email)
	c.form("/auth/session", url.Values{"token": {loginToken(t, email)}}, 401)

	// Uma sessão expirada também não.
	late := signIn(t, newEmail())
	execSQL(t, "update sessions set expires_at = now() where user_id = $1", late.me().ID)
	call[obj](late, "GET", "/api/me", nil, 401)
}

func TestLimitPerIP(t *testing.T) {
	t.Parallel()
	c := newClient(t)
	for range 30 {
		c.form("/auth/link", url.Values{"email": {"inválido"}}, 422)
	}
	c.form("/auth/link", url.Values{"email": {newEmail()}}, 429)
	newClient(t).form("/auth/link", url.Values{"email": {newEmail()}}, 202) // outro IP não é afetado
}

func TestCrossSiteWritesAreRefused(t *testing.T) {
	t.Parallel()
	c := signIn(t, newEmail())
	req, _ := http.NewRequest("POST", baseURL+"/auth/logout", nil)
	req.Header.Set("Origin", "https://outro.exemplo")
	c.do(req, 403)
	c.me() // continua com sessão
}

// execSQL mexe na base como dono, para simular a passagem do tempo.
func execSQL(t *testing.T, sql string, args ...any) {
	t.Helper()
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	tag, err := conn.Exec(ctx, sql, args...)
	if err != nil {
		t.Fatal(err)
	}
	if tag.RowsAffected() == 0 {
		t.Fatalf("nenhuma linha afetada: %s", sql)
	}
}
