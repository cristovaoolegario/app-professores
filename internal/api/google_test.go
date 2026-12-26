package api

import (
	"testing"
	"time"
)

func TestGoogleClaimsCheck(t *testing.T) {
	now := time.Unix(1000, 0)
	valid := googleClaims{Issuer: "https://accounts.google.com", Audience: "app", Subject: "1", Expires: 1001, Nonce: "n"}
	if err := valid.check("app", "n", now); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*googleClaims){
		"emissor":    func(c *googleClaims) { c.Issuer = "https://outro.exemplo" },
		"aplicação":  func(c *googleClaims) { c.Audience = "outra" },
		"expirado":   func(c *googleClaims) { c.Expires = 1000 },
		"nonce":      func(c *googleClaims) { c.Nonce = "" },
		"utilizador": func(c *googleClaims) { c.Subject = "" },
	} {
		c := valid
		change(&c)
		if c.check("app", "n", now) == nil {
			t.Errorf("%s: devia ser recusado", name)
		}
	}
}

func TestGoogleTrustedEmail(t *testing.T) {
	for _, tt := range []struct {
		c    googleClaims
		want string
	}{
		{googleClaims{Email: "Ana@Gmail.com", EmailVerified: true}, "ana@gmail.com"},
		{googleClaims{Email: "ana@escola.exemplo", EmailVerified: true, HostedDomain: "escola.exemplo"}, "ana@escola.exemplo"},
		{googleClaims{Email: "ana@escola.exemplo", EmailVerified: true}, ""},
		{googleClaims{Email: "ana@gmail.com"}, ""},
		{googleClaims{Email: "ana@gmail.com.exemplo", EmailVerified: true}, ""},
		{googleClaims{EmailVerified: true, HostedDomain: "escola.exemplo"}, ""},
	} {
		if got := tt.c.trustedEmail(); got != tt.want {
			t.Errorf("%+v: %q, esperava %q", tt.c, got, tt.want)
		}
	}
}
