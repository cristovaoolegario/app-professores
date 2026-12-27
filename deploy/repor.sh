#!/usr/bin/env bash
# Põe uma cópia no lugar do banco atual: repor.sh COPIA CHAVE_PRIVADA
# O banco atual não se apaga: muda de nome, e volta ao lugar se a reposição falhar.
set -euo pipefail
copia="$(realpath -e "${1:?uso: repor.sh COPIA CHAVE_PRIVADA}")"
chave="$(realpath -e "${2:?uso: repor.sh COPIA CHAVE_PRIVADA}")"
for f in "$copia" "$chave"; do
  [ -r "$f" ] || { echo "Sem permissão para ler $f." >&2; exit 1; } # antes de parar o app
done
cd "$(dirname "$0")"

sql() { docker compose exec -T db psql -XAtq -U postgres -d postgres -v ON_ERROR_STOP=1 -c "$1"; }
antes="app_antes_$(date -u +%Y%m%d%H%M%S)"

docker compose up --detach --wait db
voltar() {
  echo "A reposição falhou. Volta tudo ao que estava." >&2
  if [ "$(sql "select count(*) from pg_database where datname = '$antes'")" = 1 ]; then
    sql "drop database if exists app with (force)"
    sql "alter database $antes rename to app"
  fi
  docker compose up --detach --wait
}
trap voltar EXIT
docker compose stop caddy app copias
sql "alter database app rename to $antes"
sql "create database app"
# A chave entra pela entrada padrão e nunca fica no contentor.
docker compose run --rm --no-deps -T --user "$(stat -c %u:%g "$copia")" --volume "$copia:/copia:ro" \
  copias api restore -file /copia -key - <"$chave"
docker compose run --rm --no-deps migrar
trap - EXIT
docker compose up --detach --wait
echo
echo "Reposto. O banco de antes ficou guardado como $antes. Depois de conferir, apague-o:"
echo "  docker compose exec db dropdb -U postgres $antes"
echo "Apague também a chave privada deste servidor."
