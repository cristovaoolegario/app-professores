package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"
	_ "time/tzdata" // a imagem do servidor não traz os fusos

	"app-professores/internal/backup"
	"app-professores/internal/mail"
)

func backupKey(args []string) error {
	flags := flag.NewFlagSet("backup-key", flag.ContinueOnError)
	out := flags.String("out", "", "ficheiro novo para a chave privada")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *out == "" {
		return errors.New("falta -out")
	}
	public, err := backup.NewKey(*out)
	if err != nil {
		return err
	}
	fmt.Printf("BACKUP_PUBLIC_KEY=%s\nA chave privada está em %s. Guarde-a fora do servidor: sem ela, nenhuma cópia se abre.\n", public, *out)
	return nil
}

func createBackup(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("backup", flag.ContinueOnError)
	dir := flags.String("dir", "", "pasta das cópias")
	days := flags.Int("days", 30, "dias que as cópias ficam; o aviso de privacidade diz 30")
	daily := flags.String("daily", "", "fica a correr e faz uma cópia por dia a esta hora de Brasília, como 03:30")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *dir == "" || *days < 1 {
		return errors.New("falta -dir, ou -days é menor que 1")
	}
	url, err := required("ADMIN_DATABASE_URL")
	if err != nil {
		return err
	}
	public, err := required("BACKUP_PUBLIC_KEY")
	if err != nil {
		return err
	}
	create := func(ctx context.Context) error {
		file, err := backup.Create(ctx, url, *dir, public, time.Duration(*days)*24*time.Hour, time.Now())
		if file != "" {
			fmt.Println("cópia feita:", file)
		}
		return err
	}
	if *daily == "" {
		return create(ctx)
	}
	return backupDaily(ctx, *dir, *daily, create)
}

func restoreBackup(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("restore", flag.ContinueOnError)
	file := flags.String("file", "", "cópia a repor")
	key := flags.String("key", "", "ficheiro da chave privada, ou - para a ler da entrada padrão")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *file == "" || *key == "" {
		return errors.New("falta -file ou -key")
	}
	url, err := required("ADMIN_DATABASE_URL")
	if err != nil {
		return err
	}
	var private []byte
	if *key == "-" {
		private, err = io.ReadAll(os.Stdin)
	} else {
		private, err = os.ReadFile(*key)
	}
	if err != nil {
		return err
	}
	if err := backup.Restore(ctx, url, *file, private); err != nil {
		return err
	}
	fmt.Println("cópia reposta. Falta correr migrate, com APP_DB_PASSWORD, e apagar de novo as contas e os alunos apagados depois desta cópia.")
	return nil
}

// backupDaily só para com o processo. As falhas vão para o log e, se houver
// ALERT_EMAIL, por e-mail.
func backupDaily(ctx context.Context, dir, hour string, create func(context.Context) error) error {
	at, err := time.Parse("15:04", hour)
	if err != nil {
		return errors.New("-daily: use uma hora como 03:30")
	}
	zone, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		return err
	}
	latest, err := backup.Latest(dir)
	if err != nil {
		return err
	}
	to := os.Getenv("ALERT_EMAIL")
	if to != "" {
		if to, err = mail.ParseAddress(to); err != nil {
			return fmt.Errorf("ALERT_EMAIL: %w", err)
		}
	}
	d := backup.Daily{
		At: time.Duration(at.Hour())*time.Hour + time.Duration(at.Minute())*time.Minute, Zone: zone,
		Create: func(ctx context.Context) error {
			err := create(ctx)
			if err != nil {
				fmt.Fprintln(os.Stderr, "a cópia falhou:", err)
			}
			return err
		},
		Alert: func(ctx context.Context, failure error) {
			if to == "" {
				return
			}
			cfg := config()
			body := fmt.Sprintf("A cópia de segurança de %s falhou:\n\n%v\n\nO servidor tenta de novo de hora a hora. Enquanto falhar, só avisa uma vez por dia.\n", cfg.AppURL, failure)
			if err := cfg.Mail.Send(ctx, to, "A cópia de segurança falhou", body); err != nil {
				fmt.Fprintln(os.Stderr, "não foi possível avisar por e-mail:", err)
			}
		},
	}
	if err := d.Run(ctx, latest); !errors.Is(err, context.Canceled) {
		return err
	}
	return nil // mandaram parar
}

// checkBackup falha se a última cópia já devia ter sido substituída.
func checkBackup(args []string) error {
	flags := flag.NewFlagSet("backup-check", flag.ContinueOnError)
	dir := flags.String("dir", "", "pasta das cópias")
	if err := flags.Parse(args); err != nil {
		return err
	}
	latest, err := backup.Latest(*dir)
	if err != nil {
		return err
	}
	if time.Since(latest) > 26*time.Hour {
		return errors.New("não há uma cópia das últimas 26 horas")
	}
	fmt.Println("última cópia:", latest.Format(time.RFC3339))
	return nil
}
