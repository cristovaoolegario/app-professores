#!/usr/bin/env bash
# Instala o pacote de deploy/ de raiz, com HTTPS e e-mail, e prova entrar, a cópia,
# o aviso de falha, a atualização e a reposição. Precisa de Docker, openssl e curl,
# e das portas 80 e 443 livres. Tudo numa pasta e num projeto à parte, que apaga.
set -euo pipefail
cd "$(dirname "$0")/.."

tmp="$(mktemp -d)"
mkdir "$tmp/app"
cp -r .dockerignore go.mod go.sum cmd db internal deploy "$tmp/app"
rm -f "$tmp/app/deploy/.env"
cd "$tmp/app/deploy"
export COMPOSE_PROJECT_NAME=teste-instalacao COMPOSE_FILE=compose.yaml:teste.yaml
fim() {
  local r=$?
  if [ "$r" != 0 ]; then docker compose ps -a; docker compose logs --tail 25; fi
  docker compose down --volumes --timeout 2 >/dev/null 2>&1 || true
  rm -rf "$tmp"
  exit "$r"
}
trap fim EXIT
fail() { echo "FALHOU: $1" >&2; exit 1; }
passo() { echo "== $1 (${SECONDS}s)"; }

# Um servidor de e-mail com STARTTLS, em que o app confia por este certificado.
openssl req -x509 -newkey rsa:2048 -nodes -days 1 -subj /CN=correio -addext subjectAltName=DNS:correio \
  -keyout "$tmp/correio.key" -out "$tmp/correio.crt" 2>/dev/null
chmod 644 "$tmp/correio.key"; chmod 755 "$tmp"
cat >teste.yaml <<YAML
x-confia: &confia
  environment: { SSL_CERT_FILE: /correio.crt }
  volumes: ["$tmp/correio.crt:/correio.crt:ro"]
services:
  app: *confia
  copias: *confia
  correio:
    image: axllent/mailpit:v1.35.1
    environment: { MP_SMTP_TLS_CERT: /c.crt, MP_SMTP_TLS_KEY: /c.key, MP_SMTP_REQUIRE_STARTTLS: "true" }
    volumes: ["$tmp/correio.crt:/c.crt:ro", "$tmp/correio.key:/c.key:ro"]
    ports: ["127.0.0.1:18025:8025"]
    networks: [web, saida]
YAML

[ "$(grep -oh "postgres:16[^ ]*" Dockerfile compose.yaml | sort -u | wc -l)" = 1 ] || fail "Dockerfile e compose.yaml usam versões diferentes do Postgres"

passo "instalar"
./instalar.sh
[ "$(stat -c %a .env)" = 600 ] || fail "outros podem ler o .env"
senhas="$(grep -E '^(POSTGRES|APP_DB)_PASSWORD=' .env)"
[ "$(grep -cE '=[0-9a-f]{48}$' <<<"$senhas")" = 2 ] || fail "as senhas não foram geradas"
if ./instalar.sh 2>"$tmp/erro"; then fail "instalou com o .env por preencher"; fi
grep -q ': DOMAIN SMTP_ADDR MAIL_FROM BACKUP_PUBLIC_KEY ALERT_EMAIL$' "$tmp/erro" || fail "não disse o que falta: $(cat "$tmp/erro")"
definir() { sed -i "s|^$1=.*|$1=$2|" .env; }
definir DOMAIN localhost # o Caddy usa aqui uma autoridade própria, em vez da Let's Encrypt
definir SMTP_ADDR correio:1025
definir MAIL_FROM app@exemplo.com
definir ALERT_EMAIL dono@exemplo.com
BACKUP_PUBLIC_KEY=x docker compose build --quiet migrar
docker run --rm --user "$(id -u)" -v "$tmp:/s" app-professores api backup-key -out /s/copias.key >"$tmp/publica"
definir BACKUP_PUBLIC_KEY "$(sed -n 's/^BACKUP_PUBLIC_KEY=//p' "$tmp/publica")"
./instalar.sh

passo "HTTPS e entrar"
for _ in $(seq 20); do docker compose cp caddy:/data/caddy/pki/authorities/local/root.crt "$tmp/raiz.crt" 2>/dev/null && break; sleep 0.5; done
web() { curl -sS --cacert "$tmp/raiz.crt" -b "$tmp/cookies" -c "$tmp/cookies" "$@"; }
web -D "$tmp/cabecalhos" -o /dev/null -f https://localhost/entrar
grep -qi '^strict-transport-security: max-age=31536000' "$tmp/cabecalhos" || fail "falta o HSTS"
[ "$(curl -s -o /dev/null -w '%{http_code} %{redirect_url}' http://localhost/entrar)" = "308 https://localhost/entrar" ] || fail "http não passa para https"
[ "$(docker compose ps --format '{{.Service}} {{.Ports}}' | grep -E '(0\.0\.0\.0|\[::\]):' | cut -d' ' -f1)" = caddy ] || fail "há outra porta aberta para fora"
correio() { curl -sS --get "http://127.0.0.1:18025/api/v1/$1" --data-urlencode "query=$2"; }
chegou() { # chegou CONSULTA: espera até haver um e-mail assim
  for _ in $(seq 40); do
    if correio search "$1" | grep -q '"ID"'; then return; fi
    sleep 0.25
  done
  fail "não chegou o e-mail: $1"
}
docker compose exec -T copias api create-school -name "Colégio Exemplo" -admin ana@exemplo.com
chegou "to:ana@exemplo.com"
web -f -o /dev/null -H "Origin: https://localhost" -d email=ana@exemplo.com https://localhost/auth/link
token=""
for _ in $(seq 40); do
  token="$(curl -sS "http://127.0.0.1:18025/view/latest.txt" | sed -n 's|.*https://localhost/entrar?token=\([^[:space:]]*\).*|\1|p')"
  [ -n "$token" ] && break
  sleep 0.25
done
[ -n "$token" ] || fail "não chegou o link de entrada"
web -f -o /dev/null -H "Origin: https://localhost" --data-urlencode "token=$token" https://localhost/auth/session
web -f https://localhost/api/me | grep -q 'ana@exemplo.com' || fail "não entrou"

passo "limite de tentativas, com o IP inventado pelo cliente"
codigos="$(for i in $(seq 35); do web -o /dev/null -w '%{http_code}\n' -H "X-Forwarded-For: 198.51.100.$i" -H "Origin: https://localhost" -d email=errado https://localhost/auth/link; done)"
grep -q 429 <<<"$codigos" || fail "um IP inventado escapa ao limite"

passo "cópias"
contar() { docker compose exec -T db psql -XAtq -U postgres -d app -c "select count(*) from workspaces where name = 'Colégio Exemplo'"; }
copias() { docker compose exec -T copias sh -c 'ls /copias'; }
[ "$(copias | wc -l)" = 1 ] || fail "devia haver a cópia feita ao arrancar: $(copias)"
docker compose run --rm --no-deps -T -e BACKUP_PUBLIC_KEY=errada copias timeout 5 api backup -dir /tmp -daily 03:30 || true
chegou 'to:dono@exemplo.com subject:"A cópia de segurança falhou"'

passo "atualizar"
./instalar.sh
[ "$(copias | wc -l)" = 2 ] || fail "não fez a cópia antes de atualizar"
[ "$senhas" = "$(grep -E '^(POSTGRES|APP_DB)_PASSWORD=' .env)" ] || fail "as senhas mudaram"
[ "$(contar)" = 1 ] || fail "a atualização perdeu dados"

passo "repor"
docker compose cp copias:/copias "$tmp/fora" >/dev/null
copia="$(ls "$tmp"/fora/copia-* | tail -1)"
docker compose exec -T db psql -Xq -U postgres -d app -c "update workspaces set name = 'Estragado'"
docker run --rm --user "$(id -u)" -v "$tmp:/s" app-professores api backup-key -out /s/outra.key >/dev/null
if ./repor.sh "$copia" "$tmp/outra.key" >"$tmp/erro" 2>&1; then fail "repôs com a chave errada"; fi
grep -q "não foi possível ler a cópia" "$tmp/erro" || fail "falhou por outro motivo: $(cat "$tmp/erro")"
[ "$(contar)" = 0 ] && web -f -o /dev/null https://localhost/healthz || fail "a reposição falhada não deixou o banco de antes"
./repor.sh "$copia" "$tmp/copias.key"
[ "$(contar)" = 1 ] || fail "os dados não voltaram"
[ "$(web -o /dev/null -w '%{http_code}' https://localhost/api/me)" = 401 ] || fail "a sessão antiga ainda vale, ou o app não responde"

passo "OK: instalação, cópia, atualização e reposição"
