#!/usr/bin/env bash
# Formatação, vet, testes com -race e cobertura mínima das regras de negócio.
set -euo pipefail
cd "$(dirname "$0")/.."

unformatted=$(gofmt -l .)
if [ -n "$unformatted" ]; then echo "gofmt: $unformatted" >&2; exit 1; fi
go vet -tags e2e ./...
go test -race ./...

profile=$(mktemp); trap 'rm -f "$profile"' EXIT
go test -coverprofile="$profile" ./internal/rules >/dev/null
total=$(go tool cover -func="$profile" | awk '/^total:/ {sub("%","",$3); print $3}')
echo "cobertura de internal/rules: ${total}% (mínimo 90%)"
awk -v t="$total" 'BEGIN { exit !(t >= 90) }'
