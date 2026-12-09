package access_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"uuid"

	"github.com/standards-lab/sqlate"
	"github.com/standards-lab/sqlate/query"
	"github.com/standards-lab/sqlate/sqltest"

	"github.com/JaimeStill/spike-access-model/sdk/access"
)

func TestScope_FitsAStandardStatementWithParametersOfItsOwn(t *testing.T) {
	catalog := query.MustCatalog(query.Patterns(), access.Patterns())
	stmts, err := catalog.Compile(fstest.MapFS{"statements/retitle.sql": {Data: []byte(`--| tier: standard
UPDATE book SET title = {{title}}, {{> sql.guard_set}}
WHERE {{> sql.guard_where}} AND id IN ({{> access.scope}})`)}}, "statements", sqltest.Dialect{})
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	want := []string{"title", "id", "version", "access_subject", "access_capability"}
	if got := stmts.Statement("retitle").Params(); !slices.Equal(got, want) {
		t.Errorf("parameters = %v, want %v", got, want)
	}
}

func TestStore_ClassifiesOnlyTheConstraintsItKnows(t *testing.T) {
	engine := errors.New("engine text")
	violation := func(constraint string, class error) error {
		return &sqlate.ConstraintError{Constraint: constraint, Class: class, Err: engine}
	}
	for name, tc := range map[string]struct {
		err, want error
	}{
		"its own constraint": {violation("access_fk_grant_role", sqlate.ErrForeignKeyViolation), access.ErrRoleMissing},
		"another constraint": {violation("fk_other", sqlate.ErrForeignKeyViolation), nil},
		"no constraint":      {engine, nil},
	} {
		t.Run(name, func(t *testing.T) {
			pool, _ := sqltest.Open(t, sqltest.Response{Err: tc.err})
			tx, err := sqlate.Wrap(pool, sqltest.Dialect{}).Begin(t.Context(), nil)
			if err != nil {
				t.Fatalf("begin: %v", err)
			}
			defer func() { _ = tx.Rollback() }()

			err = access.New(sqltest.Dialect{}).AddGrant(t.Context(), tx, access.Grant{SubjectID: uuid.New(), Role: "reader"})
			if !errors.Is(err, engine) {
				t.Errorf("error = %v, want the engine's kept in it", err)
			}
			for _, refusal := range []error{access.ErrSubjectMissing, access.ErrRoleMissing, access.ErrResourceMissing} {
				if got := errors.Is(err, refusal); got != (refusal == tc.want) {
					t.Errorf("error = %v; is %q = %t", err, refusal, got)
				}
			}
		})
	}
}

func TestStore_VerifyNamesEachStatementTheSchemaRefuses(t *testing.T) {
	pool, rec := sqltest.Open(t)
	rec.FailPrepare = func(text string) error {
		if strings.Contains(text, "INTO access_resource") {
			return errors.New("relation does not exist")
		}
		return nil
	}
	err := access.New(sqltest.Dialect{}).Verify(t.Context(), sqlate.Wrap(pool, sqltest.Dialect{}))
	if err == nil {
		t.Fatal("Verify passed a schema that refuses two statements")
	}
	for statement, refused := range map[string]bool{"add_resource": true, "add_ancestors": true, "add_subject": false, "add_grant": false} {
		if got := strings.Contains(err.Error(), "query: "+statement+": "); got != refused {
			t.Errorf("error = %v; names %s = %t, want %t", err, statement, got, refused)
		}
	}
}
