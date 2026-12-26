// Package db embute as migrações no binário.
package db

import "embed"

//go:embed migrations/*.sql
var Migrations embed.FS
