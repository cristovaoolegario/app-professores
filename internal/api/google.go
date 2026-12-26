package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"app-professores/internal/mail"
	"app-professores/internal/store"
)

const googleLoginMinutes = 10

// Google é o cliente OAuth. Sem ClientID, o login com Google fica desligado.
type Google struct {
	ClientID     string
	ClientSecret string
	AuthURL      string
	TokenURL     string
}

// Não segue redirecionamentos: o pedido leva o segredo do cliente.
var googleHTTP = &http.Client{
	Timeout:       10 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func (s *Server) googleRedirectURI() string { return s.cfg.AppURL + "/auth/google/callback" }

// googleStart guarda state, nonce e verifier (PKCE) num cookie curto e manda a
// pessoa para a Google. O callback só aceita a resposta no mesmo navegador.
func (s *Server) googleStart(w http.ResponseWriter, r *http.Request) {
	state, nonce, verifier := rand.Text(), rand.Text(), rand.Text()+rand.Text()
	challenge := sha256.Sum256([]byte(verifier))
	http.SetCookie(w, s.cookie("google", state+"."+nonce+"."+verifier, googleLoginMinutes*time.Minute))
	http.Redirect(w, r, s.cfg.Google.AuthURL+"?"+url.Values{
		"client_id":             {s.cfg.Google.ClientID},
		"redirect_uri":          {s.googleRedirectURI()},
		"response_type":         {"code"},
		"scope":                 {"openid email profile"},
		"state":                 {state},
		"nonce":                 {nonce},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(challenge[:])},
		"code_challenge_method": {"S256"},
		"prompt":                {"select_account"}, // computadores partilhados na escola
	}.Encode(), http.StatusSeeOther)
}

func (s *Server) googleCallback(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie(s.cookieName("google"))
	http.SetCookie(w, s.cookie("google", "", -time.Second))
	var saved []string
	if err == nil {
		saved = strings.Split(c.Value, ".")
	}
	q := r.URL.Query()
	if len(saved) != 3 || subtle.ConstantTimeCompare([]byte(saved[0]), []byte(q.Get("state"))) != 1 {
		s.loginError(w, r, http.StatusBadRequest, "O login expirou. Tente de novo.")
		return
	}
	if q.Get("code") == "" { // a pessoa cancelou na Google
		http.Redirect(w, r, "/entrar", http.StatusSeeOther)
		return
	}
	claims, err := s.googleClaims(r.Context(), q.Get("code"), saved[2])
	if err == nil {
		err = claims.check(s.cfg.Google.ClientID, saved[1], time.Now())
	}
	if err != nil {
		s.log.Error("login google", "err", err)
		s.loginError(w, r, http.StatusBadGateway, "Não foi possível confirmar o login com a Google. Tente de novo.")
		return
	}
	email := claims.trustedEmail()
	session := rand.Text()
	_, err = store.New(s.pool).LoginGoogle(r.Context(), store.LoginGoogleParams{
		Subject: claims.Subject, Email: email, Name: claims.displayName(email), SessionHash: hash(session),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		s.loginError(w, r, http.StatusForbidden, "Não dá para entrar com esta conta Google. Use o link por e-mail.")
		return
	}
	if err != nil {
		s.log.Error("login google", "err", err)
		s.loginError(w, r, http.StatusInternalServerError, "Erro interno.")
		return
	}
	s.startSession(w, r, session)
}

type googleClaims struct {
	Issuer        string `json:"iss"`
	Audience      string `json:"aud"`
	Subject       string `json:"sub"`
	Expires       int64  `json:"exp"`
	Nonce         string `json:"nonce"`
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	HostedDomain  string `json:"hd"`
	Name          string `json:"name"`
}

// googleClaims troca o código pelo ID token. A assinatura não é conferida
// porque o token vem direto da Google por TLS (OpenID Connect Core, 3.1.3.7).
func (s *Server) googleClaims(ctx context.Context, code, verifier string) (c googleClaims, err error) {
	form := url.Values{
		"client_id":     {s.cfg.Google.ClientID},
		"client_secret": {s.cfg.Google.ClientSecret},
		"redirect_uri":  {s.googleRedirectURI()},
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"code_verifier": {verifier},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.cfg.Google.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return c, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := googleHTTP.Do(req)
	if err != nil {
		return c, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return c, fmt.Errorf("troca do código: estado %d", resp.StatusCode)
	}
	var body struct {
		IDToken string `json:"id_token"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&body); err != nil {
		return c, errors.New("troca do código: resposta inválida")
	}
	parts := strings.Split(body.IDToken, ".")
	if len(parts) != 3 {
		return c, errors.New("ID token inválido")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || json.Unmarshal(payload, &c) != nil {
		return c, errors.New("ID token inválido")
	}
	return c, nil
}

func (c googleClaims) check(clientID, nonce string, now time.Time) error {
	switch {
	case c.Issuer != "https://accounts.google.com" && c.Issuer != "accounts.google.com":
		return errors.New("ID token de outro emissor")
	case c.Audience != clientID:
		return errors.New("ID token para outra aplicação")
	case now.Unix() >= c.Expires:
		return errors.New("ID token expirado")
	case c.Nonce != nonce:
		return errors.New("ID token de outro pedido")
	case c.Subject == "":
		return errors.New("ID token sem utilizador")
	}
	return nil
}

// trustedEmail devolve o e-mail só quando a Google responde por ele: Gmail ou
// Workspace. Nos outros domínios, "verificado" pode já não ser verdade, e
// aceitá-lo daria a conta (e os convites) ao antigo dono do endereço.
func (c googleClaims) trustedEmail() string {
	email, err := mail.ParseAddress(strings.ToLower(c.Email))
	if err != nil || !c.EmailVerified || (c.HostedDomain == "" && !strings.HasSuffix(email, "@gmail.com")) {
		return ""
	}
	return email
}

func (c googleClaims) displayName(email string) string {
	if name, err := text("name", c.Name); err == nil {
		return name
	}
	name, _, _ := strings.Cut(email, "@")
	return name
}
