package api

import (
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"app-professores/internal/mail"
	"app-professores/internal/store"
)

const sessionDays = 30 // igual a sessions.expires_at

// Páginas mínimas, só para o login funcionar no navegador. As telas a sério
// esperam pelo visual aprovado.
var pages = template.Must(template.New("").Parse(`<!doctype html>
<html lang="pt-BR"><meta charset="utf-8"><meta name="viewport" content="width=device-width">
<title>Entrar</title>
{{if .Token}}<form method="post" action="/auth/session">
<input type="hidden" name="token" value="{{.Token}}"><button>Entrar</button></form>
{{else if .Message}}<p>{{.Message}}</p>
{{else}}<form method="post" action="/auth/link">
<label>E-mail <input type="email" name="email" required autocomplete="email"></label>
<button>Receber link</button></form>
{{if .Google}}<p><a href="/auth/google">Entrar com Google</a></p>{{end}}{{end}}
</html>`))

type pageData struct {
	Token, Message string
	Google         bool
}

func render(w http.ResponseWriter, status int, d pageData) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", "default-src 'none'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
	w.WriteHeader(status)
	_ = pages.Execute(w, d) // só falha se o cliente desligar
}

func page(w http.ResponseWriter, status int, message string) {
	render(w, status, pageData{Message: message})
}

func hash(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

// loginPage não gasta o link: os leitores de e-mail abrem links sozinhos, por
// isso a sessão só começa quando a pessoa carrega no botão.
func (s *Server) loginPage(w http.ResponseWriter, r *http.Request) {
	render(w, http.StatusOK, pageData{Token: r.URL.Query().Get("token"), Google: s.cfg.Google.ClientID != ""})
}

func (s *Server) requestLink(w http.ResponseWriter, r *http.Request) {
	email, err := mail.ParseAddress(strings.ToLower(strings.TrimSpace(r.PostFormValue("email"))))
	if err != nil {
		page(w, http.StatusUnprocessableEntity, "E-mail inválido.")
		return
	}
	token := rand.Text()
	allowed, err := store.New(s.pool).RequestLink(r.Context(), store.RequestLinkParams{Email: email, TokenHash: hash(token)})
	if err != nil {
		s.log.Error("pedir link", "err", err)
		page(w, http.StatusInternalServerError, "Erro interno.")
		return
	}
	if !allowed {
		page(w, http.StatusTooManyRequests, "Já enviámos vários links. Veja o seu e-mail ou espere alguns minutos.")
		return
	}
	link := s.cfg.AppURL + "/entrar?token=" + url.QueryEscape(token)
	if err := s.cfg.Mail.Send(r.Context(), email, "O seu link para entrar",
		"Abra este link para entrar. Vale 15 minutos e só funciona uma vez:\n\n"+link+
			"\n\nSe não foi você que pediu, ignore este e-mail.\n"); err != nil {
		s.log.Error("enviar link", "err", err)
		page(w, http.StatusBadGateway, "Não foi possível enviar o e-mail. Tente de novo.")
		return
	}
	page(w, http.StatusAccepted, "Enviámos um link para o seu e-mail.")
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	session := rand.Text()
	_, err := store.New(s.pool).Login(r.Context(), store.LoginParams{
		TokenHash: hash(r.PostFormValue("token")), SessionHash: hash(session),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		page(w, http.StatusUnauthorized, "Este link expirou ou já foi usado. Peça outro.")
		return
	}
	if err != nil {
		s.log.Error("login", "err", err)
		page(w, http.StatusInternalServerError, "Erro interno.")
		return
	}
	s.startSession(w, r, session)
}

func (s *Server) startSession(w http.ResponseWriter, r *http.Request, session string) {
	http.SetCookie(w, s.cookie("session", session, sessionDays*24*time.Hour))
	http.Redirect(w, r, "/api/me", http.StatusSeeOther)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(s.cookieName("session")); err == nil {
		if err := store.New(s.pool).Logout(r.Context(), hash(c.Value)); err != nil {
			s.log.Error("logout", "err", err)
			page(w, http.StatusInternalServerError, "Erro interno.")
			return
		}
	}
	http.SetCookie(w, s.cookie("session", "", -time.Second))
	http.Redirect(w, r, "/entrar", http.StatusSeeOther)
}

func (s *Server) secure() bool { return strings.HasPrefix(s.cfg.AppURL, "https://") }

// O prefixo __Host- impede que um subdomínio imponha o cookie, mas exige HTTPS.
func (s *Server) cookieName(name string) string {
	if s.secure() {
		return "__Host-" + name
	}
	return name
}

func (s *Server) cookie(name, value string, age time.Duration) *http.Cookie {
	return &http.Cookie{
		Name: s.cookieName(name), Value: value, Path: "/", MaxAge: int(age.Seconds()),
		HttpOnly: true, Secure: s.secure(), SameSite: http.SameSiteLaxMode,
	}
}

// sessionUser devolve pgx.ErrNoRows se não houver sessão válida.
func (s *Server) sessionUser(r *http.Request) (pgtype.UUID, error) {
	c, err := r.Cookie(s.cookieName("session"))
	if err != nil {
		return pgtype.UUID{}, pgx.ErrNoRows
	}
	return store.New(s.pool).SessionUser(r.Context(), hash(c.Value))
}
