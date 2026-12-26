//go:build e2e

package e2e

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	googleID     = "e2e-client"
	googleSecret = "e2e-secret"
)

// fakeGoogle faz o papel da Google: guarda o que cada código autoriza e só o
// troca uma vez, com o segredo, o redirect_uri e o PKCE certos.
type fakeGoogle struct {
	*httptest.Server
	mu    sync.Mutex
	codes map[string]grant
}

type grant struct {
	claims                 obj
	challenge, redirectURI string
}

func newFakeGoogle() *fakeGoogle {
	g := &fakeGoogle{codes: map[string]grant{}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", g.token)
	mux.HandleFunc("GET /auth", g.approve)
	g.Server = httptest.NewServer(mux)
	return g
}

func (g *fakeGoogle) authorize(gr grant) (code string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	code = rand.Text()
	g.codes[code] = gr
	return code
}

// approve é a página da Google para os testes no navegador: aceita logo, com uma
// conta nova, e volta ao app.
func (g *fakeGoogle) approve(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	code := g.authorize(grant{obj{"iss": "https://accounts.google.com", "aud": googleID, "nonce": q.Get("nonce"),
		"exp": time.Now().Add(time.Hour).Unix(), "email_verified": true,
		"sub": rand.Text(), "email": newGmail(), "name": "Marina Alves"}, q.Get("code_challenge"), q.Get("redirect_uri")})
	http.Redirect(w, r, q.Get("redirect_uri")+"?"+url.Values{"code": {code}, "state": {q.Get("state")}}.Encode(), http.StatusSeeOther)
}

func (g *fakeGoogle) token(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	gr, ok := g.codes[r.PostFormValue("code")]
	delete(g.codes, r.PostFormValue("code"))
	g.mu.Unlock()
	sum := sha256.Sum256([]byte(r.PostFormValue("code_verifier")))
	if !ok || r.PostFormValue("client_id") != googleID || r.PostFormValue("client_secret") != googleSecret ||
		r.PostFormValue("grant_type") != "authorization_code" || r.PostFormValue("redirect_uri") != gr.redirectURI ||
		base64.RawURLEncoding.EncodeToString(sum[:]) != gr.challenge {
		http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
		return
	}
	payload, _ := json.Marshal(gr.claims)
	_ = json.NewEncoder(w).Encode(obj{"id_token": "e30." + base64.RawURLEncoding.EncodeToString(payload) + ".x"})
}

func (c *client) get(path string, want int) (location string) {
	c.t.Helper()
	resp, err := c.http.Get(baseURL + path)
	if err != nil {
		c.t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != want {
		c.t.Fatalf("GET %s: veio %d, esperava %d", path, resp.StatusCode, want)
	}
	return resp.Header.Get("Location")
}

// startGoogle vai até à Google e devolve o caminho de volta, já autorizado.
func (c *client) startGoogle(claims obj) (callback string) {
	c.t.Helper()
	u, err := url.Parse(c.get("/auth/google", 303))
	if err != nil {
		c.t.Fatal(err)
	}
	q := u.Query()
	if !strings.HasPrefix(u.String(), google.URL+"/auth?") || q.Get("client_id") != googleID ||
		q.Get("response_type") != "code" || q.Get("code_challenge_method") != "S256" {
		c.t.Fatalf("pedido à Google: %s", u)
	}
	full := obj{"iss": "https://accounts.google.com", "aud": googleID, "nonce": q.Get("nonce"),
		"exp": time.Now().Add(time.Hour).Unix(), "email_verified": true}
	for k, v := range claims {
		full[k] = v
	}
	code := google.authorize(grant{full, q.Get("code_challenge"), q.Get("redirect_uri")})
	back, err := url.Parse(q.Get("redirect_uri"))
	if err != nil {
		c.t.Fatal(err)
	}
	return back.Path + "?" + url.Values{"code": {code}, "state": {q.Get("state")}}.Encode()
}

func (c *client) google(claims obj, want int) {
	c.t.Helper()
	c.get(c.startGoogle(claims), want)
}

func newGmail() string { return strings.ToLower(rand.Text()) + "@gmail.com" }

func TestGoogleLogin(t *testing.T) {
	t.Parallel()
	email, sub := newGmail(), rand.Text()

	// Primeira entrada: conta com o nome da Google e espaço pessoal.
	c := newClient(t)
	c.google(obj{"sub": sub, "email": email, "name": "Ana Exemplo"}, 303)
	first := c.me()
	if first.Email != email || first.Name != "Ana Exemplo" || len(first.Workspaces) != 1 {
		t.Errorf("conta: %+v", first)
	}

	// O link por e-mail abre a mesma conta.
	if m := signIn(t, email).me(); m.ID != first.ID {
		t.Error("o link por e-mail abriu outra conta")
	}
	// O mesmo Google com outro e-mail continua a ser a mesma pessoa.
	c = newClient(t)
	c.google(obj{"sub": sub, "email": newGmail()}, 303)
	if m := c.me(); m.ID != first.ID || m.Email != email || len(m.Workspaces) != 1 {
		t.Errorf("depois de mudar o e-mail: %+v", m)
	}
	// Outro Google com o mesmo e-mail não fica com a conta.
	c = newClient(t)
	c.google(obj{"sub": rand.Text(), "email": email}, 403)
	call[obj](c, "GET", "/api/me", nil, 401)
}

func TestGoogleLinksExistingAccount(t *testing.T) {
	t.Parallel()
	email := newGmail()
	before := signIn(t, email).me()
	c := newClient(t)
	c.google(obj{"sub": rand.Text(), "email": strings.ToUpper(email), "name": "Outro nome"}, 303)
	if m := c.me(); m.ID != before.ID || m.Name != before.Name || len(m.Workspaces) != 1 {
		t.Errorf("ligação: %+v, antes %+v", m, before)
	}
}

func TestGoogleRefusals(t *testing.T) {
	t.Parallel()
	refused := func(c *client) {
		t.Helper()
		call[obj](c, "GET", "/api/me", nil, 401)
	}

	// E-mail por que a Google não responde: nem liga nem cria.
	email := newEmail()
	signIn(t, email)
	c := newClient(t)
	c.google(obj{"sub": rand.Text(), "email": email}, 403)
	c.google(obj{"sub": rand.Text(), "email": newGmail(), "email_verified": false}, 403)
	// Token de outro pedido ou de outra aplicação.
	c.google(obj{"sub": rand.Text(), "email": newGmail(), "nonce": "outro"}, 502)
	c.google(obj{"sub": rand.Text(), "email": newGmail(), "aud": "outra"}, 502)
	refused(c)

	// A resposta só serve no navegador que começou o login (CSRF).
	attacker := newClient(t)
	callback := attacker.startGoogle(obj{"sub": rand.Text(), "email": newGmail()})
	victim := newClient(t)
	victim.get(callback, 400)
	victim.startGoogle(obj{})
	victim.get(callback, 400)
	refused(victim)

	// Um código roubado não serve noutro login: falha o PKCE.
	stolen, _ := url.Parse(attacker.startGoogle(obj{"sub": rand.Text(), "email": newGmail()}))
	own, _ := url.Parse(victim.startGoogle(obj{}))
	q := own.Query()
	q.Set("code", stolen.Query().Get("code"))
	victim.get(own.Path+"?"+q.Encode(), 502)
	refused(victim)

	// Cancelar na Google volta à página de entrada.
	own, _ = url.Parse(victim.startGoogle(obj{}))
	if to := victim.get(own.Path+"?error=access_denied&state="+own.Query().Get("state"), 303); to != "/entrar" {
		t.Errorf("cancelar levou a %q", to)
	}
}
