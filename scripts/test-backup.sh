#!/usr/bin/env bash
# Faz uma cópia cifrada, repõe-na noutra base e confirma que tudo volta igual.
# Usa PGHOST, PGPORT, PGUSER e PGPASSWORD, pg_dump 16 ou mais recente, e o binário
# em API_BIN. Só com dados fictícios.
set -euo pipefail
cd "$(dirname "$0")/.."

api="${API_BIN:?falta API_BIN, o caminho do binário da API}"
from="copia_de_$$" to="copia_para_$$" tmp="$(mktemp -d)"
trap 'dropdb --if-exists "$from"; dropdb --if-exists "$to"; rm -rf "$tmp"' EXIT
url() { echo "postgres://$PGUSER:$PGPASSWORD@$PGHOST:${PGPORT:-5432}/$1"; }
fail() { echo "FALHOU: $1" >&2; exit 1; }
refuses() { # refuses TEXTO comando...: tem de falhar com esse texto
  local want="$1" out; shift
  if out="$("$@" 2>&1)"; then fail "devia recusar: $want"; fi
  grep -qF -- "$want" <<<"$out" || fail "esperava \"$want\", veio: $out"
}

# Uma linha por tabela, com o conteúdo resumido.
contents() {
  local t
  for t in $(psql -XAtd "$1" -c "select tablename from pg_tables where schemaname = 'public' order by 1"); do
    echo "$t $(psql -XAtd "$1" -c "select count(*), md5(coalesce(string_agg(x::text, E'\n' order by x::text), '')) from public.$t x")"
  done
}
# Tabelas, funções, políticas e permissões. \restrict traz um código ao acaso, e
# numa condição reposta o Postgres escreve menos parênteses, com o mesmo sentido.
schema() { pg_dump --schema-only --no-owner "$1" | grep -vE '^\\(un)?restrict ' | sed "/^CREATE TRIGGER/s/[()]//g"; }

createdb "$from"
createdb "$to"
ADMIN_DATABASE_URL="$(url "$from")" "$api" migrate >/dev/null
psql -qX -d "$from" -v ON_ERROR_STOP=1 >/dev/null <<'SQL'
insert into users (id, email, name) values ('00000000-0000-0000-0000-0000000000a1', 'ana@exemplo.com', 'Ana "Reis" Conceição');
insert into workspaces (id, kind, name) values ('10000000-0000-0000-0000-000000000001', 'school', 'Colégio Exemplo');
select set_config('app.user_id', '00000000-0000-0000-0000-0000000000a1', false); -- para o histórico ter linhas
insert into memberships values ('10000000-0000-0000-0000-000000000001', '00000000-0000-0000-0000-0000000000a1', 'admin');
insert into classes (id, workspace_id, school_year, name) values
  ('30000000-0000-0000-0000-00000000007a', '10000000-0000-0000-0000-000000000001', 2027, '7º A');
insert into courses (id, workspace_id, class_id, teacher_id, subject) values
  ('40000000-0000-0000-0000-0000000000a1', '10000000-0000-0000-0000-000000000001',
   '30000000-0000-0000-0000-00000000007a', '00000000-0000-0000-0000-0000000000a1', 'Matemática');
insert into students (workspace_id, name) select '10000000-0000-0000-0000-000000000001', 'Aluno ' || n from generate_series(1, 2000) n;
insert into enrollments (workspace_id, class_id, student_id, roll_number, joined_on)
  select workspace_id, '30000000-0000-0000-0000-00000000007a', id, code, '2027-02-01' from students;
insert into lessons (id, workspace_id, course_id, class_id, held_on, starts_at, attendance_taken_at, content_taught) values
  ('60000000-0000-0000-0000-000000000001', '10000000-0000-0000-0000-000000000001', '40000000-0000-0000-0000-0000000000a1',
   '30000000-0000-0000-0000-00000000007a', '2027-02-02', '07:30', now(), E'Frações\ne "aspas"');
insert into attendance select workspace_id, '60000000-0000-0000-0000-000000000001', class_id, student_id, 'absent'
  from enrollments where roll_number % 7 = 0;
insert into sessions (token_hash, user_id) values ('x', '00000000-0000-0000-0000-0000000000a1');
insert into login_tokens (token_hash, email) values ('x', 'ana@exemplo.com');
SQL

public="$("$api" backup-key -out "$tmp/copias.key" | sed -n 's/^BACKUP_PUBLIC_KEY=//p')"
"$api" backup-key -out "$tmp/outra.key" >/dev/null
mkdir "$tmp/copias"
touch "$tmp/copias/copia-20200101T000000Z.dump.age"
ADMIN_DATABASE_URL="$(url "$from")" BACKUP_PUBLIC_KEY="$public" "$api" backup -dir "$tmp/copias"
files=("$tmp"/copias/*)
[ "${#files[@]}" = 1 ] || fail "devia haver só a cópia nova: ${files[*]}"
copy="${files[0]}"
[ "$(stat -c %a "$copy")" = 600 ] || fail "a cópia pode ser lida por outros"
if grep -aqE 'PGDMP|exemplo\.com|Aluno' "$copy"; then fail "a cópia não está cifrada"; fi

# O que não serve não chega a tocar no banco.
export ADMIN_DATABASE_URL
ADMIN_DATABASE_URL="$(url "$to")"
refuses "não foi possível ler a cópia" "$api" restore -file "$copy" -key "$tmp/outra.key"
size="$(stat -c %s "$copy")"
head -c "$((size - 20))" "$copy" >"$tmp/cortada"
refuses "não foi possível ler a cópia" "$api" restore -file "$tmp/cortada" -key "$tmp/copias.key"
{ head -c "$((size / 2))" "$copy"; printf 'xxxx'; tail -c "+$((size / 2 + 5))" "$copy"; } >"$tmp/alterada"
refuses "não foi possível ler a cópia" "$api" restore -file "$tmp/alterada" -key "$tmp/copias.key"
[ -z "$(contents "$to")" ] || fail "uma cópia estragada deixou tabelas"

"$api" restore -file "$copy" -key "$tmp/copias.key"
diff <(contents "$from" | grep -vE '^(sessions|login_tokens) ') <(contents "$to" | grep -vE '^(sessions|login_tokens) ') || fail "os dados não voltaram iguais"
diff <(schema "$from") <(schema "$to") || fail "o esquema não voltou igual"
[ "$(psql -XAtd "$to" -c "select (select count(*) from students), (select count(*) from history) > 0, (select count(*) from sessions), (select count(*) from login_tokens)")" = "2000|t|0|0" ] ||
  fail "faltam dados, ou as sessões voltaram"
"$api" migrate # nada por aplicar, e a base continua a poder ser atualizada
psql -qXd "$to" -v ON_ERROR_STOP=1 -c "insert into history (workspace_id, action) values ('10000000-0000-0000-0000-000000000001', 'x')" # o contador voltou
[ "$(psql -XAtqd "$to" -c "set role app_user" -c "select count(*) from students")" = 0 ] || fail "o isolamento não voltou"
refuses "o banco já tem tabelas" "$api" restore -file "$copy" -key "$tmp/copias.key"

echo "OK: cópia e reposição"
