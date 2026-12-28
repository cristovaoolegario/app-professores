// Package site monta o site do GitHub Pages: a página de apresentação, a
// demonstração, que são as telas verdadeiras com alguns módulos trocados, e o
// ensaio do cartão-resposta.
package site

import (
	"bytes"
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"

	"app-professores/internal/web"
)

//go:embed cartao demo pagina
var files embed.FS

// A demonstração não pode falar com ninguém: a CSP não tem connect-src.
const head = `<meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'self'; style-src 'self'; font-src 'self'; img-src 'self'; base-uri 'none'; form-action 'none'">
<link rel="stylesheet" href="static/demo.css">
<script src="static/relogio.js"></script>
<script type="module" src="static/passeio.js"></script>
</head>`

// Build escreve o site em dir, que tem de estar vazio ou não existir.
func Build(dir string) error {
	if old, err := os.ReadDir(dir); err == nil && len(old) > 0 {
		return fmt.Errorf("%s não está vazio", dir)
	}
	app, err := fs.Sub(web.Files(), "static")
	if err != nil {
		return err
	}
	out := map[string][]byte{}
	for _, layer := range []struct {
		from    fs.FS
		dir, to string
	}{
		{files, "pagina", ""}, {files, "cartao", "cartao"}, {app, ".", "demo/static"}, {files, "demo", "demo/static"}, // os da demonstração ficam por cima
	} {
		entries, err := fs.ReadDir(layer.from, layer.dir)
		if err != nil {
			return err
		}
		for _, e := range entries {
			body, err := fs.ReadFile(layer.from, path.Join(layer.dir, e.Name()))
			if err != nil {
				return err
			}
			out[path.Join(layer.to, e.Name())] = body
		}
	}
	delete(out, "demo/static/app.webmanifest") // a demonstração não se instala
	page, err := demoPage()
	if err != nil {
		return err
	}
	out["demo/index.html"] = page

	for name, body := range out {
		name = filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(name), 0o750); err != nil {
			return err
		}
		if err := os.WriteFile(name, body, 0o600); err != nil {
			return err
		}
	}
	return nil
}

// demoPage é a casca do app com caminhos relativos e o que a demonstração junta.
func demoPage() ([]byte, error) {
	page, err := fs.ReadFile(web.Files(), "app.html")
	if err != nil {
		return nil, err
	}
	for _, change := range [][2]string{
		{`<link rel="manifest" href="/static/app.webmanifest">` + "\n", ""},
		{`"/static/`, `"static/`},
		{"<title>", `<meta name="robots" content="noindex">` + "\n<title>"},
		{"</head>", head},
	} {
		if !bytes.Contains(page, []byte(change[0])) {
			return nil, fmt.Errorf("app.html já não tem %q", change[0])
		}
		page = bytes.ReplaceAll(page, []byte(change[0]), []byte(change[1]))
	}
	return page, nil
}
