package data

import (
	"embed"
	"fmt"

	"github.com/standards-lab/sqlate/migrate"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// AppSet names the service's own migration set, recorded in
// migrate.DefaultTable.
const AppSet = "app"

// Migrations is the service's own migration set, NNNN_name.{up,down}.sql
// under migrations/. A layout defect is a wiring defect and panics.
func Migrations() migrate.Set {
	ms, err := migrate.Files(migrationFiles, "migrations")
	if err != nil {
		panic(fmt.Sprintf("data: %v", err))
	}
	return migrate.Set{Name: AppSet, Migrations: ms}
}
