//go:build integration

package integration_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	msgpg "github.com/standards-lab/go-messaging/postgres"
	"github.com/standards-lab/sqlate"
	"github.com/standards-lab/sqlate/migrate"
	"github.com/standards-lab/sqlate/postgres/pgtest"

	"github.com/JaimeStill/spike-access-model/dataset"
	"github.com/JaimeStill/spike-access-model/dataset/loader"
	"github.com/JaimeStill/spike-access-model/integration"
	"github.com/JaimeStill/spike-access-model/sdk/access"
)

func migratedByTheService(t *testing.T) *pgtest.Database {
	t.Helper()
	db := integration.Database(t)
	s := integration.Start(t, integration.Options{Database: db})
	if code := s.Stop(t); code != 0 {
		t.Fatalf("the service that migrates the database exited with %d:\n%s", code, s.Output())
	}
	return db
}

func load(t *testing.T, db *pgtest.Database, d *dataset.Dataset) {
	t.Helper()
	sess := db.Session()
	if err := loader.New(sess, access.New(sess.Dialect(), access.Recursive)).Load(t.Context(), d); err != nil {
		t.Fatalf("load the dataset: %v", err)
	}
}

func addOneAtATime(ctx context.Context, tx *sqlate.Tx, store *access.Store, d *dataset.Dataset) error {
	for _, s := range d.Subjects {
		if err := store.AddSubject(ctx, tx, access.Subject{ID: s.ID, Kind: access.Kind(s.Kind)}); err != nil {
			return err
		}
	}
	for _, m := range d.Memberships {
		if err := store.AddMembership(ctx, tx, access.Membership{GroupID: m.GroupID, MemberID: m.MemberID}); err != nil {
			return err
		}
	}
	for _, u := range d.Units {
		if err := store.AddResource(ctx, tx, access.Resource{ID: u.ID, ParentID: u.ParentID, Container: true}); err != nil {
			return err
		}
		var parent any
		if u.ParentID != nil {
			parent = u.ParentID.String()
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO unit (id, parent_id, name, version, created_at, updated_at) VALUES ($1, $2, $3, 1, $4, $5)",
			u.ID.String(), parent, u.Name, u.CreatedAt, u.UpdatedAt); err != nil {
			return err
		}
	}
	for _, doc := range d.Documents {
		if err := store.AddResource(ctx, tx, access.Resource{ID: doc.ID, ParentID: &doc.UnitID}); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO document (id, unit_id, title, version, created_at, updated_at) VALUES ($1, $2, $3, 1, $4, $5)",
			doc.ID.String(), doc.UnitID.String(), doc.Title, doc.CreatedAt, doc.UpdatedAt); err != nil {
			return err
		}
	}
	for _, s := range d.LabelSets {
		if err := store.AddLabelSet(ctx, tx, access.LabelSet{Name: s.Name, Mode: access.Mode(s.Mode)}); err != nil {
			return err
		}
	}
	for _, l := range d.Labels {
		if err := store.AddLabel(ctx, tx, access.Label{Name: l.Name, Set: l.Set}); err != nil {
			return err
		}
	}
	for _, l := range d.SubjectLabels {
		if err := store.AddSubjectLabel(ctx, tx, access.SubjectLabel{SubjectID: l.SubjectID, Label: l.Label}); err != nil {
			return err
		}
	}
	for _, l := range d.ResourceLabels {
		if err := store.AddResourceLabel(ctx, tx, access.ResourceLabel{ResourceID: l.ResourceID, Label: l.Label}); err != nil {
			return err
		}
	}
	for _, g := range d.Grants {
		if err := store.AddGrant(ctx, tx, access.Grant{SubjectID: g.SubjectID, Role: g.Role, ResourceID: g.ResourceID}); err != nil {
			return err
		}
	}
	return nil
}

func tableNames(t *testing.T, db *pgtest.Database) []string {
	t.Helper()
	return texts(t, db, "SELECT format('%I.%I', schemaname, tablename) FROM pg_tables WHERE schemaname NOT IN ('pg_catalog', 'information_schema') ORDER BY 1")
}

func addedBy(t *testing.T, db *pgtest.Database, change func()) map[string][]string {
	t.Helper()
	rows := func(table string) []string { return texts(t, db, "SELECT r::text FROM "+table+" r") }
	before := map[string][]string{}
	for _, table := range tableNames(t, db) {
		before[table] = rows(table)
	}
	change()
	added := map[string][]string{}
	for _, table := range tableNames(t, db) {
		after := rows(table)
		for _, row := range before[table] {
			i := slices.Index(after, row)
			if i < 0 {
				t.Fatalf("%s lost the migrations' row %s", table, row)
			}
			after = slices.Delete(after, i, i+1)
		}
		slices.Sort(after)
		added[table] = after
	}
	return added
}

func without(rows, other []string) []string {
	return slices.DeleteFunc(slices.Clone(rows), func(row string) bool {
		_, found := slices.BinarySearch(other, row)
		return found
	})
}

func TestDataset_TheBulkCopyAddsWhatTheProductionFunctionsAdd(t *testing.T) {
	d := dataset.Generate(dataset.Seed, dataset.Docs2K)
	bulk, single := migratedByTheService(t), migratedByTheService(t)

	got := addedBy(t, bulk, func() { load(t, bulk, d) })
	want := addedBy(t, single, func() {
		sess := single.Session()
		store := access.New(sess.Dialect(), access.Closure)
		if _, err := sess.Transact(t.Context(), func(tx *sqlate.Tx) (struct{}, error) {
			return struct{}{}, addOneAtATime(t.Context(), tx, store, d)
		}, nil); err != nil {
			t.Fatalf("add the dataset one row at a time: %v", err)
		}
	})

	unfilled := []string{msgpg.Table, access.Table, migrate.DefaultTable, "messaging_outbox", "messaging_inbox", "access_role", "access_capability", "access_role_capability"}
	for table, rows := range want {
		if !slices.Equal(got[table], rows) {
			missing, extra := without(rows, got[table]), without(got[table], rows)
			t.Errorf("%s: the load added %d rows, want %d: %d missing, from %v; %d extra, from %v",
				table, len(got[table]), len(rows), len(missing), missing[:min(3, len(missing))], len(extra), extra[:min(3, len(extra))])
		}
		if filled := !slices.Contains(unfilled, strings.TrimPrefix(table, "public.")); filled != (len(rows) > 0) {
			t.Errorf("%s: the production functions added %d rows, want it filled: %t", table, len(rows), filled)
		}
	}
	if stale := texts(t, bulk, "SELECT relname FROM pg_stat_user_tables WHERE last_vacuum IS NULL OR last_analyze IS NULL"); len(stale) > 0 {
		t.Errorf("tables the load did not vacuum and analyze = %v, want none", stale)
	}
}
