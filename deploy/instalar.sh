#!/usr/bin/env bash
# Instala o app neste servidor e, corrido de novo, atualiza-o. Antes de atualizar
# faz uma cópia do banco.
set -euo pipefail
cd "$(dirname "$0")"

if [ ! -f .env ]; then
  umask 077
  senha() { od -An -N24 -tx1 /dev/urandom | tr -d ' \n'; }
  sed -e "s/^POSTGRES_PASSWORD=$/&$(senha)/" -e "s/^APP_DB_PASSWORD=$/&$(senha)/" exemplo.env >.env.novo
  mv .env.novo .env
  echo "Criei $PWD/.env. Preencha-o e corra este comando outra vez."
  exit 0
fi
falta=""
for nome in DOMAIN SMTP_ADDR MAIL_FROM BACKUP_PUBLIC_KEY ALERT_EMAIL POSTGRES_PASSWORD APP_DB_PASSWORD; do
  grep -q "^$nome=." .env || falta+=" $nome"
done
if [ -n "$falta" ]; then
  echo "Falta preencher em $PWD/.env:$falta" >&2
  exit 1
fi

docker compose build --pull migrar
if [ -n "$(docker compose ps --quiet --status running db)" ]; then
  echo "Cópia antes de atualizar:"
  docker compose run --rm --no-deps copias api backup -dir /copias
fi
docker compose up --detach --wait --remove-orphans
docker image prune --force --filter label=app-professores >/dev/null
echo "Pronto: https://$(sed -n 's/^DOMAIN=//p' .env | tr -d "'\"")"
