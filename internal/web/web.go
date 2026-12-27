// Package web serve as telas: a entrada é HTML do servidor, sem JavaScript; as
// outras são uma casca que os módulos em static preenchem com a API.
package web

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"html/template"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
	"time"
)

//go:embed static *.html sw.js
var files embed.FS

// Files são as telas, para montar a demonstração.
func Files() fs.FS { return files }

var pages = template.Must(template.ParseFS(files, "*.html"))

// O que cada página pode carregar: só ficheiros nossos, sem código nem estilos
// dentro do HTML.
const (
	loginPolicy = "default-src 'none'; style-src 'self'; font-src 'self'; img-src 'self'; manifest-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'"
	appPolicy   = loginPolicy + "; script-src 'self'; connect-src 'self'"
)

// LoginPage é um dos três estados da entrada: confirmar (Token), só um aviso
// (Notice) ou o formulário, com ou sem erro.
type LoginPage struct {
	Token  string
	Notice string
	Error  string
	Email  string
	Google bool
}

// Login escreve a página de entrada.
func Login(w http.ResponseWriter, status int, p LoginPage) {
	render(w, status, "entrar.html", loginPolicy, p)
}

// App escreve a casca das telas.
func App(w http.ResponseWriter, _ *http.Request) {
	render(w, http.StatusOK, "app.html", appPolicy, nil)
}

// PrivacyPage é o que o aviso de privacidade não pode ter no código, que é
// público. Vazio aparece como "a preencher".
type PrivacyPage struct {
	Responsible string
	Contact     string
}

// Privacy escreve o aviso de privacidade, aberto a quem não tem conta.
func Privacy(p PrivacyPage) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		render(w, http.StatusOK, "privacidade.html", loginPolicy, p)
	}
}

func render(w http.ResponseWriter, status int, name, policy string, data any) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", policy)
	w.WriteHeader(status)
	_ = pages.ExecuteTemplate(w, name, data) // só falha se o cliente desligar
}

type asset struct {
	body []byte
	mime string
	etag string
}

// Static serve static/. O navegador guarda os ficheiros, mas pergunta sempre se
// mudaram: uma versão nova da API nunca fica com telas antigas.
func Static() http.HandlerFunc {
	assets := map[string]asset{}
	entries, err := fs.ReadDir(files, "static")
	if err != nil {
		panic(err) // a pasta vai dentro do binário
	}
	types := map[string]string{".css": "text/css; charset=utf-8", ".js": "text/javascript; charset=utf-8", ".woff2": "font/woff2",
		".svg": "image/svg+xml", ".png": "image/png", ".webmanifest": "application/manifest+json"}
	for _, e := range entries {
		body, err := fs.ReadFile(files, "static/"+e.Name())
		if err != nil {
			panic(err)
		}
		sum := sha256.Sum256(body)
		// Tipos fixos: no Windows, mime lê o registo e pode devolver outros.
		kind := types[path.Ext(e.Name())]
		if kind == "" {
			kind = mime.TypeByExtension(path.Ext(e.Name()))
		}
		assets[e.Name()] = asset{body, kind, `"` + hex.EncodeToString(sum[:8]) + `"`}
	}
	return func(w http.ResponseWriter, r *http.Request) {
		a, ok := assets[r.PathValue("file")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		h := w.Header()
		h.Set("Content-Type", a.mime)
		h.Set("ETag", a.etag)
		h.Set("Cache-Control", "no-cache")
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(a.body))
	}
}

// Worker serve o service worker com a lista do que ele guarda e uma versão, que
// muda quando muda qualquer ficheiro.
func Worker() http.HandlerFunc {
	sum := sha256.New()
	names := []string{}
	err := fs.WalkDir(files, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		body, err := fs.ReadFile(files, name)
		_, _ = sum.Write(body) // nunca falha
		if strings.HasPrefix(name, "static/") {
			names = append(names, "/"+name)
		}
		return err
	})
	if err != nil {
		panic(err) // os ficheiros vão dentro do binário
	}
	source, err := fs.ReadFile(files, "sw.js")
	if err != nil {
		panic(err)
	}
	list, err := json.Marshal(names)
	if err != nil {
		panic(err)
	}
	body := []byte(strings.NewReplacer("app-VERSION", "app-"+hex.EncodeToString(sum.Sum(nil)[:8]), "= FILES", "= "+string(list)).Replace(string(source)))
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(body)
	}
}
