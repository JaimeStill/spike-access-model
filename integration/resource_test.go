//go:build integration

package integration_test

import (
	"database/sql"
	"errors"
	"maps"
	"net/http"
	"slices"
	"testing"

	"github.com/standards-lab/sqlate"
	"github.com/standards-lab/sqlate/postgres/pgtest"

	"github.com/JaimeStill/spike-access-model/data"
	"github.com/JaimeStill/spike-access-model/integration"
	"github.com/JaimeStill/spike-access-model/sdk/access"
)

type resource struct {
	parent    string
	container bool
}

func resources(t *testing.T, db *pgtest.Database) map[string]resource {
	t.Helper()
	return placed(t, db, "SELECT id, parent_id, container FROM access_resource WHERE id <> '"+access.ServiceResource+"'")
}

func unitsAndDocuments(t *testing.T, db *pgtest.Database) map[string]resource {
	t.Helper()
	return placed(t, db, "SELECT id, parent_id, true FROM unit UNION ALL SELECT id, unit_id, false FROM document")
}

func placed(t *testing.T, db *pgtest.Database, query string) map[string]resource {
	t.Helper()
	rows, err := db.Pool.Query(query)
	if err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	defer func() { _ = rows.Close() }()
	out := map[string]resource{}
	for rows.Next() {
		var id string
		var parent sql.NullString
		var r resource
		if err := rows.Scan(&id, &parent, &r.container); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
		r.parent = parent.String
		out[id] = r
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return out
}

func TestResources_EachCreateWritesBothRowsOrNeither(t *testing.T) {
	db := integration.Database(t)
	c := startWithOperator(t, db).Client()
	acme := createUnit(t, c, nil, "Acme")
	sales := createUnit(t, c, acme, "Sales")
	plan := createDocument(t, c, sales, "Plan")
	want := map[string]resource{
		acme:  {container: true},
		sales: {parent: acme, container: true},
		plan:  {parent: sales},
	}
	assertBothStored := func(t *testing.T) {
		t.Helper()
		if got := unitsAndDocuments(t, db); !maps.Equal(got, want) {
			t.Errorf("units and documents = %v, want %v", got, want)
		}
		if got := resources(t, db); !maps.Equal(got, want) {
			t.Errorf("resources = %v, want %v", got, want)
		}
	}
	assertBothStored(t)

	const (
		taken    = "a unit with that name already exists under the same parent"
		noParent = "the parent unit does not exist"
		noUnit   = "the unit does not exist"
	)
	for name, tc := range map[string]struct {
		path   string
		body   map[string]any
		detail string
	}{
		"a root's name taken":          {"/api/units", map[string]any{"name": "Acme"}, taken},
		"a child's name taken":         {"/api/units", map[string]any{"name": "Sales", "parent_id": acme}, taken},
		"a unit under no such unit":    {"/api/units", map[string]any{"name": "West", "parent_id": unknownID}, noParent},
		"a unit under a document":      {"/api/units", map[string]any{"name": "West", "parent_id": plan}, noParent},
		"a document in no such unit":   {"/api/documents", map[string]any{"title": "Budget", "unit_id": unknownID}, noUnit},
		"a document inside a document": {"/api/documents", map[string]any{"title": "Budget", "unit_id": plan}, noUnit},
	} {
		t.Run(name, func(t *testing.T) {
			if p := c.Post(t, tc.path, tc.body, asCaller).Problem(t, http.StatusConflict); p.Detail != tc.detail {
				t.Errorf("detail = %q, want %q", p.Detail, tc.detail)
			}
			assertBothStored(t)
		})
	}
}

func TestResources_TheDatabaseRefusesARowItsResourceDisagreesWith(t *testing.T) {
	db := integration.Database(t)
	c := startWithOperator(t, db).Client()
	acme := createUnit(t, c, nil, "Acme")
	globex := createUnit(t, c, nil, "Globex")

	const (
		addUnit     = "INSERT INTO unit (id, parent_id, name) VALUES ($1, $2, 'Sales')"
		addDocument = "INSERT INTO document (id, unit_id, title) VALUES ($1, $2, 'Plan')"
	)
	for name, tc := range map[string]struct {
		resourceParent any
		container      bool
		insert         string
		parent         any
		constraint     string
	}{
		"a child unit that agrees":              {acme, true, addUnit, acme, ""},
		"a child unit under another unit":       {acme, true, addUnit, globex, "fk_unit_resource_parent"},
		"a child unit whose resource is a root": {nil, true, addUnit, acme, "fk_unit_resource_parent"},
		"a document that agrees":                {acme, false, addDocument, acme, ""},
		"a document in another unit":            {acme, false, addDocument, globex, "fk_document_resource_parent"},
		"a document whose resource is a root":   {nil, false, addDocument, acme, "fk_document_resource_parent"},
	} {
		t.Run(name, func(t *testing.T) {
			tx, err := db.Session().Begin(t.Context(), nil)
			if err != nil {
				t.Fatalf("begin: %v", err)
			}
			defer func() { _ = tx.Rollback() }()
			if _, err := tx.ExecContext(t.Context(), "INSERT INTO access_resource (id, parent_id, container) VALUES ($1, $2, $3)", unknownID, tc.resourceParent, tc.container); err != nil {
				t.Fatalf("add the resource: %v", err)
			}
			_, err = tx.ExecContext(t.Context(), tc.insert, unknownID, tc.parent)
			assertRefusedBy(t, err, tc.constraint)
		})
	}

	t.Run("a root unit with no resource", func(t *testing.T) {
		_, err := db.Session().ExecContext(t.Context(), addUnit, unknownID, nil)
		assertRefusedBy(t, err, "fk_unit_resource")
	})
}

func assertRefusedBy(t *testing.T, err error, constraint string) {
	t.Helper()
	if constraint == "" {
		if err != nil {
			t.Errorf("error = %v, want none", err)
		}
		return
	}
	if violation, ok := errors.AsType[*sqlate.ConstraintError](err); !ok || violation.Constraint != constraint {
		t.Errorf("error = %v, want a violation of %s", err, constraint)
	}
}

func TestRoles_EachIncludesTheOneBefore(t *testing.T) {
	db := pgtest.Migrated(t, integration.DSNEnv, integration.DatabasePrefix, access.Migrations(), data.Migrations())
	rows, err := db.Pool.Query("SELECT r.name, coalesce(rc.capability, '') FROM access_role r LEFT JOIN access_role_capability rc ON rc.role = r.name")
	if err != nil {
		t.Fatalf("read the roles: %v", err)
	}
	defer func() { _ = rows.Close() }()
	got := map[string][]string{}
	for rows.Next() {
		var role, capability string
		if err := rows.Scan(&role, &capability); err != nil {
			t.Fatalf("read the roles: %v", err)
		}
		got[role] = append(got[role], capability)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read the roles: %v", err)
	}
	for _, capabilities := range got {
		slices.Sort(capabilities)
	}

	want := map[string][]string{
		"reader":   {"spike.document.read", "spike.unit.read"},
		"editor":   {"spike.document.create", "spike.document.read", "spike.document.rename", "spike.document.share", "spike.unit.read"},
		"operator": {"spike.document.create", "spike.document.label", "spike.document.read", "spike.document.rename", "spike.document.share", "spike.unit.create", "spike.unit.read"},
		"labeler":  {"spike.document.label", "spike.document.read", "spike.unit.read"},

		"administrator": {"spike.access.manage"},
	}
	if !maps.EqualFunc(got, want, slices.Equal) {
		t.Errorf("roles = %v, want %v", got, want)
	}
}
