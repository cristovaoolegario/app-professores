#!/usr/bin/env bash
# Diz se, desde o commit dado, mudou alguma coisa de que depende a leitura dos cartões.
# Sem commit com que comparar (à segunda-feira, por exemplo), diz que sim.
set -euo pipefail
base=${1:-}
if git cat-file -e "${base:-nenhum}^{commit}" 2>/dev/null &&
  git diff --quiet "$base...HEAD" -- site/cartao e2e/leitor go.mod scripts/leitor-mudou.sh .github/workflows/ci.yml; then
  echo "leitor=nao"
else
  echo "leitor=sim"
fi
