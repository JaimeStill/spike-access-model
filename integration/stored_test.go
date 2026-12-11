//go:build integration || standing

package integration_test

import (
	"slices"

	msgpg "github.com/standards-lab/go-messaging/postgres"

	"testing"

	"github.com/JaimeStill/spike-access-model/data"
	"github.com/JaimeStill/spike-access-model/sdk/access"
	"github.com/standards-lab/sqlate/migrate"
	"github.com/standards-lab/sqlate/postgres/pgtest"
)

func texts(t *testing.T, db *pgtest.Database, query string) []string {
	t.Helper()
	rows, err := db.Pool.Query(query)
	if err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var text string
		if err := rows.Scan(&text); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
		out = append(out, text)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return out
}

func wantEveryMigration(t *testing.T, db *pgtest.Database) {
	t.Helper()
	messaging, err := msgpg.Migrations()
	if err != nil {
		t.Fatalf("the messaging migrations: %v", err)
	}
	for table, want := range map[string]int{
		msgpg.Table:          len(messaging.Migrations),
		access.Table:         len(access.Migrations().Migrations),
		migrate.DefaultTable: len(data.Migrations().Migrations),
	} {
		var applied int
		if err := db.Pool.QueryRow("SELECT count(*) FROM " + table + " WHERE NOT dirty").Scan(&applied); err != nil {
			t.Fatalf("read the history: %v", err)
		}
		if applied != want {
			t.Errorf("%s: applied migrations = %d, want every one of %d", table, applied, want)
		}
	}
}

func wantAnalyzed(t *testing.T, db *pgtest.Database) {
	t.Helper()
	if stale := texts(t, db, "SELECT relname FROM pg_class WHERE relnamespace = 'public'::regnamespace AND relkind = 'r' AND reltuples < 0"); len(stale) > 0 {
		t.Errorf("tables never analyzed = %v, want none", stale)
	}
}

func without(rows, other []string) []string {
	return slices.DeleteFunc(slices.Clone(rows), func(row string) bool {
		_, found := slices.BinarySearch(other, row)
		return found
	})
}
