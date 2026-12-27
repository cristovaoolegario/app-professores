package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"time"

	"app-professores/internal/backup"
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
	file, err := backup.Create(ctx, url, *dir, public, time.Duration(*days)*24*time.Hour, time.Now())
	if file != "" {
		fmt.Println("cópia feita:", file)
	}
	return err
}

func restoreBackup(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("restore", flag.ContinueOnError)
	file := flags.String("file", "", "cópia a repor")
	key := flags.String("key", "", "ficheiro da chave privada")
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
	if err := backup.Restore(ctx, url, *file, *key); err != nil {
		return err
	}
	fmt.Println("cópia reposta. Falta correr migrate, com APP_DB_PASSWORD, e apagar de novo as contas e os alunos apagados depois desta cópia.")
	return nil
}
