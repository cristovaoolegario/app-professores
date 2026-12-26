package mail

import (
	"bufio"
	"fmt"
	"net"
	"strings"
	"testing"
)

func TestParseAddress(t *testing.T) {
	if _, err := ParseAddress("ana@exemplo.com"); err != nil {
		t.Error(err)
	}
	for _, s := range []string{
		"", "ana", "Ana <ana@exemplo.com>", "<ana@exemplo.com>", " ana@exemplo.com",
		"ana@exemplo.com\r\nBcc: x@exemplo.com", "a@exemplo.com,b@exemplo.com",
		strings.Repeat("a", 250) + "@exemplo.com",
	} {
		if _, err := ParseAddress(s); err == nil {
			t.Errorf("aceitou %q", s)
		}
	}
}

func TestMessageHeadersCannotBeInjected(t *testing.T) {
	b, err := Sender{From: "app@exemplo.com"}.message("ana@exemplo.com", "Olá\r\nBcc: x@exemplo.com", "corpo")
	if err != nil {
		t.Fatal(err)
	}
	head, _, _ := strings.Cut(string(b), "\r\n\r\n")
	if strings.Contains(head, "\nBcc:") {
		t.Errorf("cabeçalho injetado:\n%s", head)
	}
}

// Um servidor que recusa o destinatário e repete o endereço na resposta.
func TestSendHidesAddress(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	go func() {
		conn, err := l.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		_, _ = fmt.Fprint(conn, "220 teste\r\n")
		for in := bufio.NewScanner(conn); in.Scan(); {
			reply := "250 ok"
			if strings.HasPrefix(in.Text(), "RCPT") {
				reply = "550 <ana@exemplo.com> não existe"
			}
			_, _ = fmt.Fprint(conn, reply+"\r\n")
		}
	}()
	err = Sender{Addr: l.Addr().String(), From: "app@exemplo.com"}.Send(t.Context(), "ana@exemplo.com", "Oi", "Oi")
	if err == nil || strings.Contains(err.Error(), "ana") || !strings.Contains(err.Error(), "550") {
		t.Errorf("erro: %v", err)
	}
}
