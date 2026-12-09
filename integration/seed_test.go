//go:build integration

package integration_test

import (
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/standards-lab/go-core/process"
	"github.com/standards-lab/go-web-sdk"
	"github.com/standards-lab/go-web-sdk/webtest"
	"github.com/standards-lab/sqlate/postgres/pgtest"
	"github.com/standards-lab/sqlate/query"

	"github.com/JaimeStill/spike-access-model/integration"
	"github.com/JaimeStill/spike-access-model/sdk/access"
)

const (
	alice    = "5eed0001-0000-4000-8000-000000000001"
	bob      = "5eed0001-0000-4000-8000-000000000002"
	carol    = "5eed0001-0000-4000-8000-000000000003"
	dave     = "5eed0001-0000-4000-8000-000000000004"
	erin     = "5eed0001-0000-4000-8000-000000000005"
	reporter = "5eed0001-0000-4000-8000-000000000006"

	storage    = "5eed0002-0000-4000-8000-000000000004"
	backupPlan = "5eed0003-0000-4000-8000-000000000004"
	budget     = "5eed0003-0000-4000-8000-000000000005"

	everyColumn = "to_jsonb(r)"
	untimed     = "to_jsonb(r) - 'created_at' - 'updated_at'"
)

func local(db *pgtest.Database) integration.Options {
	return integration.Options{Database: db, Env: []string{"APP_ENV=local"}}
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
	for _, table := range []string{"unit", "document", "access_subject", "access_resource", "access_resource_closure", "access_grant"} {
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

func TestSeed_DemoHoldsEachKindOfCaller(t *testing.T) {
	db := integration.Database(t)
	c := integration.Start(t, local(db)).Client()

	units := webtest.Decode[web.Page[unit]](t, c.Get(t, "/api/units?sort=id", webtest.Header{Name: asCaller.Name, Value: carol}), http.StatusOK)
	if got, want := names(units.Items), []string{"Northwind", "Engineering", "Platform", "Storage", "Finance"}; !slices.Equal(got, want) {
		t.Errorf("units = %v, want %v", got, want)
	}
	if got, want := resources(t, db), unitsAndDocuments(t, db); !maps.Equal(got, want) {
		t.Errorf("resources = %v, want the units and documents, %v", got, want)
	}

	sess := db.Session()
	inScope := query.MustCatalog(query.Patterns(), access.Patterns()).MustCompile(fstest.MapFS{
		"statements/in_scope.sql": {Data: []byte("--| tier: standard\nSELECT title FROM document WHERE id IN ({{> access.scope}}) ORDER BY id")},
	}, "statements", sess.Dialect()).Statement("in_scope").Scan(query.Scalar[string])
	all := []string{"Handbook", "Roadmap", "Runbook", "Backup plan", "Budget", "Payroll"}
	for name, tc := range map[string]struct {
		id, kind      string
		reads, rename []string
	}{
		"a unit and two levels beneath it": {alice, "human", []string{"Roadmap", "Runbook", "Backup plan"}, []string{"Roadmap", "Runbook", "Backup plan"}},
		"one document":                     {bob, "human", []string{"Budget"}, nil},
		"the whole service":                {carol, "human", all, all},
		"overlapping grants":               {dave, "human", all, []string{"Runbook", "Backup plan"}},
		"no grants":                        {erin, "human", nil, nil},
		"a machine on a unit":              {reporter, "machine", []string{"Budget", "Payroll"}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			if got := texts(t, db, "SELECT kind FROM access_subject WHERE id = '"+tc.id+"'"); !slices.Equal(got, []string{tc.kind}) {
				t.Errorf("kind = %v, want %s", got, tc.kind)
			}
			for capability, want := range map[string][]string{"spike.document.read": tc.reads, "spike.document.rename": tc.rename} {
				got, err := inScope.All(t.Context(), sess, query.Args{"access_subject": tc.id, "access_capability": capability})
				if err != nil {
					t.Fatalf("%s: %v", capability, err)
				}
				if !slices.Equal(got, want) {
					t.Errorf("%s = %v, want %v", capability, got, want)
				}
			}
		})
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
		"a document alone":     {"DELETE FROM document WHERE id = '" + budget + "'"},
		"a unit with all it holds": {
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
	assertStored(t, db, everyColumn, nil)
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
