package data

import (
	"embed"
	"fmt"

	"github.com/standards-lab/sqlate/migrate"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// Migrations returns the service's own migration set, named "app", from
// NNNN_name.{up,down}.sql under migrations/. They reference sdk/access's
// tables, so the composition root declares the set above access.Migrations.
// A layout defect is a wiring defect and panics.
func Migrations() migrate.Set {
	ms, err := migrate.Files(migrationFiles, "migrations")
	if err != nil {
		panic(fmt.Sprintf("data: %v", err))
	}
	return migrate.Set{Name: "app", Migrations: ms}
}
