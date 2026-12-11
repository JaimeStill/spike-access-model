package access_test

import (
	"database/sql/driver"
	"errors"
	"regexp"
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
	catalog := query.MustCatalog(query.Patterns(), access.Patterns(access.Recursive))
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

var parameter = regexp.MustCompile(`\{\{\s*([a-z_][a-z0-9_]*(?::[a-z0-9_]+)?)\s*\}\}`)

func scopeText(t *testing.T, form access.Form) string {
	t.Helper()
	for _, p := range query.MustCatalog(access.Patterns(form)).Patterns() {
		if p.Namespace == access.Namespace && p.Name == "scope" {
			return p.Text
		}
	}
	t.Fatalf("the %s form publishes no scope", form)
	return ""
}

func TestScope_BothFormsShareTheirParametersAndAllButHowTheyFindGroups(t *testing.T) {
	recursive, closure := scopeText(t, access.Recursive), scopeText(t, access.Closure)
	if recursive == closure {
		t.Fatal("the closure form publishes the recursive form's scope")
	}
	declared := func(text string) []string {
		var out []string
		for _, m := range parameter.FindAllStringSubmatch(text, -1) {
			out = append(out, m[1])
		}
		slices.Sort(out)
		return slices.Compact(out)
	}
	if got, want := declared(closure), declared(recursive); !slices.Equal(got, want) || len(want) != 2 {
		t.Errorf("the closure form declares %v, want the recursive form's %v", got, want)
	}
	const held = "\nheld AS ("
	_, recursiveHeld, found := strings.Cut(recursive, held)
	_, closureHeld, closureFound := strings.Cut(closure, held)
	if !found || !closureFound {
		t.Fatalf("a form has no held step: recursive %t, closure %t", found, closureFound)
	}
	if closureHeld != recursiveHeld {
		t.Errorf("from held on, the closure form reads\n%s\nwant the recursive form's\n%s", closureHeld, recursiveHeld)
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
			pool, _ := sqltest.Open(t, grantState(true, true, true, false), sqltest.Response{Err: tc.err})
			tx, err := sqlate.Wrap(pool, sqltest.Dialect{}).Begin(t.Context(), nil)
			if err != nil {
				t.Fatalf("begin: %v", err)
			}
			defer func() { _ = tx.Rollback() }()

			err = access.New(sqltest.Dialect{}, access.Recursive).AddGrant(t.Context(), tx, access.Grant{SubjectID: uuid.New(), Role: "reader"})
			if !errors.Is(err, engine) {
				t.Errorf("error = %v, want the engine's kept in it", err)
			}
			for _, refusal := range []error{access.ErrSubjectMissing, access.ErrRoleMissing, access.ErrResourceMissing, access.ErrGroupRefused, access.ErrCycleRefused} {
				if got := errors.Is(err, refusal); got != (refusal == tc.want) {
					t.Errorf("error = %v; is %q = %t", err, refusal, got)
				}
			}
		})
	}
}

func state(columns []string, values ...bool) sqltest.Response {
	row := make([]driver.Value, len(values))
	for i, v := range values {
		row[i] = v
	}
	return sqltest.Response{Columns: columns, Rows: [][]driver.Value{row}}
}

func grantState(subject, role, resource, granted bool) sqltest.Response {
	return state([]string{"subject_known", "role_known", "resource_known", "granted"}, subject, role, resource, granted)
}

func membershipState(group, member, joined bool) sqltest.Response {
	return state([]string{"group_known", "member_known", "joined"}, group, member, joined)
}

func subjectLabelState(subject, label, held bool) sqltest.Response {
	return state([]string{"subject_known", "label_known", "held"}, subject, label, held)
}

var unlocked = sqltest.Response{}

func TestStore_ARefusalItsCheckFindsWritesNothing(t *testing.T) {
	store := access.New(sqltest.Dialect{}, access.Recursive)
	grant := access.Grant{SubjectID: uuid.New(), Role: "reader"}
	membership := access.Membership{GroupID: uuid.New(), MemberID: uuid.New()}
	label := access.SubjectLabel{SubjectID: uuid.New(), Label: "hr"}
	for name, tc := range map[string]struct {
		change    func(*sqlate.Tx) error
		responses []sqltest.Response
		want      error
	}{
		"a grant to a subject that doesn't exist": {func(tx *sqlate.Tx) error { return store.AddGrant(t.Context(), tx, grant) },
			[]sqltest.Response{grantState(false, false, false, false)}, access.ErrSubjectMissing},
		"a grant of a role that doesn't exist": {func(tx *sqlate.Tx) error { return store.AddGrant(t.Context(), tx, grant) },
			[]sqltest.Response{grantState(true, false, false, false)}, access.ErrRoleMissing},
		"a grant on a resource that doesn't exist": {func(tx *sqlate.Tx) error { return store.AddGrant(t.Context(), tx, grant) },
			[]sqltest.Response{grantState(true, true, false, false)}, access.ErrResourceMissing},
		"a grant the subject holds": {func(tx *sqlate.Tx) error { return store.AddGrant(t.Context(), tx, grant) },
			[]sqltest.Response{grantState(true, true, true, true)}, access.ErrGrantExists},
		"the removal of a grant the subject doesn't hold": {func(tx *sqlate.Tx) error { return store.RemoveGrant(t.Context(), tx, grant) },
			[]sqltest.Response{grantState(true, true, true, false)}, access.ErrGrantMissing},
		"a membership in what isn't a group": {func(tx *sqlate.Tx) error { return store.AddMembership(t.Context(), tx, membership) },
			[]sqltest.Response{unlocked, membershipState(false, true, false)}, access.ErrGroupRefused},
		"a membership of a member that doesn't exist": {func(tx *sqlate.Tx) error { return store.AddMembership(t.Context(), tx, membership) },
			[]sqltest.Response{unlocked, membershipState(true, false, false)}, access.ErrSubjectMissing},
		"a membership the group has": {func(tx *sqlate.Tx) error { return store.AddMembership(t.Context(), tx, membership) },
			[]sqltest.Response{unlocked, membershipState(true, true, true)}, access.ErrMembershipExists},
		"a membership that closes a cycle": {func(tx *sqlate.Tx) error { return store.AddMembership(t.Context(), tx, membership) },
			[]sqltest.Response{unlocked, membershipState(true, true, false), state([]string{"exists"}, true)}, access.ErrCycleRefused},
		"the removal of a membership the group doesn't have": {func(tx *sqlate.Tx) error { return store.RemoveMembership(t.Context(), tx, membership) },
			[]sqltest.Response{unlocked, membershipState(true, true, false)}, access.ErrMembershipMissing},
		"the removal of a label the subject doesn't hold": {func(tx *sqlate.Tx) error { return store.RemoveSubjectLabel(t.Context(), tx, label) },
			[]sqltest.Response{subjectLabelState(true, true, false)}, access.ErrSubjectLabelMissing},
		"a subject of an unknown kind": {func(tx *sqlate.Tx) error {
			return store.AddSubject(t.Context(), tx, access.Subject{ID: uuid.New(), Kind: "robot"})
		}, nil, access.ErrKindRefused},
		"a grant on the service resource": {func(tx *sqlate.Tx) error {
			return store.AddGrant(t.Context(), tx, access.Grant{SubjectID: uuid.New(), Role: "reader", ResourceID: new(uuid.MustParse(access.ServiceResource))})
		}, nil, access.ErrTargetRefused},
		"a label set of a blank name": {func(tx *sqlate.Tx) error {
			return store.AddLabelSet(t.Context(), tx, access.LabelSet{Name: " \t", Mode: access.All})
		}, nil, access.ErrNameRefused},
		"a label set of a name of two dots, with no mode": {func(tx *sqlate.Tx) error {
			return store.AddLabelSet(t.Context(), tx, access.LabelSet{Name: ".."})
		}, nil, access.ErrNameRefused},
		"a label of a name over 200 characters": {func(tx *sqlate.Tx) error {
			return store.AddLabel(t.Context(), tx, access.Label{Name: strings.Repeat("\u00e9", 201), Set: "clearance"})
		}, nil, access.ErrNameRefused},
		"a label in a set whose name holds a control character": {func(tx *sqlate.Tx) error {
			return store.AddLabel(t.Context(), tx, access.Label{Name: "hr", Set: "clear\x00ance"})
		}, nil, access.ErrNameRefused},
		"a subject's label whose name isn't UTF-8": {func(tx *sqlate.Tx) error {
			return store.AddSubjectLabel(t.Context(), tx, access.SubjectLabel{SubjectID: uuid.New(), Label: "h\xffr"})
		}, nil, access.ErrNameRefused},
		"the removal of a subject's label of a name of one dot": {func(tx *sqlate.Tx) error {
			return store.RemoveSubjectLabel(t.Context(), tx, access.SubjectLabel{SubjectID: uuid.New(), Label: "."})
		}, nil, access.ErrNameRefused},
		"the removal of a subject's label whose name holds U+FFFD": {func(tx *sqlate.Tx) error {
			return store.RemoveSubjectLabel(t.Context(), tx, access.SubjectLabel{SubjectID: uuid.New(), Label: "h\ufffdr"})
		}, nil, access.ErrNameRefused},
		"a label on the service resource": {func(tx *sqlate.Tx) error {
			return store.AddResourceLabel(t.Context(), tx, access.ResourceLabel{ResourceID: uuid.MustParse(access.ServiceResource), Label: "hr"})
		}, nil, access.ErrTargetRefused},
	} {
		t.Run(name, func(t *testing.T) {
			pool, rec := sqltest.Open(t, tc.responses...)
			tx, err := sqlate.Wrap(pool, sqltest.Dialect{}).Begin(t.Context(), nil)
			if err != nil {
				t.Fatalf("begin: %v", err)
			}
			defer func() { _ = tx.Rollback() }()

			if err := tc.change(tx); !errors.Is(err, tc.want) {
				t.Errorf("error = %v, want %v", err, tc.want)
			}
			if n := rec.Pending(); n != 0 {
				t.Errorf("%d scripted responses left unread", n)
			}
			for _, text := range rec.SQL(sqltest.OpExec) {
				if strings.Contains(text, "INSERT") || strings.Contains(text, "DELETE") {
					t.Errorf("wrote %q", text)
				}
			}
		})
	}
}

func TestStore_ARemovalAnotherTransactionMadeFirstIsRefused(t *testing.T) {
	store := access.New(sqltest.Dialect{}, access.Recursive)
	for name, tc := range map[string]struct {
		change    func(*sqlate.Tx) error
		responses []sqltest.Response
		want      error
	}{
		"a grant": {func(tx *sqlate.Tx) error {
			return store.RemoveGrant(t.Context(), tx, access.Grant{SubjectID: uuid.New(), Role: "reader"})
		}, []sqltest.Response{grantState(true, true, true, true), {}}, access.ErrGrantMissing},
		"a membership": {func(tx *sqlate.Tx) error {
			return store.RemoveMembership(t.Context(), tx, access.Membership{GroupID: uuid.New(), MemberID: uuid.New()})
		}, []sqltest.Response{unlocked, membershipState(true, true, true), {}}, access.ErrMembershipMissing},
		"a subject's label": {func(tx *sqlate.Tx) error {
			return store.RemoveSubjectLabel(t.Context(), tx, access.SubjectLabel{SubjectID: uuid.New(), Label: "hr"})
		}, []sqltest.Response{subjectLabelState(true, true, true), {}}, access.ErrSubjectLabelMissing},
	} {
		t.Run(name, func(t *testing.T) {
			pool, rec := sqltest.Open(t, tc.responses...)
			tx, err := sqlate.Wrap(pool, sqltest.Dialect{}).Begin(t.Context(), nil)
			if err != nil {
				t.Fatalf("begin: %v", err)
			}
			defer func() { _ = tx.Rollback() }()

			if err := tc.change(tx); !errors.Is(err, tc.want) {
				t.Errorf("error = %v, want %v", err, tc.want)
			}
			if n := rec.Pending(); n != 0 {
				t.Errorf("%d scripted responses left unread", n)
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
	err := access.New(sqltest.Dialect{}, access.Recursive).Verify(t.Context(), sqlate.Wrap(pool, sqltest.Dialect{}))
	if err == nil {
		t.Fatal("Verify passed a schema that refuses two statements")
	}
	for statement, refused := range map[string]bool{"add_resource": true, "add_ancestors": true, "add_subject": false, "add_grant": false} {
		if got := strings.Contains(err.Error(), "query: "+statement+": "); got != refused {
			t.Errorf("error = %v; names %s = %t, want %t", err, statement, got, refused)
		}
	}
}
