// Package backup faz cópias cifradas do banco e repõe-nas. Usa pg_dump e
// pg_restore, da mesma versão do servidor ou mais recentes, e cifra com age: quem
// faz a cópia só tem a chave pública, por isso não consegue ler nenhuma.
package backup

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"filippo.io/age"
	"github.com/jackc/pgx/v5"
)

const (
	prefix  = "copia-"
	suffix  = ".dump.age"
	stamp   = "20060102T150405Z"
	partial = ".incompleta-" // enquanto se escreve
)

// NewKey grava a chave privada num ficheiro novo e devolve a pública.
func NewKey(file string) (public string, err error) {
	id, err := age.GenerateHybridIdentity()
	if err != nil {
		return "", err
	}
	f, err := os.OpenFile(filepath.Clean(file), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) // nunca por cima de outra
	if err != nil {
		return "", err
	}
	_, err = fmt.Fprintln(f, id)
	return id.Recipient().String(), errors.Join(err, f.Sync(), f.Close())
}

// Create grava uma cópia em dir e apaga as que têm mais do que keep. Sessões e
// links de entrada ficam de fora: repostos, abririam portas já fechadas.
func Create(ctx context.Context, dbURL, dir, public string, keep time.Duration, now time.Time) (file string, err error) {
	to, err := age.ParseHybridRecipient(public)
	if err != nil {
		return "", errors.New("chave pública inválida")
	}
	f, err := os.CreateTemp(dir, partial+"*") // 0600
	if err != nil {
		return "", err
	}
	defer func() {
		if err != nil {
			_ = f.Close() // pode já estar fechado
			err = errors.Join(err, os.Remove(f.Name()))
		}
	}()
	out, err := age.Encrypt(f, to)
	if err != nil {
		return "", err
	}
	if err := run(ctx, dbURL, nil, out, "pg_dump", "--format=custom", "--no-owner",
		"--exclude-table-data=public.sessions", "--exclude-table-data=public.login_tokens"); err != nil {
		return "", err
	}
	if err := errors.Join(out.Close(), f.Sync(), f.Close()); err != nil {
		return "", err
	}
	file = filepath.Join(dir, prefix+now.UTC().Format(stamp)+suffix)
	if err := os.Rename(f.Name(), file); err != nil {
		return "", err
	}
	// Só depois de haver uma cópia nova. Se falhar, a nova fica na mesma.
	if err := prune(dir, now.Add(-keep)); err != nil {
		return file, fmt.Errorf("a cópia está feita, mas não foi possível apagar as antigas: %w", err)
	}
	return file, nil
}

// prune apaga as cópias anteriores a limit, pela data no nome, e os restos de
// cópias interrompidas. Não toca em mais nada na pasta.
func prune(dir string, limit time.Time) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var failed error
	for _, e := range entries {
		at, err := time.Parse(prefix+stamp+suffix, e.Name())
		if strings.HasPrefix(e.Name(), partial) {
			var info os.FileInfo
			if info, err = e.Info(); err == nil {
				at = info.ModTime()
			}
		}
		if err == nil && e.Type().IsRegular() && at.Before(limit) {
			failed = errors.Join(failed, os.Remove(filepath.Join(dir, e.Name())))
		}
	}
	return failed
}

// Restore repõe uma cópia num banco vazio: tudo ou nada. key é a chave privada.
func Restore(ctx context.Context, dbURL, file string, key []byte) error {
	id, err := age.ParseHybridIdentity(strings.TrimSpace(string(key)))
	if err != nil {
		return errors.New("chave privada inválida")
	}
	// Lê a cópia toda antes de tocar no banco: uma cópia cortada ou alterada só se
	// descobre no fim.
	if err := decrypt(file, id, func(r io.Reader) error {
		_, err := io.Copy(io.Discard, r)
		return err
	}); err != nil {
		return fmt.Errorf("não foi possível ler a cópia: %w", err)
	}
	if err := prepare(ctx, dbURL); err != nil {
		return err
	}
	return decrypt(file, id, func(r io.Reader) error {
		return run(ctx, dbURL, r, nil, "pg_restore", "--no-owner", "--single-transaction", "--exit-on-error")
	})
}

func decrypt(file string, id age.Identity, use func(io.Reader) error) (err error) {
	f, err := os.Open(filepath.Clean(file))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	r, err := age.Decrypt(f, id)
	if err != nil {
		return err
	}
	return use(r)
}

// prepare recusa um banco com tabelas e cria app_user, que é do servidor e não
// vai na cópia. A senha dele define-se depois, com migrate.
func prepare(ctx context.Context, dbURL string) (err error) {
	conn, err := pgx.Connect(ctx, dbURL)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, conn.Close(context.WithoutCancel(ctx))) }()
	var used bool
	if err := conn.QueryRow(ctx, "select exists (select 1 from pg_tables where schemaname = 'public')").Scan(&used); err != nil {
		return err
	}
	if used {
		return errors.New("o banco já tem tabelas; a reposição só se faz num banco vazio")
	}
	_, err = conn.Exec(ctx, `do $$ begin
		if not exists (select 1 from pg_roles where rolname = 'app_user') then create role app_user nologin; end if;
	end $$`)
	return err
}

// run corre um programa do Postgres. A senha vai no ambiente: nos argumentos,
// qualquer utilizador da máquina a via.
func run(ctx context.Context, dbURL string, in io.Reader, out io.Writer, name string, args ...string) error {
	target, password, err := splitPassword(dbURL)
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, name, append(args, "--dbname="+target)...) // #nosec G204 -- nomes fixos; o URL é da configuração
	cmd.Env = os.Environ()
	if password != "" {
		cmd.Env = append(cmd.Env, "PGPASSWORD="+password)
	}
	var problem bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = in, out, &problem
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %w: %s", name, err, strings.TrimSpace(problem.String()))
	}
	return nil
}

func splitPassword(dbURL string) (target, password string, err error) {
	u, err := url.Parse(dbURL)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") || u.Query().Has("password") {
		return "", "", errors.New("o endereço do banco tem de ser um URL postgres://, com a senha antes do servidor") // sem mostrar o que veio
	}
	password, _ = u.User.Password()
	if u.User != nil {
		u.User = url.User(u.User.Username())
	}
	return u.String(), password, nil
}

// Latest devolve a data da cópia mais recente de dir; zero se não houver.
func Latest(dir string) (latest time.Time, err error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return latest, err
	}
	for _, e := range entries {
		if at, err := time.Parse(prefix+stamp+suffix, e.Name()); err == nil && e.Type().IsRegular() && at.After(latest) {
			latest = at
		}
	}
	return latest, nil
}
