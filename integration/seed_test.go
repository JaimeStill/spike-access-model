//go:build integration

package integration_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/standards-lab/go-core/process"
	"github.com/standards-lab/sqlate/postgres/pgtest"

	"github.com/JaimeStill/spike-access-model/data"
	"github.com/JaimeStill/spike-access-model/integration"
	"github.com/JaimeStill/spike-access-model/sdk/access"
)

const (
	everyColumn = "to_jsonb(r)"
	untimed     = "to_jsonb(r) - 'created_at' - 'updated_at'"
)

func local(db *pgtest.Database, env ...string) integration.Options {
	return integration.Options{Database: db, Env: append([]string{"APP_ENV=local"}, env...)}
}

func stop(t *testing.T, s *integration.Service) {
	t.Helper()
	if code := s.Stop(t); code != process.ExitOK {
		t.Fatalf("exit = %d, want %d:\n%s", code, process.ExitOK, s.Output())
	}
}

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

func stored(t *testing.T, db *pgtest.Database, columns string) map[string][]string {
	t.Helper()
	out := map[string][]string{}
	for _, table := range []string{
		"unit", "document", "access_subject", "access_membership", "access_group_closure", "access_resource", "access_resource_closure", "access_grant",
		"access_label_set", "access_label", "access_subject_label", "access_resource_label",
	} {
		if rows := texts(t, db, "SELECT ("+columns+")::text FROM "+table+" r ORDER BY 1"); len(rows) > 0 {
			out[table] = rows
		}
	}
	return out
}

func assertStored(t *testing.T, db *pgtest.Database, columns string, want map[string][]string) {
	t.Helper()
	if got := stored(t, db, columns); !maps.EqualFunc(got, want, slices.Equal) {
		t.Errorf("stored = %v, want %v", got, want)
	}
}

func TestSeed_EveryUnitAndDocumentIsAResource(t *testing.T) {
	db := integration.Database(t)
	integration.Start(t, local(db))
	want := unitsAndDocuments(t, db)
	if len(want) == 0 {
		t.Fatal("the demo state holds no units or documents")
	}
	if got := resources(t, db); !maps.Equal(got, want) {
		t.Errorf("resources = %v, want the units and documents, %v", got, want)
	}
}

func TestSeed_AnotherStartChangesNothing(t *testing.T) {
	db := integration.Database(t)
	s := integration.Start(t, local(db))
	seeded := stored(t, db, everyColumn)
	stop(t, s)

	s = integration.Start(t, local(db))
	assertStored(t, db, everyColumn, seeded)
	res := s.Warden(t, "document", "rename", budget, "--version", "1", "--title", "Final budget", "--as", carol)
	if res.Code != process.ExitOK {
		t.Fatalf("rename = %+v, want success", res)
	}
	renamed := stored(t, db, everyColumn)
	stop(t, s)

	s = integration.Start(t, local(db))
	assertStored(t, db, everyColumn, renamed)
	got := printed[titled](t, s.Warden(t, "document", "get", budget, "--as", carol).Stdout)
	if got.Title != "Final budget" || got.Version != 2 {
		t.Errorf("document = %+v, want the rename kept at version 2", got)
	}
}

func TestSeed_AStartRestoresWhatIsMissing(t *testing.T) {
	db := integration.Database(t)
	stop(t, integration.Start(t, local(db)))
	seeded := stored(t, db, untimed)

	for name, deletes := range map[string][]string{
		"a subject":            {"DELETE FROM access_subject WHERE id = '" + erin + "'"},
		"a unit grant":         {"DELETE FROM access_grant WHERE subject_id = '" + alice + "'"},
		"a service-wide grant": {"DELETE FROM access_grant WHERE subject_id = '" + carol + "'"},
		"a membership":         {"DELETE FROM access_membership WHERE member_id = '" + frank + "'"},
		"a group's grant":      {"DELETE FROM access_grant WHERE subject_id = '" + onCall + "'"},
		"a document alone":     {"DELETE FROM document WHERE id = '" + budget + "'"},
		"a held label":         {"DELETE FROM access_subject_label WHERE subject_id = '" + hana + "'"},
		"a resource's label":   {"DELETE FROM access_resource_label WHERE resource_id = '" + runbook + "'"},
		"a label set with its labels": {
			"DELETE FROM access_subject_label",
			"DELETE FROM access_resource_label",
			"DELETE FROM access_label WHERE set_name = 'region'",
			"DELETE FROM access_label_set WHERE name = 'region'",
		},
		"a unit with all it holds": {
			"DELETE FROM access_grant WHERE resource_id = '" + storage + "'",
			"DELETE FROM document WHERE id = '" + backupPlan + "'",
			"DELETE FROM unit WHERE id = '" + storage + "'",
			"DELETE FROM access_resource_closure WHERE descendant_id = '" + storage + "'",
			"DELETE FROM access_resource WHERE id = '" + backupPlan + "'",
			"DELETE FROM access_resource WHERE id = '" + storage + "'",
		},
	} {
		t.Run(name, func(t *testing.T) {
			for _, statement := range deletes {
				res, err := db.Pool.Exec(statement)
				if err != nil {
					t.Fatalf("%s: %v", statement, err)
				}
				if n, err := res.RowsAffected(); err != nil || n == 0 {
					t.Fatalf("%s deleted %d rows, %v, want some", statement, n, err)
				}
			}
			stop(t, integration.Start(t, local(db)))
			assertStored(t, db, untimed, seeded)
		})
	}
}

func TestSeed_TwoInstancesSeedAnEmptyDatabaseOnce(t *testing.T) {
	alone := integration.Database(t)
	integration.Start(t, local(alone))

	db := integration.Database(t)
	a, b := integration.Launch(t, local(db)), integration.Launch(t, local(db))
	a.Ready(t)
	b.Ready(t)
	assertStored(t, db, untimed, stored(t, alone, untimed))
}

func TestSeed_TheBaseConfigurationAppliesNone(t *testing.T) {
	db := integration.Database(t)
	integration.Start(t, integration.Options{Database: db})
	migrated := pgtest.Migrated(t, integration.DSNEnv, integration.DatabasePrefix, access.Migrations(), data.Migrations())
	assertStored(t, db, everyColumn, stored(t, migrated, everyColumn))
}

func TestSeed_TheEnvironmentNamesTheState(t *testing.T) {
	db := integration.Database(t)
	integration.Start(t, integration.Options{Database: db, Env: []string{"APP_ADMIN_SEED=demo"}})
	if len(stored(t, db, everyColumn)) == 0 {
		t.Error("nothing is stored, want the demo state")
	}

	r := integration.Run(t, integration.Options{Env: []string{"APP_ADMIN_SEED=nope"}})
	if r.Code != process.ExitFailure {
		t.Errorf("exit = %d, want %d", r.Code, process.ExitFailure)
	}
	for _, want := range []string{"service failed", "startup: schema: unknown state: ", "nope"} {
		if !strings.Contains(r.Stdout, want) {
			t.Errorf("stdout = %q, want it to name %q", r.Stdout, want)
		}
	}
}

const outboxed = `SELECT concat_ws(' ', header->'ce-type'->>0, header->'ce-subject'->>0, convert_from(data, 'UTF8'), (header ? 'ce-caller')::text)
FROM messaging_outbox ORDER BY seq`

func outboxTypes(rows []string) map[string]int {
	out := map[string]int{}
	for _, row := range rows {
		typ, _, _ := strings.Cut(row, " ")
		out[typ]++
	}
	return out
}

func TestSeed_EachRowTheDemoStateAddsEmitsItsCommandsEvent(t *testing.T) {
	db := integration.Database(t)
	s := integration.Start(t, local(db))

	rows := texts(t, db, outboxed)
	want := map[string]int{
		"spike.access.subject.created": 15, "spike.access.membership.added": 7, "spike.access.label_set.created": 2,
		"spike.access.label.created": 4, "spike.access.held_label.given": 8, "spike.unit.created": 5,
		"spike.document.created": 6, "spike.document.label.added": 4, "spike.access.grant.added": 13,
	}
	if got := outboxTypes(rows); !maps.Equal(got, want) {
		t.Errorf("outbox = %v, want one event per seeded row, %v", got, want)
	}
	for _, row := range []string{
		"spike.access.subject.created " + alice + ` {"id":"` + alice + `","kind":"human"} false`,
		"spike.unit.created " + northwind + ` {"id":"` + northwind + `","parent_id":null,"name":"Northwind","version":1} false`,
		"spike.document.created " + budget + ` {"id":"` + budget + `","unit_id":"` + finance + `","title":"Budget","version":1} false`,
		"spike.document.label.added " + payroll + ` {"document_id":"` + payroll + `","label":"hr"} false`,
		"spike.access.grant.added " + ivan + ` {"subject_id":"` + ivan + `","role":"administrator","resource_id":null} false`,
	} {
		if !slices.Contains(rows, row) {
			t.Errorf("outbox = %q, want %q", rows, row)
		}
	}
	for _, row := range rows {
		if !strings.HasSuffix(row, " false") {
			t.Errorf("outbox row %q carries a caller, want none", row)
		}
	}

	w := &terminal{db: db, service: s}
	w.follow(t, func(e followed) bool { return is("spike.access.subject.created", alice)(e) && e.Caller == "" },
		"--type", "spike.access.subject.created")
	stop(t, s)

	stop(t, integration.Start(t, local(db)))
	if got := texts(t, db, outboxed); !slices.Equal(got, rows) {
		t.Errorf("outbox after another start = %d rows, want the %d it held, none for a row already there", len(got), len(rows))
	}

	if _, err := db.Pool.Exec("DELETE FROM access_resource_label WHERE resource_id = '" + runbook + "' AND label = 'emea'"); err != nil {
		t.Fatal(err)
	}
	stop(t, integration.Start(t, local(db)))
	restored := texts(t, db, outboxed)
	added := "spike.document.label.added " + runbook + ` {"document_id":"` + runbook + `","label":"emea"} false`
	if len(restored) != len(rows)+1 || restored[len(rows)] != added {
		t.Errorf("outbox after restoring a label = %q, want %q added", restored[len(rows):], added)
	}
}
