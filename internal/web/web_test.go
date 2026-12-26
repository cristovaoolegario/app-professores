package web

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPrivacy(t *testing.T) {
	get := func(p PrivacyPage) string {
		w := httptest.NewRecorder()
		Privacy(p)(w, httptest.NewRequest("GET", "/privacidade", nil))
		return w.Body.String()
	}
	empty, full := get(PrivacyPage{}), get(PrivacyPage{Responsible: "Escola <Exemplo>", Contact: "privacidade@exemplo.com"})
	if a, b := strings.Count(empty, "<mark>"), strings.Count(full, "<mark>"); a-b != 2 {
		t.Errorf("por preencher: %d sem dados, %d com dados", a, b)
	}
	for _, want := range []string{"<strong>Escola &lt;Exemplo&gt;</strong>", "<strong>privacidade@exemplo.com</strong>"} {
		if !strings.Contains(full, want) {
			t.Errorf("falta %s", want)
		}
	}
}
