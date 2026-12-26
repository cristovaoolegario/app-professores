#!/usr/bin/env bash
# Aplica o esquema numa base nova e corre os testes de isolamento.
# Usa PGHOST, PGPORT, PGUSER e PGPASSWORD. Só com dados fictícios.
set -euo pipefail
cd "$(dirname "$0")/.."

db="teste_$$"
createdb "$db"
trap 'dropdb --if-exists "$db"' EXIT
files=()
for f in db/migrations/*.sql; do files+=(-f "$f"); done
psql -q -d "$db" -v ON_ERROR_STOP=1 "${files[@]}" -f db/test_schema.sql
