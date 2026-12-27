// Comando api: servidor HTTP, migrações, criação de escolas e cópias de segurança.
package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib" // driver "pgx" para o goose
	"github.com/pressly/goose/v3"

	"app-professores/db"
	"app-professores/internal/api"
	"app-professores/internal/mail"
	"app-professores/internal/web"
)

const usage = `uso: api <comando>
  serve                                  servidor HTTP
  migrate                                aplica as migrações
  create-school -name NOME -admin EMAIL  cria uma escola e convida o admin
  backup-key -out FICHEIRO               cria o par de chaves das cópias de segurança
  backup -dir PASTA [-days 30]           faz uma cópia cifrada e apaga as mais antigas
  backup -dir PASTA -daily 03:30         fica a correr e faz uma por dia
  backup-check -dir PASTA                falha se não houver uma cópia recente
  restore -file COPIA -key FICHEIRO      repõe uma cópia num banco vazio`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "erro:", err)
		stop()
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	switch args[0] {
	case "serve":
		return serve(ctx)
	case "migrate":
		return migrate(ctx)
	case "create-school":
		return createSchool(ctx, args[1:])
	case "backup-key":
		return backupKey(args[1:])
	case "backup":
		return createBackup(ctx, args[1:])
	case "backup-check":
		return checkBackup(args[1:])
	case "restore":
		return restoreBackup(ctx, args[1:])
	}
	return errors.New(usage)
}

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

func required(name string) (string, error) {
	v := os.Getenv(name)
	if v == "" {
		return "", fmt.Errorf("falta a variável %s", name)
	}
	return v, nil
}

// config usa por defeito a API e o Mailpit locais.
func config() api.Config {
	appURL := strings.TrimSuffix(env("APP_URL", "http://localhost:8080"), "/")
	return api.Config{AppURL: appURL, Mail: mail.Sender{
		Addr: env("SMTP_ADDR", "localhost:1025"), From: env("MAIL_FROM", "app@localhost.test"),
		User: os.Getenv("SMTP_USER"), Password: os.Getenv("SMTP_PASSWORD"),
		RequireTLS: strings.HasPrefix(appURL, "https://"),
	}}
}

// google liga o login com Google se houver credenciais. GOOGLE_FAKE_URL troca a
// Google por um servidor de testes e só é aceite sem HTTPS.
func google(appURL string) (api.Google, error) {
	g := api.Google{ // #nosec G101 -- endereços públicos; as credenciais vêm do ambiente
		ClientID: os.Getenv("GOOGLE_CLIENT_ID"), ClientSecret: os.Getenv("GOOGLE_CLIENT_SECRET"),
		AuthURL:  "https://accounts.google.com/o/oauth2/v2/auth",
		TokenURL: "https://oauth2.googleapis.com/token",
	}
	if (g.ClientID == "") != (g.ClientSecret == "") {
		return g, errors.New("GOOGLE_CLIENT_ID e GOOGLE_CLIENT_SECRET vão sempre juntos")
	}
	if fake := os.Getenv("GOOGLE_FAKE_URL"); fake != "" {
		if strings.HasPrefix(appURL, "https://") {
			return g, errors.New("GOOGLE_FAKE_URL é só para testes locais")
		}
		g.AuthURL, g.TokenURL = fake+"/auth", fake+"/token"
	}
	return g, nil
}

func serve(ctx context.Context) error {
	url, err := required("DATABASE_URL")
	if err != nil {
		return err
	}
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return err
	}
	defer pool.Close()
	// Como dono das tabelas a RLS não se aplica e todos veriam tudo.
	var isolated bool
	if err := pool.QueryRow(ctx, "select row_security_active('students')").Scan(&isolated); err != nil {
		return err
	}
	if !isolated {
		return errors.New("DATABASE_URL tem de usar app_user, não o dono das tabelas")
	}

	cfg := config()
	if cfg.Google, err = google(cfg.AppURL); err != nil {
		return err
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg.BehindProxy = os.Getenv("BEHIND_PROXY") == "true"
	cfg.Privacy = web.PrivacyPage{Responsible: os.Getenv("PRIVACY_RESPONSIBLE"), Contact: os.Getenv("PRIVACY_CONTACT")}
	if cfg.Privacy.Responsible == "" || cfg.Privacy.Contact == "" {
		log.Warn("aviso de privacidade por preencher: PRIVACY_RESPONSIBLE e PRIVACY_CONTACT")
	}
	srv := &http.Server{
		Addr: env("ADDR", "127.0.0.1:8080"), Handler: api.New(pool, cfg, log),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second,
		WriteTimeout: 30 * time.Second, IdleTimeout: 2 * time.Minute,
	}
	failed := make(chan error, 1)
	go func() { failed <- srv.ListenAndServe() }()
	log.Info("a ouvir", "addr", srv.Addr)
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
		done, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
		defer cancel()
		return srv.Shutdown(done)
	}
}

func migrate(ctx context.Context) (err error) {
	url, err := required("ADMIN_DATABASE_URL")
	if err != nil {
		return err
	}
	conn, err := sql.Open("pgx", url)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, conn.Close()) }()
	files, err := fs.Sub(db.Migrations, "migrations")
	if err != nil {
		return err
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, conn, files)
	if err != nil {
		return err
	}
	results, err := provider.Up(ctx)
	for _, r := range results {
		fmt.Println(r)
	}
	if err != nil {
		return err
	}
	// As migrações criam app_user sem login; a senha vem do ambiente.
	password := os.Getenv("APP_DB_PASSWORD")
	if password == "" {
		return nil
	}
	var stmt string
	if err := conn.QueryRowContext(ctx,
		"select format('alter role app_user login password %L', $1::text)", password).Scan(&stmt); err != nil {
		return err
	}
	_, err = conn.ExecContext(ctx, stmt)
	return err
}

func createSchool(ctx context.Context, args []string) (err error) {
	flags := flag.NewFlagSet("create-school", flag.ContinueOnError)
	name := flags.String("name", "", "nome da escola")
	admin := flags.String("admin", "", "e-mail do admin")
	if err := flags.Parse(args); err != nil {
		return err
	}
	email, err := mail.ParseAddress(strings.ToLower(*admin))
	if err != nil {
		return err
	}
	if strings.TrimSpace(*name) == "" {
		return errors.New("falta -name")
	}
	url, err := required("ADMIN_DATABASE_URL")
	if err != nil {
		return err
	}
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, conn.Close(context.WithoutCancel(ctx))) }()
	var id string
	if err := conn.QueryRow(ctx, `
		with w as (insert into workspaces (kind, name) values ('school', $1) returning id)
		insert into invites (workspace_id, email, role) select id, $2, 'admin' from w
		returning workspace_id::text`, *name, email).Scan(&id); err != nil {
		return err
	}
	fmt.Println("escola criada:", id)
	return api.SendInvite(ctx, config(), email, *name)
}
