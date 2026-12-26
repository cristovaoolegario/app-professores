package api

import (
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"app-professores/internal/mail"
	"app-professores/internal/store"
	"app-professores/internal/web"
)

const sessionDays = 30 // igual a sessions.expires_at

func hash(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

// loginPage não gasta o link: os leitores de e-mail abrem links sozinhos, por
// isso a sessão só começa quando a pessoa carrega no botão.
func (s *Server) loginPage(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	if token == "" {
		if _, err := s.sessionUser(r); err == nil {
			http.Redirect(w, r, "/hoje", http.StatusSeeOther)
			return
		}
	}
	web.Login(w, http.StatusOK, web.LoginPage{Token: token, Google: s.cfg.Google.ClientID != ""})
}

// loginError volta a mostrar o formulário, com o motivo.
func (s *Server) loginError(w http.ResponseWriter, r *http.Request, status int, message string) {
	web.Login(w, status, web.LoginPage{Error: message, Email: r.PostFormValue("email"), Google: s.cfg.Google.ClientID != ""})
}

// screen mostra uma tela a quem tem sessão e manda os outros entrar.
func (s *Server) screen(w http.ResponseWriter, r *http.Request) {
	_, err := s.sessionUser(r)
	if errors.Is(err, pgx.ErrNoRows) {
		http.Redirect(w, r, "/entrar", http.StatusSeeOther)
		return
	}
	if err != nil {
		s.log.Error("abrir tela", "err", err)
		http.Error(w, "Erro interno.", http.StatusInternalServerError)
		return
	}
	web.App(w, r)
}

func (s *Server) requestLink(w http.ResponseWriter, r *http.Request) {
	email, err := mail.ParseAddress(strings.ToLower(strings.TrimSpace(r.PostFormValue("email"))))
	if err != nil {
		s.loginError(w, r, http.StatusUnprocessableEntity, "E-mail inválido.")
		return
	}
	token := rand.Text()
	allowed, err := store.New(s.pool).RequestLink(r.Context(), store.RequestLinkParams{Email: email, TokenHash: hash(token)})
	if err != nil {
		s.log.Error("pedir link", "err", err)
		s.loginError(w, r, http.StatusInternalServerError, "Erro interno.")
		return
	}
	if !allowed {
		s.loginError(w, r, http.StatusTooManyRequests, "Já enviamos vários links. Veja o seu e-mail ou espere alguns minutos.")
		return
	}
	link := s.cfg.AppURL + "/entrar?token=" + url.QueryEscape(token)
	if err := s.cfg.Mail.Send(r.Context(), email, "O seu link para entrar",
		"Abra este link para entrar. Vale 15 minutos e só funciona uma vez:\n\n"+link+
			"\n\nSe não foi você que pediu, ignore este e-mail.\n"); err != nil {
		s.log.Error("enviar link", "err", err)
		s.loginError(w, r, http.StatusBadGateway, "Não foi possível enviar o e-mail. Tente de novo.")
		return
	}
	web.Login(w, http.StatusAccepted, web.LoginPage{
		Notice: "Enviamos um link para " + email + ". Abra o e-mail neste aparelho.",
	})
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	session := rand.Text()
	_, err := store.New(s.pool).Login(r.Context(), store.LoginParams{
		TokenHash: hash(r.PostFormValue("token")), SessionHash: hash(session),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		s.loginError(w, r, http.StatusUnauthorized, "Este link expirou ou já foi usado. Peça outro.")
		return
	}
	if err != nil {
		s.log.Error("login", "err", err)
		s.loginError(w, r, http.StatusInternalServerError, "Erro interno.")
		return
	}
	s.startSession(w, r, session)
}

func (s *Server) startSession(w http.ResponseWriter, r *http.Request, session string) {
	http.SetCookie(w, s.cookie("session", session, sessionDays*24*time.Hour))
	http.Redirect(w, r, "/hoje", http.StatusSeeOther)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(s.cookieName("session")); err == nil {
		if err := store.New(s.pool).Logout(r.Context(), hash(c.Value)); err != nil {
			s.log.Error("logout", "err", err)
			s.loginError(w, r, http.StatusInternalServerError, "Erro interno.")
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
