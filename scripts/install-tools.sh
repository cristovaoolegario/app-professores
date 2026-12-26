#!/usr/bin/env bash
# Instala as ferramentas do pipeline em versões fixas, conferindo o SHA-256.
# Uso: scripts/install-tools.sh <pasta-destino> <ferramenta>...
# O Dependabot não atualiza este ficheiro: mudar versão e hash à mão.
set -euo pipefail

dest=$(mkdir -p "$1" && cd "$1" && pwd); shift
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT

fetch() { # repo tag ficheiro sha256
  curl -fsSL --retry 3 -o "$tmp/$3" "https://github.com/$1/releases/download/$2/$3"
  echo "$4  $tmp/$3" | sha256sum -c - >/dev/null
}

for tool in "$@"; do
  case "$tool" in
    golangci-lint)
      f=golangci-lint-2.16.0-linux-amd64.tar.gz
      fetch golangci/golangci-lint v2.16.0 $f 9bb2f6f4a1d527a30f4dbf185efcb6435e86578f3bef62eb0a476467ca15e758
      tar -xzf "$tmp/$f" -C "$dest" --strip-components=1 "${f%.tar.gz}/golangci-lint" ;;
    gosec)
      f=gosec_2.31.0_linux_amd64.tar.gz
      fetch securego/gosec v2.31.0 $f 2b7a0a078ae4a524459181d8eec8fb993a171c6038ffc9c0b3e8d2223f0e5cf0
      tar -xzf "$tmp/$f" -C "$dest" gosec ;;
    gitleaks)
      f=gitleaks_8.30.1_linux_x64.tar.gz
      fetch gitleaks/gitleaks v8.30.1 $f 551f6fc83ea457d62a0d98237cbad105af8d557003051f41f3e7ca7b3f2470eb
      tar -xzf "$tmp/$f" -C "$dest" gitleaks ;;
    trufflehog)
      f=trufflehog_3.101.0_linux_amd64.tar.gz
      fetch trufflesecurity/trufflehog v3.101.0 $f 6e23e5a51c4be627243c31300c3b00f0aa8582d8de691c6be1d0a0b4e4108b67
      tar -xzf "$tmp/$f" -C "$dest" trufflehog ;;
    trivy)
      f=trivy_0.77.0_Linux-64bit.tar.gz
      fetch aquasecurity/trivy v0.77.0 $f c9504e6ff8184b91e8e7266c84ad8538f76347f1e5488e07cb083855883cd9a6
      tar -xzf "$tmp/$f" -C "$dest" trivy ;;
    sqlc)
      f=sqlc_1.32.0_linux_amd64.tar.gz
      fetch sqlc-dev/sqlc v1.32.0 $f 5e7d5d0b13627b92b57f742a7ffeec3bcbf55ffbd99d7df3b70db4a38546fd91
      tar -xzf "$tmp/$f" -C "$dest" sqlc ;;
    *) echo "ferramenta desconhecida: $tool" >&2; exit 1 ;;
  esac
done
