package access

import (
	"embed"
	"fmt"

	"github.com/standards-lab/sqlate/migrate"
)

// Table is the history table the set's migrations are recorded in, apart
// from the service's own.
const Table = "access_schema_version"

//go:embed migrations/*.sql
var migrationFiles embed.FS

// Migrations returns the package's migration set, named "access" and
// recorded in [Table]. A service declares it below its own set, whose
// migrations add the roles and capabilities. A layout defect is a wiring
// defect and panics.
func Migrations() migrate.Set {
	ms, err := migrate.Files(migrationFiles, "migrations")
	if err != nil {
		panic(fmt.Sprintf("access: %v", err))
	}
	return migrate.Set{Name: "access", Table: Table, Migrations: ms}
}
