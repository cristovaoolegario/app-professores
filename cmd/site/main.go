// O comando site escreve o site do GitHub Pages numa pasta.
package main

import (
	"fmt"
	"os"

	"app-professores/site"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "uso: site PASTA")
		os.Exit(2)
	}
	if err := site.Build(os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
