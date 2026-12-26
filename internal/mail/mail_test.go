package mail

import (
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
