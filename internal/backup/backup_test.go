package backup

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestPrune(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2027, 3, 31, 3, 0, 0, 0, time.UTC)
	keep := []string{"copia-20270301T030000Z.dump.age", "copia-20270331T030000Z.dump.age", "copia-velha.dump.age", "outra.txt", partial + "agora"}
	for _, name := range append([]string{"copia-20270301T025959Z.dump.age", "copia-20260101T030000Z.dump.age", partial + "antiga"}, keep...) {
		file := filepath.Join(dir, name)
		if err := os.WriteFile(file, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		at := now
		if name != partial+"agora" {
			at = now.AddDate(-1, 0, 0) // só conta para as interrompidas
		}
		if err := os.Chtimes(file, at, at); err != nil {
			t.Fatal(err)
		}
	}
	if err := prune(dir, now.Add(-30*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range entries {
		got = append(got, e.Name())
	}
	slices.Sort(keep)
	if !slices.Equal(got, keep) {
		t.Errorf("ficaram %v", got)
	}
}

func TestSplitPassword(t *testing.T) {
	// Partido em dois: inteiro, os detetores de segredos tomam-no por verdadeiro.
	const at = "@servidor:5433/app?sslmode=verify-full"
	target, password, err := splitPassword("postgres://dono:s%40nha" + at)
	if err != nil || target != "postgres://dono"+at || password != "s@nha" {
		t.Errorf("%q %q %v", target, password, err)
	}
	for _, bad := range []string{"host=x password=segredo", "postgres://x/app?password=segredo", "postgres://a:segredo" + "@x:porta/"} {
		if _, _, err := splitPassword(bad); err == nil || strings.Contains(err.Error(), "segredo") {
			t.Errorf("%s: %v", bad, err)
		}
	}
}

func TestKeyIsNeverOverwritten(t *testing.T) {
	file := filepath.Join(t.TempDir(), "copias.key")
	public, err := NewKey(file)
	if err != nil || !strings.HasPrefix(public, "age1") {
		t.Fatal(public, err)
	}
	if _, err := NewKey(file); err == nil {
		t.Error("escreveu por cima da chave")
	}
}

// Uma cópia que falha não deixa ficheiros nem apaga as que há.
func TestCreateFails(t *testing.T) {
	dir := t.TempDir()
	public, err := NewKey(filepath.Join(t.TempDir(), "k"))
	if err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(dir, "copia-20200101T000000Z.dump.age")
	if err := os.WriteFile(old, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Create(context.Background(), "postgres://x@127.0.0.1:1/nada", dir, public, time.Hour, time.Now()); err == nil {
		t.Fatal("devia falhar")
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("ficaram %v", entries)
	}
}
