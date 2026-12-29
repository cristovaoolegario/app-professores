// Package api é a API HTTP. Cada pedido corre numa transação com o utilizador
// e o espaço definidos; quem pode ver e mudar o quê é decidido pelo Postgres
// (RLS), não aqui.
package api

import (
	"encoding/json"
	"errors"
	"log/slog"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"app-professores/internal/mail"
	"app-professores/internal/store"
	"app-professores/internal/web"
)

const maxBody = 1 << 20

// Config é o que muda entre ambientes.
type Config struct {
	Privacy web.PrivacyPage
	AppURL  string // endereço público, sem barra no fim
	Mail    mail.Sender
	Google  Google
	// Só um proxy nosso chega ao servidor, e diz o IP da pessoa em X-Forwarded-For.
	BehindProxy bool
}

// Server junta as dependências dos handlers.
type Server struct {
	pool *pgxpool.Pool
	cfg  Config
	log  *slog.Logger
}

// New devolve o handler com todas as rotas.
func New(pool *pgxpool.Pool, cfg Config, log *slog.Logger) http.Handler {
	s := &Server{pool: pool, cfg: cfg, log: log}
	mux := http.NewServeMux()
	limit := func(next http.HandlerFunc) http.HandlerFunc { // por rota
		l := newLimiter(30, 15*time.Minute)
		l.proxy = cfg.BehindProxy
		return l.wrap(next)
	}

	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /static/{file}", web.Static())
	mux.HandleFunc("GET /sw.js", web.Worker())
	mux.HandleFunc("GET /casca", web.App) // sem dados de ninguém: o service worker guarda-a
	mux.HandleFunc("GET /{$}", http.RedirectHandler("/hoje", http.StatusSeeOther).ServeHTTP)
	mux.HandleFunc("GET /entrar", s.loginPage)
	mux.HandleFunc("GET /privacidade", web.Privacy(cfg.Privacy))
	for _, path := range []string{"/hoje", "/semana", "/turmas", "/cobranca", "/ajustes",
		"/espacos/{ws}/materias/{id}/chamada", "/espacos/{ws}/materias/{id}/notas",
		"/espacos/{ws}/materias/{id}/alunos", "/espacos/{ws}/materias/{id}/aulas",
		"/espacos/{ws}/materias/{id}/alunos/{student}",
		"/espacos/{ws}/materias/{id}/provas", "/espacos/{ws}/materias/{id}/provas/{exam}",
		"/espacos/{ws}/materias/{id}/pareceres", "/espacos/{ws}/materias/{id}/pareceres/{student}",
		"/espacos/{ws}/materias/{id}/plano", "/espacos/{ws}/equipe"} {
		mux.HandleFunc("GET "+path, s.screen)
	}
	mux.HandleFunc("POST /auth/link", limit(s.requestLink))
	mux.HandleFunc("POST /auth/session", limit(s.login))
	mux.HandleFunc("POST /auth/logout", s.logout)
	if cfg.Google.ClientID != "" {
		mux.HandleFunc("GET /auth/google", s.googleStart)
		mux.HandleFunc("GET /auth/google/callback", limit(s.googleCallback))
	}

	mux.HandleFunc("GET /api/me", s.user(getMe))
	mux.HandleFunc("PATCH /api/me", s.user(renameMe))
	mux.HandleFunc("GET /api/me/export", s.user(exportMe))
	mux.HandleFunc("DELETE /api/me", s.user(deleteMe))
	mux.HandleFunc("POST /api/invites/{id}/accept", s.user(acceptInvite))

	const ws = "/api/workspaces/{ws}"
	mux.HandleFunc("POST /api/workspaces", s.user(createOwnSchool))
	mux.HandleFunc("GET "+ws, s.workspace(getWorkspace))
	mux.HandleFunc("DELETE "+ws, s.workspace(deleteOwnSchool))
	mux.HandleFunc("PATCH "+ws, s.workspace(updateWorkspace))
	mux.HandleFunc("GET "+ws+"/members", s.workspace(listMembers))
	mux.HandleFunc("POST "+ws+"/invites", s.workspace(s.createInvite))
	mux.HandleFunc("GET "+ws+"/terms", s.workspace(listTerms))
	mux.HandleFunc("POST "+ws+"/terms", s.workspace(createTerm))
	mux.HandleFunc("GET "+ws+"/classes", s.workspace(listClasses))
	mux.HandleFunc("POST "+ws+"/classes", s.workspace(createClass))
	mux.HandleFunc("GET "+ws+"/classes/{id}/students", s.workspace(listStudents))
	mux.HandleFunc("POST "+ws+"/classes/{id}/students", s.workspace(addStudents))
	mux.HandleFunc("GET "+ws+"/courses", s.workspace(listCourses))
	mux.HandleFunc("POST "+ws+"/courses", s.workspace(createCourse))
	mux.HandleFunc("GET "+ws+"/billing", s.workspace(getBilling))
	mux.HandleFunc("PUT "+ws+"/billing/settings", s.workspace(putBillingSettings))
	mux.HandleFunc("PUT "+ws+"/courses/{id}/prices/{from}", s.workspace(putPrice))
	mux.HandleFunc("DELETE "+ws+"/courses/{id}/prices/{from}", s.workspace(deletePrice))
	mux.HandleFunc("PUT "+ws+"/courses/{id}/payments/{month}", s.workspace(putPayment))
	mux.HandleFunc("DELETE "+ws+"/courses/{id}/payments/{month}", s.workspace(deletePayment))
	mux.HandleFunc("GET "+ws+"/days-off", s.workspace(listDaysOff))
	mux.HandleFunc("POST "+ws+"/days-off", s.workspace(createDaysOff))
	mux.HandleFunc("PUT "+ws+"/days-off/{id}", s.workspace(putDayOff))
	mux.HandleFunc("DELETE "+ws+"/days-off/{id}", s.workspace(deleteDayOff))
	mux.HandleFunc("GET "+ws+"/week", s.workspace(getWeek))
	mux.HandleFunc("GET "+ws+"/pending", s.workspace(getPending))
	mux.HandleFunc("GET "+ws+"/timetable", s.workspace(listSlots))
	mux.HandleFunc("POST "+ws+"/courses/{id}/timetable", s.workspace(createSlot))
	mux.HandleFunc("PUT "+ws+"/timetable/{id}", s.workspace(putSlot))
	mux.HandleFunc("DELETE "+ws+"/timetable/{id}", s.workspace(deleteSlot))
	mux.HandleFunc("GET "+ws+"/courses/{id}/lessons", s.workspace(listLessons))
	mux.HandleFunc("POST "+ws+"/courses/{id}/lessons", s.workspace(createLesson))
	mux.HandleFunc("GET "+ws+"/courses/{id}/plans", s.workspace(listPlans))
	mux.HandleFunc("PUT "+ws+"/courses/{id}/plans/{day}/{time}", s.workspace(putPlan))
	mux.HandleFunc("DELETE "+ws+"/courses/{id}/plans/{day}/{time}", s.workspace(deletePlan))
	mux.HandleFunc("GET "+ws+"/exams", s.workspace(myExams))
	mux.HandleFunc("GET "+ws+"/courses/{id}/exams", s.workspace(listExams))
	mux.HandleFunc("PUT "+ws+"/courses/{id}/exams/{exam}", s.workspace(putExam))
	mux.HandleFunc("GET "+ws+"/exams/{id}", s.workspace(getExam))
	mux.HandleFunc("DELETE "+ws+"/exams/{id}", s.workspace(deleteExam))
	mux.HandleFunc("PUT "+ws+"/exams/{id}/grades", s.workspace(gradeExam))
	mux.HandleFunc("GET "+ws+"/exams/{id}/{file}", s.workspace(downloadExam))
	mux.HandleFunc("GET "+ws+"/courses/{id}/reports/{term}", s.workspace(listReports))
	mux.HandleFunc("PUT "+ws+"/courses/{id}/reports/{term}/{student}", s.workspace(putReport))
	mux.HandleFunc("GET "+ws+"/courses/{id}/reports/{term}/{file}", s.workspace(downloadReports))
	mux.HandleFunc("GET "+ws+"/courses/{id}/assessments", s.workspace(listAssessments))
	mux.HandleFunc("POST "+ws+"/courses/{id}/assessments", s.workspace(createAssessment))
	mux.HandleFunc("GET "+ws+"/courses/{id}/summary", s.workspace(courseSummary))
	mux.HandleFunc("GET "+ws+"/courses/{id}/scores", s.workspace(listScores))
	mux.HandleFunc("GET "+ws+"/courses/{id}/notes", s.workspace(countNotes))
	mux.HandleFunc("GET "+ws+"/students/{student}/notes", s.workspace(listNotes))
	mux.HandleFunc("PUT "+ws+"/students/{student}/notes/{id}", s.workspace(putNote))
	mux.HandleFunc("DELETE "+ws+"/students/{student}/notes/{id}", s.workspace(deleteNote))
	mux.HandleFunc("GET "+ws+"/lessons/{id}/attendance", s.workspace(getAttendance))
	mux.HandleFunc("PUT "+ws+"/lessons/{id}/attendance", s.workspace(putAttendance))
	mux.HandleFunc("DELETE "+ws+"/lessons/{id}/attendance", s.workspace(deleteAttendance))
	mux.HandleFunc("PUT "+ws+"/assessments/{id}/scores/{student}", s.workspace(putScore))
	mux.HandleFunc("DELETE "+ws+"/assessments/{id}/scores/{student}", s.workspace(deleteScore))

	mux.HandleFunc("GET "+ws+"/invites", s.workspace(listInvites))
	mux.HandleFunc("DELETE "+ws+"/invites/{id}", s.workspace(deleteInvite))
	mux.HandleFunc("GET "+ws+"/history", s.workspace(listHistory))
	mux.HandleFunc("PATCH "+ws+"/members/{user}", s.workspace(patchMember))
	mux.HandleFunc("DELETE "+ws+"/members/{user}", s.workspace(endMembership))
	mux.HandleFunc("PUT "+ws+"/terms/{year}", s.workspace(putTerms))
	mux.HandleFunc("PATCH "+ws+"/terms/{id}", s.workspace(patchTerm))
	mux.HandleFunc("DELETE "+ws+"/terms/{id}", s.workspace(deleteTerm))
	mux.HandleFunc("PATCH "+ws+"/classes/{id}", s.workspace(patchClass))
	mux.HandleFunc("DELETE "+ws+"/classes/{id}", s.workspace(deleteClass))
	mux.HandleFunc("PATCH "+ws+"/classes/{id}/students/{student}", s.workspace(patchEnrollment))
	mux.HandleFunc("POST "+ws+"/classes/{id}/students/{student}/transfer", s.workspace(transferStudent))
	mux.HandleFunc("PATCH "+ws+"/students/{id}", s.workspace(patchStudent))
	mux.HandleFunc("GET "+ws+"/students/{student}/records", s.workspace(studentRecords))
	mux.HandleFunc("DELETE "+ws+"/students/{id}", s.workspace(deleteStudent))
	mux.HandleFunc("PATCH "+ws+"/courses/{id}", s.workspace(patchCourse))
	mux.HandleFunc("DELETE "+ws+"/courses/{id}", s.workspace(deleteCourse))
	mux.HandleFunc("PATCH "+ws+"/lessons/{id}", s.workspace(patchLesson))
	mux.HandleFunc("DELETE "+ws+"/lessons/{id}", s.workspace(deleteLesson))
	mux.HandleFunc("PATCH "+ws+"/assessments/{id}", s.workspace(patchAssessment))
	mux.HandleFunc("DELETE "+ws+"/assessments/{id}", s.workspace(deleteAssessment))

	// Recusa escritas vindas de outros sites (CSRF).
	return s.logged(headers(http.NewCrossOriginProtection().Handler(mux)))
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	if err := s.pool.Ping(r.Context()); err != nil {
		http.Error(w, "banco indisponível", http.StatusServiceUnavailable)
		return
	}
	_, _ = w.Write([]byte("ok\n"))
}

func headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("Referrer-Policy", "no-referrer") // o link de login leva o token no URL
		h.Set("X-Content-Type-Options", "nosniff")
		r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		next.ServeHTTP(w, r)
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

// logged regista a rota, nunca o URL: sem tokens, IDs nem e-mails nos logs.
func (s *Server) logged(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start, sw := time.Now(), &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		s.log.Info("pedido", "route", r.Pattern, "status", sw.status, "ms", time.Since(start).Milliseconds())
	})
}

// request é um pedido autenticado, dentro da sua transação.
type request struct {
	*http.Request
	q    *store.Queries
	user pgtype.UUID
	role store.MemberRole // vazio fora de um espaço
	// after corre depois do commit (por exemplo, enviar um e-mail).
	after func() error
}

// handler devolve o corpo da resposta; nil = 204.
type handler func(*request) (any, error)

// created marca uma resposta 201.
type created struct{ body any }

type apiError struct {
	status  int
	message string
}

func (e apiError) Error() string { return e.message }

var (
	errNotFound  = apiError{http.StatusNotFound, "não encontrado"}
	errForbidden = apiError{http.StatusForbidden, "sem permissão"}
)

func invalid(message string) error { return apiError{http.StatusUnprocessableEntity, message} }

func (s *Server) user(h handler) http.HandlerFunc { return s.handle(h, false) }

func (s *Server) workspace(h handler) http.HandlerFunc { return s.handle(h, true) }

func (s *Server) handle(h handler, inWorkspace bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := s.run(r, h, inWorkspace)
		status := http.StatusOK
		switch b := body.(type) {
		case nil:
			status = http.StatusNoContent
		case created:
			status, body = http.StatusCreated, b.body
		}
		if err != nil {
			e := s.toAPIError(err)
			status, body = e.status, map[string]string{"error": e.message}
		}
		if body == nil {
			w.WriteHeader(status)
			return
		}
		if f, ok := body.(file); ok {
			w.Header().Set("Content-Type", f.contentType)
			w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": f.name})) // com acentos, se os houver
			_, _ = w.Write(f.data)                                                                                           // só falha se o cliente desligar
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(body) // só falha se o cliente desligar
	}
}

func (s *Server) run(r *http.Request, h handler, inWorkspace bool) (body any, err error) {
	user, err := s.sessionUser(r)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apiError{http.StatusUnauthorized, "sessão inválida ou expirada"}
	}
	if err != nil {
		return nil, err
	}
	req := &request{Request: r, user: user}
	workspace := ""
	if inWorkspace {
		id, err := req.id("ws")
		if err != nil {
			return nil, err
		}
		workspace = id.String()
	}
	err = pgx.BeginFunc(r.Context(), s.pool, func(tx pgx.Tx) error {
		req.q = store.New(tx)
		if err := req.q.SetContext(r.Context(), store.SetContextParams{UserID: user.String(), WorkspaceID: workspace}); err != nil {
			return err
		}
		if inWorkspace {
			// Quem não é membro recebe 404, como se o espaço não existisse.
			if req.role, err = req.q.MyRole(r.Context()); err != nil {
				return err
			}
		}
		body, err = h(req)
		return err
	})
	if err == nil && req.after != nil {
		err = req.after()
	}
	return body, err
}

func (s *Server) toAPIError(err error) apiError {
	var e apiError
	if errors.As(err, &e) {
		return e
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return errNotFound
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch {
		case pg.ConstraintName == "lessons_cancelled_or_taken":
			return apiError{http.StatusConflict, "uma aula com chamada feita não pode estar marcada como não dada"}
		case pg.Code == "42501": // RLS ou falta de grant
			return errForbidden
		case pg.Code == "23505", pg.Code == "23P01": // único; horário sobreposto
			return apiError{http.StatusConflict, "já existe"}
		case strings.HasPrefix(pg.Code, "23"), strings.HasPrefix(pg.Code, "22"):
			return apiError{http.StatusUnprocessableEntity, "dados inválidos"}
		}
		// Detail pode trazer valores das linhas; só o código e a mensagem vão para o log.
		s.log.Error("banco", "code", pg.Code, "msg", pg.Message)
	} else {
		s.log.Error("pedido falhou", "err", err)
	}
	return apiError{http.StatusInternalServerError, "erro interno"}
}

// id lê um UUID do caminho.
func (r *request) id(name string) (pgtype.UUID, error) {
	var id pgtype.UUID
	if err := id.Scan(r.PathValue(name)); err != nil {
		return id, errNotFound
	}
	return id, nil
}

// decode lê o corpo JSON e recusa campos desconhecidos.
func (r *request) decode(v any) error {
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return apiError{http.StatusBadRequest, "JSON inválido"}
	}
	return nil
}

// text apara e valida um texto obrigatório.
func text(field, s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 200 {
		return "", invalid(field + ": obrigatório, até 200 caracteres")
	}
	return s, nil
}
