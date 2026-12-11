//go:build integration

package access_test

import (
	"context"
	"database/sql"
	"errors"
	"maps"
	"slices"
	"testing"
	"testing/fstest"
	"uuid"

	"github.com/standards-lab/sqlate"
	"github.com/standards-lab/sqlate/migrate"
	"github.com/standards-lab/sqlate/postgres"
	"github.com/standards-lab/sqlate/postgres/pgtest"
	"github.com/standards-lab/sqlate/query"

	"github.com/JaimeStill/spike-access-model/sdk/access"
)

const (
	dsnEnv         = "ACCESS_INTEGRATION_DSN"
	databasePrefix = "access_sdk"

	read    = "book.read"
	retitle = "book.retitle"
	manage  = "library.manage"
	share   = "book.share"
)

var library = migrate.Set{Name: "library", Migrations: []migrate.Migration{
	{Version: 1, Name: "roles", Transactional: true, Up: `
INSERT INTO access_role (name) VALUES ('reader'), ('curator'), ('cleaner');
INSERT INTO access_capability (name) VALUES ('book.read'), ('book.retitle');
INSERT INTO access_role_capability (role, capability)
VALUES ('reader', 'book.read'), ('curator', 'book.read'), ('curator', 'book.retitle');`},
	{Version: 2, Name: "book", Transactional: true, Up: `
CREATE TABLE book (
  id uuid PRIMARY KEY REFERENCES access_resource (id),
  shelf_id uuid,
  title text NOT NULL,
  version bigint NOT NULL DEFAULT 1,
  updated_at timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (id, shelf_id) REFERENCES access_resource (id, parent_id)
);`},
	{Version: 3, Name: "administrator", Transactional: true, Up: `
INSERT INTO access_role (name) VALUES ('administrator');
INSERT INTO access_capability (name) VALUES ('library.manage');
INSERT INTO access_role_capability (role, capability) VALUES ('administrator', 'library.manage');`},
	{Version: 4, Name: "share", Transactional: true, Up: `
INSERT INTO access_capability (name) VALUES ('book.share');
INSERT INTO access_role_capability (role, capability) VALUES ('curator', 'book.share');`},
}}

var statements = fstest.MapFS{
	"statements/in_scope.sql": {Data: []byte(`--| tier: standard
SELECT id FROM access_resource WHERE id IN ({{> access.scope}})`)},
	"statements/ancestors.sql": {Data: []byte(`--| tier: standard
SELECT ancestor_id FROM access_resource_closure WHERE descendant_id = {{id:uuid}}`)},
	"statements/book_view.sql": {Data: []byte(`--| tier: standard
--| key: id
--| field: id uuid not null
--| field: title text not null
SELECT id, title FROM book WHERE id IN ({{> access.scope}})`)},
	"statements/retitle.sql": {Data: []byte(`--| tier: standard
UPDATE book SET title = {{title}}, {{> sql.guard_set}}
WHERE {{> sql.guard_where}} AND id IN ({{> access.scope}})`)},
	"statements/version.sql": {Data: []byte(`--| tier: standard
SELECT version FROM book WHERE id = {{id:uuid}} AND id IN ({{> access.scope}})`)},
	"statements/create.sql": {Data: []byte(`--| tier: standard
INSERT INTO book (id, shelf_id, title)
SELECT r.id, r.parent_id, {{title}}
FROM access_resource r
WHERE r.id = {{id:uuid}} AND r.id IN ({{> access.scope}})`)},
}

type world struct {
	db    *pgtest.Database
	sess  *sqlate.DB
	store *access.Store
	stmts *query.Statements
	ids   map[string]uuid.UUID
}

var tree = []struct {
	name, parent string
	container    bool
}{
	{"library", "", true},
	{"east", "library", true},
	{"west", "library", true},
	{"east shelf", "east", true},
	{"low shelf", "east", true},
	{"west shelf", "west", true},
	{"atlas", "east shelf", false},
	{"bestiary", "east shelf", false},
	{"codex", "low shelf", false},
	{"diary", "west shelf", false},
	{"archive", "", true},
	{"ledger", "archive", false},
	{"loose page", "", false},
}

var forms = []access.Form{access.Recursive, access.Closure}

func eachForm(t *testing.T, test func(*testing.T, access.Form)) {
	t.Helper()
	for _, form := range forms {
		t.Run(string(form), func(t *testing.T) { test(t, form) })
	}
}

func empty(t *testing.T) *world {
	t.Helper()
	return emptyIn(t, access.Recursive)
}

func emptyIn(t *testing.T, form access.Form) *world {
	t.Helper()
	db := pgtest.Migrated(t, dsnEnv, databasePrefix, access.Migrations(), library)
	catalog := query.MustCatalog(query.Patterns(), access.Patterns(form))
	return &world{
		db:    db,
		sess:  db.Session(),
		store: access.New(postgres.Dialect{}, form),
		stmts: catalog.MustCompile(statements, "statements", postgres.Dialect{}),
		ids:   map[string]uuid.UUID{service: uuid.MustParse(access.ServiceResource)},
	}
}

func filled(t *testing.T) *world {
	t.Helper()
	return filledIn(t, access.Recursive)
}

func filledIn(t *testing.T, form access.Form) *world {
	t.Helper()
	w := emptyIn(t, form)
	for _, r := range tree {
		w.ids[r.name] = uuid.New()
		resource := access.Resource{ID: w.ids[r.name], Container: r.container}
		if r.parent != "" {
			resource.ParentID = w.id(t, r.parent)
		}
		w.must(t, func(tx *sqlate.Tx) error { return w.store.AddResource(t.Context(), tx, resource) })
	}
	return w
}

func (w *world) id(t *testing.T, name string) *uuid.UUID {
	t.Helper()
	id, ok := w.ids[name]
	if !ok {
		t.Fatalf("no resource %q", name)
	}
	return &id
}

func (w *world) run(t *testing.T, fn func(*sqlate.Tx) error) error {
	t.Helper()
	_, err := w.sess.Transact(t.Context(), func(tx *sqlate.Tx) (struct{}, error) { return struct{}{}, fn(tx) }, nil)
	return err
}

func (w *world) must(t *testing.T, fn func(*sqlate.Tx) error) {
	t.Helper()
	if err := w.run(t, fn); err != nil {
		t.Fatal(err)
	}
}

type held struct{ role, on string }

const (
	everywhere = ""
	service    = "service"
)

func (w *world) subject(t *testing.T, kind access.Kind, grants ...held) uuid.UUID {
	t.Helper()
	id := uuid.New()
	w.must(t, func(tx *sqlate.Tx) error {
		if err := w.store.AddSubject(t.Context(), tx, access.Subject{ID: id, Kind: kind}); err != nil {
			return err
		}
		for _, g := range grants {
			grant := access.Grant{SubjectID: id, Role: g.role}
			if g.on != everywhere {
				grant.ResourceID = w.id(t, g.on)
			}
			if err := w.store.AddGrant(t.Context(), tx, grant); err != nil {
				return err
			}
		}
		return nil
	})
	return id
}

func (w *world) join(t *testing.T, group uuid.UUID, members ...uuid.UUID) {
	t.Helper()
	w.must(t, func(tx *sqlate.Tx) error {
		for _, member := range members {
			if err := w.store.AddMembership(t.Context(), tx, access.Membership{GroupID: group, MemberID: member}); err != nil {
				return err
			}
		}
		return nil
	})
}

func (w *world) leave(t *testing.T, group, member uuid.UUID) {
	t.Helper()
	w.must(t, func(tx *sqlate.Tx) error {
		return w.store.RemoveMembership(t.Context(), tx, access.Membership{GroupID: group, MemberID: member})
	})
}

func scope(subject uuid.UUID, capability string) query.Args {
	return query.Args{"access_subject": subject.String(), "access_capability": capability}
}

func (w *world) names(t *testing.T, sess sqlate.Session, statement string, args query.Args) []string {
	t.Helper()
	ids, err := w.stmts.Statement(statement).Scan(query.Scalar[string]).All(t.Context(), sess, args)
	if err != nil {
		t.Fatalf("%s: %v", statement, err)
	}
	names := map[string]string{}
	for name, id := range w.ids {
		names[id.String()] = name
	}
	var out []string
	for _, id := range ids {
		out = append(out, names[id])
	}
	slices.Sort(out)
	return out
}

func (w *world) count(t *testing.T, table string) int {
	t.Helper()
	var n int
	if err := w.db.Pool.QueryRow("SELECT count(*) FROM " + table).Scan(&n); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return n
}

func sorted(names ...string) []string {
	slices.Sort(names)
	return names
}

func TestScope_SelectsWhatTheGrantsReach(t *testing.T) {
	w := filled(t)
	all := slices.Collect(maps.Keys(w.ids))
	w.subject(t, access.Human, held{"curator", everywhere})

	for name, tc := range map[string]struct {
		grants     []held
		capability string
		want       []string
	}{
		"no grant":                                        {nil, read, nil},
		"service-wide":                                    {[]held{{"reader", everywhere}}, read, all},
		"a root and every level beneath it":               {[]held{{"reader", "library"}}, read, []string{"library", "east", "west", "east shelf", "low shelf", "west shelf", "atlas", "bestiary", "codex", "diary"}},
		"a container, not its parent or siblings":         {[]held{{"reader", "east"}}, read, []string{"east", "east shelf", "low shelf", "atlas", "bestiary", "codex"}},
		"the lowest container":                            {[]held{{"reader", "east shelf"}}, read, []string{"east shelf", "atlas", "bestiary"}},
		"one resource, not its container or siblings":     {[]held{{"reader", "atlas"}}, read, []string{"atlas"}},
		"a root that contains nothing":                    {[]held{{"reader", "loose page"}}, read, []string{"loose page"}},
		"a capability the role lacks":                     {[]held{{"reader", everywhere}, {"reader", "atlas"}}, retitle, nil},
		"a role with no capability":                       {[]held{{"cleaner", everywhere}}, read, nil},
		"a capability that does not exist":                {[]held{{"curator", everywhere}}, "book.burn", nil},
		"each capability from its own grant":              {[]held{{"reader", "library"}, {"curator", "atlas"}}, retitle, []string{"atlas"}},
		"two roles on one resource":                       {[]held{{"reader", "atlas"}, {"curator", "atlas"}}, read, []string{"atlas"}},
		"a container, its ancestor, and a resource in it": {[]held{{"reader", "east"}, {"reader", "east shelf"}, {"curator", "atlas"}}, read, []string{"east", "east shelf", "low shelf", "atlas", "bestiary", "codex"}},
		"every level at once":                             {[]held{{"reader", everywhere}, {"curator", everywhere}, {"reader", "library"}, {"reader", "east shelf"}, {"reader", "atlas"}}, read, all},
		"grants that do not overlap":                      {[]held{{"reader", "west shelf"}, {"reader", "ledger"}}, read, []string{"west shelf", "diary", "ledger"}},
	} {
		for _, kind := range []access.Kind{access.Human, access.Machine} {
			t.Run(name+" by a "+string(kind), func(t *testing.T) {
				subject := w.subject(t, kind, tc.grants...)
				got := w.names(t, w.sess, "in_scope", scope(subject, tc.capability))
				if want := sorted(slices.Clone(tc.want)...); !slices.Equal(got, want) {
					t.Errorf("in scope = %q, want %q", got, want)
				}
			})
		}
	}

	t.Run("an ID with no subject", func(t *testing.T) {
		if got := w.names(t, w.sess, "in_scope", scope(uuid.New(), read)); len(got) != 0 {
			t.Errorf("in scope = %q, want nothing", got)
		}
	})
}

func TestScope_AGroupsGrantsReachItsDirectMembers(t *testing.T) {
	w := filled(t)
	all := slices.Collect(maps.Keys(w.ids))
	eastSide := []string{"east", "east shelf", "low shelf", "atlas", "bestiary", "codex"}

	for name, tc := range map[string]struct {
		group, own []held
		capability string
		want       []string
	}{
		"a unit":                              {[]held{{"reader", "east"}}, nil, read, eastSide},
		"a document":                          {[]held{{"reader", "diary"}}, nil, read, []string{"diary"}},
		"service-wide":                        {[]held{{"reader", everywhere}}, nil, read, all},
		"a capability the group's role lacks": {[]held{{"reader", everywhere}}, nil, retitle, nil},
		"the group's and the member's own":    {[]held{{"reader", "east shelf"}}, []held{{"reader", "ledger"}}, read, []string{"east shelf", "atlas", "bestiary", "ledger"}},
		"a capability from the member's own":  {[]held{{"reader", "east"}}, []held{{"curator", "codex"}}, retitle, []string{"codex"}},
		"a capability from the group's":       {[]held{{"curator", "codex"}}, []held{{"reader", "east"}}, retitle, []string{"codex"}},
		"the same resources from both":        {[]held{{"reader", "east"}, {"curator", "atlas"}}, []held{{"reader", "east shelf"}, {"reader", "atlas"}}, read, eastSide},
		"a group that holds nothing":          {nil, []held{{"reader", "atlas"}}, read, []string{"atlas"}},
	} {
		for _, kind := range []access.Kind{access.Human, access.Machine} {
			t.Run(name+" to a "+string(kind), func(t *testing.T) {
				group := w.subject(t, access.Group, tc.group...)
				member, outsider := w.subject(t, kind, tc.own...), w.subject(t, kind)
				w.join(t, group, member)
				want := sorted(slices.Clone(tc.want)...)
				if got := w.names(t, w.sess, "in_scope", scope(member, tc.capability)); !slices.Equal(got, want) {
					t.Errorf("in scope = %q, want %q", got, want)
				}
				if got := w.names(t, w.sess, "in_scope", scope(outsider, tc.capability)); len(got) != 0 {
					t.Errorf("in scope of one outside the group = %q, want nothing", got)
				}
			})
		}
	}

	t.Run("the grants of every group a member belongs to", func(t *testing.T) {
		east, west := w.subject(t, access.Group, held{"reader", "east shelf"}), w.subject(t, access.Group, held{"reader", "west shelf"})
		member := w.subject(t, access.Human)
		w.join(t, east, member)
		w.join(t, west, member)
		if got, want := w.names(t, w.sess, "in_scope", scope(member, read)), sorted("east shelf", "atlas", "bestiary", "west shelf", "diary"); !slices.Equal(got, want) {
			t.Errorf("in scope = %q, want %q", got, want)
		}
	})

	t.Run("not the grants of a group's members", func(t *testing.T) {
		group := w.subject(t, access.Group)
		w.join(t, group, w.subject(t, access.Human, held{"reader", everywhere}))
		if got := w.names(t, w.sess, "in_scope", scope(group, read)); len(got) != 0 {
			t.Errorf("in scope of the group = %q, want nothing", got)
		}
	})
}

func TestRemoveMembership_TakesTheGroupsGrantsAway(t *testing.T) {
	w := filled(t)
	group := w.subject(t, access.Group, held{"reader", "east shelf"})
	member := w.subject(t, access.Machine, held{"reader", "ledger"})
	other := w.subject(t, access.Human)
	w.join(t, group, member, other)
	if got, want := w.names(t, w.sess, "in_scope", scope(member, read)), sorted("east shelf", "atlas", "bestiary", "ledger"); !slices.Equal(got, want) {
		t.Fatalf("in scope as a member = %q, want %q", got, want)
	}

	w.leave(t, group, member)
	if got := w.names(t, w.sess, "in_scope", scope(member, read)); !slices.Equal(got, []string{"ledger"}) {
		t.Errorf("in scope after leaving = %q, want its own grant's alone", got)
	}
	if got, want := w.names(t, w.sess, "in_scope", scope(other, read)), sorted("east shelf", "atlas", "bestiary"); !slices.Equal(got, want) {
		t.Errorf("in scope of the member who stayed = %q, want %q", got, want)
	}

	w.join(t, group, member)
	if got := w.names(t, w.sess, "in_scope", scope(member, read)); len(got) != 4 {
		t.Errorf("in scope after joining again = %q, want the group's grants back", got)
	}
}

func TestMemberships_RefuseADuplicateOrAnAbsentOneAndLeaveTheTransactionUsable(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		w := emptyIn(t, form)
		outer, inner, stranger := w.subject(t, access.Group), w.subject(t, access.Group), w.subject(t, access.Group)
		person, machine := w.subject(t, access.Human), w.subject(t, access.Machine)
		w.join(t, inner, person)
		w.join(t, outer, inner)
		closure := groupClosure(t, w.db)
		refusals := map[string]struct {
			change     func(context.Context, *sqlate.Tx, access.Membership) error
			membership access.Membership
			want       error
		}{
			"a person already a member":          {w.store.AddMembership, access.Membership{GroupID: inner, MemberID: person}, access.ErrMembershipExists},
			"a group already nested":             {w.store.AddMembership, access.Membership{GroupID: outer, MemberID: inner}, access.ErrMembershipExists},
			"a person who isn't a member":        {w.store.RemoveMembership, access.Membership{GroupID: outer, MemberID: person}, access.ErrMembershipMissing},
			"a machine who isn't a member":       {w.store.RemoveMembership, access.Membership{GroupID: inner, MemberID: machine}, access.ErrMembershipMissing},
			"a group that isn't nested":          {w.store.RemoveMembership, access.Membership{GroupID: inner, MemberID: stranger}, access.ErrMembershipMissing},
			"a nesting the other way round":      {w.store.RemoveMembership, access.Membership{GroupID: inner, MemberID: outer}, access.ErrMembershipMissing},
			"a member of a group that isn't one": {w.store.RemoveMembership, access.Membership{GroupID: uuid.New(), MemberID: person}, access.ErrMembershipMissing},
			"a member that doesn't exist":        {w.store.RemoveMembership, access.Membership{GroupID: inner, MemberID: uuid.New()}, access.ErrMembershipMissing},
		}
		for name, tc := range refusals {
			t.Run(name, func(t *testing.T) {
				after := w.subject(t, access.Human)
				err := w.run(t, func(tx *sqlate.Tx) error {
					if err := tc.change(t.Context(), tx, tc.membership); !errors.Is(err, tc.want) {
						t.Errorf("error = %v, want %v", err, tc.want)
					}
					return w.store.AddMembership(t.Context(), tx, access.Membership{GroupID: stranger, MemberID: after})
				})
				if err != nil {
					t.Errorf("the statement after the refusal: %v", err)
				}
			})
		}
		if n := w.count(t, "access_membership"); n != 2+len(refusals) {
			t.Errorf("memberships = %d, want the two first and one after each refusal, %d", n, 2+len(refusals))
		}
		if got := groupClosure(t, w.db); !maps.Equal(got, closure) {
			t.Errorf("group closure = %v, want it as it was, %v", got, closure)
		}
	})
}

func TestAddMembership_Refusals(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		w := emptyIn(t, form)
		group, person, machine, unknown := w.subject(t, access.Group), w.subject(t, access.Human), w.subject(t, access.Machine), uuid.New()
		for name, tc := range map[string]struct {
			membership access.Membership
			want       error
		}{
			"a person as the group":       {access.Membership{GroupID: person, MemberID: machine}, access.ErrGroupRefused},
			"a machine as the group":      {access.Membership{GroupID: machine, MemberID: person}, access.ErrGroupRefused},
			"a group that doesn't exist":  {access.Membership{GroupID: unknown, MemberID: person}, access.ErrGroupRefused},
			"a member that doesn't exist": {access.Membership{GroupID: group, MemberID: unknown}, access.ErrSubjectMissing},
		} {
			t.Run(name, func(t *testing.T) {
				err := w.run(t, func(tx *sqlate.Tx) error { return w.store.AddMembership(t.Context(), tx, tc.membership) })
				if !errors.Is(err, tc.want) {
					t.Errorf("error = %v, want %v", err, tc.want)
				}
			})
		}
		if n := w.count(t, "access_membership"); n != 0 {
			t.Errorf("memberships = %d, want none", n)
		}
	})
}

type book struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

func (w *world) shelve(t *testing.T, titles ...string) {
	t.Helper()
	for _, title := range titles {
		if _, err := w.db.Pool.Exec("INSERT INTO book (id, shelf_id, title) SELECT id, parent_id, $2 FROM access_resource WHERE id = $1", w.ids[title].String(), title); err != nil {
			t.Fatalf("shelve %s: %v", title, err)
		}
	}
}

func (w *world) titles(t *testing.T, subject uuid.UUID) ([]string, int) {
	t.Helper()
	page, err := w.stmts.Statement("book_view").Project(query.Scanner[book]()).List(t.Context(), w.sess, query.Directives{Sort: []query.Sort{{Field: "title"}}}, query.Page{Number: 1, Size: 100}, scope(subject, read))
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	var titles []string
	for _, b := range page.Items {
		titles = append(titles, b.Title)
	}
	return titles, page.Total
}

func TestScope_PagesAndTotalsCountAResourceOnce(t *testing.T) {
	w := filled(t)
	w.shelve(t, "atlas", "bestiary", "codex", "diary")
	subject := w.subject(t, access.Human, held{"reader", "east"}, held{"reader", "east shelf"}, held{"curator", "atlas"})
	view := w.stmts.Statement("book_view").Project(query.Scanner[book]())

	var titles []string
	for number := 1; number <= 3; number++ {
		page, err := view.List(t.Context(), w.sess, query.Directives{Sort: []query.Sort{{Field: "title"}}}, query.Page{Number: number, Size: 1}, scope(subject, read))
		if err != nil {
			t.Fatalf("page %d: %v", number, err)
		}
		if page.Total != 3 || page.More != (number < 3) {
			t.Errorf("page %d: total = %d, more = %t, want 3 and %t", number, page.Total, page.More, number < 3)
		}
		for _, b := range page.Items {
			titles = append(titles, b.Title)
		}
	}
	if want := []string{"atlas", "bestiary", "codex"}; !slices.Equal(titles, want) {
		t.Errorf("titles = %q, want %q", titles, want)
	}
}

func TestScope_PagesAndTotalsCountAResourceReachedThroughAGroupOnce(t *testing.T) {
	w := filled(t)
	w.shelve(t, "atlas", "bestiary", "codex", "diary")
	group := w.subject(t, access.Group, held{"reader", "east"}, held{"curator", "atlas"})
	subject := w.subject(t, access.Human, held{"reader", "east shelf"}, held{"reader", "atlas"})
	w.join(t, group, subject)

	titles, total := w.titles(t, subject)
	if want := []string{"atlas", "bestiary", "codex"}; total != 3 || !slices.Equal(titles, want) {
		t.Errorf("titles = %q with a total of %d, want %q and 3", titles, total, want)
	}
}

func TestScope_DecidesAGuardedUpdate(t *testing.T) {
	w := filled(t)
	w.shelve(t, "atlas", "codex")
	subject := w.subject(t, access.Machine, held{"reader", "library"}, held{"curator", "east shelf"})
	guard := w.stmts.Statement("retitle").Guarded(w.stmts.Statement("version"), "version")
	run := func(name string, version int64) error {
		_, err := guard.Run(t.Context(), w.sess, version, scope(subject, retitle).With("id", w.ids[name].String()).With("title", "new"))
		return err
	}

	if err := run("atlas", 1); err != nil {
		t.Errorf("a book in scope: %v", err)
	}
	if err := run("atlas", 1); !errors.Is(err, query.ErrVersionMismatch) {
		t.Errorf("a stale version in scope = %v, want a version mismatch", err)
	}
	for _, version := range []int64{1, 2} {
		if err := run("codex", version); !errors.Is(err, sql.ErrNoRows) {
			t.Errorf("version %d out of scope = %v, want no row", version, err)
		}
	}
	var title string
	if err := w.db.Pool.QueryRow("SELECT title FROM book WHERE id = $1", w.ids["codex"].String()).Scan(&title); err != nil {
		t.Fatalf("read the book: %v", err)
	}
	if title != "codex" {
		t.Errorf("the book out of scope is titled %q, want it unchanged", title)
	}
}

func TestScope_DecidesACreateThroughTheResourceItAdds(t *testing.T) {
	w := filled(t)
	for name, tc := range map[string]struct {
		grants []held
		parent string
		want   int64
	}{
		"a root, service-wide":               {[]held{{"curator", everywhere}}, "", 1},
		"a root, with a grant on every root": {[]held{{"curator", "library"}, {"curator", "archive"}}, "", 0},
		"a child, service-wide":              {[]held{{"curator", everywhere}}, "east shelf", 1},
		"a child, granted its parent":        {[]held{{"curator", "east shelf"}}, "east shelf", 1},
		"a child, granted an ancestor":       {[]held{{"curator", "library"}}, "east shelf", 1},
		"a child, granted a sibling alone":   {[]held{{"curator", "atlas"}}, "east shelf", 0},
		"a child, without the capability":    {[]held{{"reader", everywhere}}, "east shelf", 0},
	} {
		t.Run(name, func(t *testing.T) {
			subject := w.subject(t, access.Human, tc.grants...)
			resource := access.Resource{ID: uuid.New()}
			if tc.parent != "" {
				resource.ParentID = w.id(t, tc.parent)
			}
			w.must(t, func(tx *sqlate.Tx) error {
				if err := w.store.AddResource(t.Context(), tx, resource); err != nil {
					return err
				}
				created, err := w.stmts.Statement("create").Exec(t.Context(), tx, scope(subject, retitle).With("id", resource.ID.String()).With("title", name))
				if created != tc.want {
					t.Errorf("created %d rows, want %d", created, tc.want)
				}
				return err
			})
		})
	}
}

func TestAddResource_StoresAncestorsOfContainersAlone(t *testing.T) {
	w := filled(t)
	for name, want := range map[string][]string{
		"library":    {"library"},
		"east shelf": {"east shelf", "east", "library"},
		"atlas":      nil,
		"loose page": nil,
	} {
		got := w.names(t, w.sess, "ancestors", query.Args{"id": w.ids[name].String()})
		if !slices.Equal(got, sorted(want...)) {
			t.Errorf("ancestors of %s = %q, want %q", name, got, want)
		}
	}
}

func TestAddResource_Refusals(t *testing.T) {
	w := filled(t)
	before := w.count(t, "access_resource")
	self, unknown := uuid.New(), uuid.New()
	for name, tc := range map[string]struct {
		resource access.Resource
		want     error
	}{
		"a parent that can't contain": {access.Resource{ID: uuid.New(), ParentID: w.id(t, "atlas")}, access.ErrParentRefused},
		"a container under one":       {access.Resource{ID: uuid.New(), ParentID: w.id(t, "atlas"), Container: true}, access.ErrParentRefused},
		"a parent that doesn't exist": {access.Resource{ID: uuid.New(), ParentID: &unknown}, access.ErrParentRefused},
		"itself as its parent":        {access.Resource{ID: self, ParentID: &self, Container: true}, access.ErrParentRefused},
		"an ID in use":                {access.Resource{ID: w.ids["atlas"], ParentID: w.id(t, "west shelf")}, access.ErrResourceExists},
		"an ID in use, unchanged":     {access.Resource{ID: w.ids["east"], ParentID: w.id(t, "library"), Container: true}, access.ErrResourceExists},
	} {
		t.Run(name, func(t *testing.T) {
			err := w.run(t, func(tx *sqlate.Tx) error { return w.store.AddResource(t.Context(), tx, tc.resource) })
			if !errors.Is(err, tc.want) {
				t.Errorf("error = %v, want %v", err, tc.want)
			}
		})
	}
	if after := w.count(t, "access_resource"); after != before {
		t.Errorf("resources = %d, want the %d there were", after, before)
	}
}

func TestAddSubject_Refusals(t *testing.T) {
	w := empty(t)
	taken := w.subject(t, access.Human)
	for name, tc := range map[string]struct {
		subject access.Subject
		want    error
	}{
		"an ID in use":    {access.Subject{ID: taken, Kind: access.Machine}, access.ErrSubjectExists},
		"an unknown kind": {access.Subject{ID: uuid.New(), Kind: "robot"}, access.ErrKindRefused},
		"no kind":         {access.Subject{ID: uuid.New()}, access.ErrKindRefused},
	} {
		t.Run(name, func(t *testing.T) {
			err := w.run(t, func(tx *sqlate.Tx) error { return w.store.AddSubject(t.Context(), tx, tc.subject) })
			if !errors.Is(err, tc.want) {
				t.Errorf("error = %v, want %v", err, tc.want)
			}
		})
	}
	if n := w.count(t, "access_subject"); n != 1 {
		t.Errorf("subjects = %d, want the first alone", n)
	}
}

func TestGrants_RefuseADuplicateOrAnAbsentOneAndLeaveTheTransactionUsable(t *testing.T) {
	w := filled(t)
	subject, other := w.subject(t, access.Human, held{"reader", everywhere}, held{"reader", "atlas"}), w.subject(t, access.Group)
	atlas, unknown := w.id(t, "atlas"), uuid.New()
	refusals := map[string]struct {
		change func(context.Context, *sqlate.Tx, access.Grant) error
		grant  access.Grant
		want   error
	}{
		"a service-wide grant the subject holds":           {w.store.AddGrant, access.Grant{SubjectID: subject, Role: "reader"}, access.ErrGrantExists},
		"a grant the subject holds on a resource":          {w.store.AddGrant, access.Grant{SubjectID: subject, Role: "reader", ResourceID: atlas}, access.ErrGrantExists},
		"a subject that doesn't exist":                     {w.store.AddGrant, access.Grant{SubjectID: unknown, Role: "reader"}, access.ErrSubjectMissing},
		"a role that doesn't exist":                        {w.store.AddGrant, access.Grant{SubjectID: subject, Role: "owner"}, access.ErrRoleMissing},
		"a resource that doesn't exist":                    {w.store.AddGrant, access.Grant{SubjectID: subject, Role: "reader", ResourceID: &unknown}, access.ErrResourceMissing},
		"the removal of a service-wide grant not held":     {w.store.RemoveGrant, access.Grant{SubjectID: other, Role: "reader"}, access.ErrGrantMissing},
		"the removal of a grant held elsewhere":            {w.store.RemoveGrant, access.Grant{SubjectID: subject, Role: "reader", ResourceID: w.id(t, "codex")}, access.ErrGrantMissing},
		"the removal of a grant of another role":           {w.store.RemoveGrant, access.Grant{SubjectID: subject, Role: "curator"}, access.ErrGrantMissing},
		"the removal of a grant naming what doesn't exist": {w.store.RemoveGrant, access.Grant{SubjectID: unknown, Role: "owner", ResourceID: &unknown}, access.ErrGrantMissing},
	}
	for name, tc := range refusals {
		t.Run(name, func(t *testing.T) {
			err := w.run(t, func(tx *sqlate.Tx) error {
				if err := tc.change(t.Context(), tx, tc.grant); !errors.Is(err, tc.want) {
					t.Errorf("error = %v, want %v", err, tc.want)
				}
				return w.store.AddSubject(t.Context(), tx, access.Subject{ID: uuid.New(), Kind: access.Human})
			})
			if err != nil {
				t.Errorf("the statement after the refusal: %v", err)
			}
		})
	}
	if n := w.count(t, "access_grant"); n != 2 {
		t.Errorf("grants = %d, want the first two", n)
	}
	if n := w.count(t, "access_subject"); n != 2+len(refusals) {
		t.Errorf("subjects = %d, want the two first and one after each refusal, %d", n, 2+len(refusals))
	}
}

func TestRemoveGrant_TakesWhatItGaveAway(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		w := filledIn(t, form)
		group := w.subject(t, access.Group, held{"reader", "east shelf"}, held{"curator", "ledger"})
		member := w.subject(t, access.Human, held{"reader", everywhere})
		w.join(t, group, member)
		remove := func(grant access.Grant) {
			t.Helper()
			w.must(t, func(tx *sqlate.Tx) error { return w.store.RemoveGrant(t.Context(), tx, grant) })
		}

		remove(access.Grant{SubjectID: member, Role: "reader"})
		if got, want := w.names(t, w.sess, "in_scope", scope(member, read)), sorted("east shelf", "atlas", "bestiary", "ledger"); !slices.Equal(got, want) {
			t.Errorf("in scope after the service-wide grant goes = %q, want the group's alone, %q", got, want)
		}
		remove(access.Grant{SubjectID: group, Role: "reader", ResourceID: w.id(t, "east shelf")})
		if got := w.names(t, w.sess, "in_scope", scope(member, read)); !slices.Equal(got, []string{"ledger"}) {
			t.Errorf("in scope of the member after the group's grant goes = %q, want the group's other grant's alone", got)
		}
		if got := w.names(t, w.sess, "in_scope", scope(member, retitle)); !slices.Equal(got, []string{"ledger"}) {
			t.Errorf("retitle in scope of the member = %q, want the group's other grant's", got)
		}
		if n := w.count(t, "access_grant"); n != 1 {
			t.Errorf("grants = %d, want the one left", n)
		}
	})
}

func TestAddGrant_Refusals(t *testing.T) {
	w := empty(t)
	subject, unknown := w.subject(t, access.Human), uuid.New()
	for name, tc := range map[string]struct {
		grant access.Grant
		want  error
	}{
		"a subject that doesn't exist":  {access.Grant{SubjectID: unknown, Role: "reader"}, access.ErrSubjectMissing},
		"a role that doesn't exist":     {access.Grant{SubjectID: subject, Role: "owner"}, access.ErrRoleMissing},
		"a resource that doesn't exist": {access.Grant{SubjectID: subject, Role: "reader", ResourceID: &unknown}, access.ErrResourceMissing},
	} {
		t.Run(name, func(t *testing.T) {
			err := w.run(t, func(tx *sqlate.Tx) error { return w.store.AddGrant(t.Context(), tx, tc.grant) })
			if !errors.Is(err, tc.want) {
				t.Errorf("error = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestStore_RowsRollBackWithTheCaller(t *testing.T) {
	w := empty(t)
	tables := []string{
		"access_subject", "access_membership", "access_group_closure", "access_resource", "access_resource_closure", "access_grant",
		"access_label_set", "access_label", "access_subject_label", "access_resource_label",
	}
	before := map[string]int{}
	for _, table := range tables {
		before[table] = w.count(t, table)
	}
	abandoned := errors.New("abandoned")
	subject, group, resource := uuid.New(), uuid.New(), uuid.New()
	w.ids["room"] = resource
	err := w.run(t, func(tx *sqlate.Tx) error {
		if err := errors.Join(
			w.store.AddSubject(t.Context(), tx, access.Subject{ID: subject, Kind: access.Human}),
			w.store.AddSubject(t.Context(), tx, access.Subject{ID: group, Kind: access.Group}),
			w.store.AddMembership(t.Context(), tx, access.Membership{GroupID: group, MemberID: subject}),
			w.store.AddResource(t.Context(), tx, access.Resource{ID: resource, Container: true}),
			w.store.AddGrant(t.Context(), tx, access.Grant{SubjectID: group, Role: "reader", ResourceID: &resource}),
			w.store.AddLabelSet(t.Context(), tx, access.LabelSet{Name: "clearance", Mode: access.All}),
			w.store.AddLabel(t.Context(), tx, access.Label{Name: "hr", Set: "clearance"}),
			w.store.AddSubjectLabel(t.Context(), tx, access.SubjectLabel{SubjectID: group, Label: "hr"}),
			w.store.AddResourceLabel(t.Context(), tx, access.ResourceLabel{ResourceID: resource, Label: "hr"}),
		); err != nil {
			return err
		}
		if got := w.names(t, tx, "in_scope", scope(subject, read)); !slices.Equal(got, []string{"room"}) {
			t.Errorf("in scope before the rollback = %q, want the room", got)
		}
		return abandoned
	})
	if !errors.Is(err, abandoned) {
		t.Fatalf("error = %v, want the caller's", err)
	}
	for _, table := range tables {
		if n := w.count(t, table); n != before[table] {
			t.Errorf("%s holds %d rows after the rollback, want the %d before it", table, n, before[table])
		}
	}
}

func TestMigrations_AConsumersParentMustMatchTheResources(t *testing.T) {
	w := filled(t)
	insert := func(parent string) error {
		_, err := w.sess.ExecContext(t.Context(), "INSERT INTO book (id, shelf_id, title) VALUES ($1, $2, 'Atlas')", w.ids["atlas"].String(), w.ids[parent].String())
		return err
	}
	if err := insert("west shelf"); !errors.Is(err, sqlate.ErrForeignKeyViolation) {
		t.Errorf("another parent = %v, want a foreign key violation", err)
	}
	if err := insert("east shelf"); err != nil {
		t.Errorf("the resource's parent: %v", err)
	}
}

func TestMigrations_RevertAndApplyAgain(t *testing.T) {
	db := pgtest.Create(t, dsnEnv, databasePrefix)
	m, err := migrate.New(db.Session(), []migrate.Set{access.Migrations()}, migrate.Options{})
	if err != nil {
		t.Fatalf("migrate.New: %v", err)
	}
	if err := errors.Join(m.Up(t.Context()), m.Reset(t.Context())); err != nil {
		t.Fatalf("apply and revert: %v", err)
	}
	var left int
	if err := db.Pool.QueryRow("SELECT count(*) FROM information_schema.tables WHERE table_schema = 'public'").Scan(&left); err != nil {
		t.Fatalf("read the tables: %v", err)
	}
	if left != 0 {
		t.Errorf("tables left after the revert = %d, want none", left)
	}
	if err := m.Up(t.Context()); err != nil {
		t.Fatalf("apply again: %v", err)
	}
	if err := access.New(postgres.Dialect{}, access.Recursive).Verify(t.Context(), db.Session()); err != nil {
		t.Errorf("Verify: %v", err)
	}
}

func migrateUp(t *testing.T, db *pgtest.Database, set migrate.Set) {
	t.Helper()
	m, err := migrate.New(db.Session(), []migrate.Set{set}, migrate.Options{})
	if err != nil {
		t.Fatalf("migrate.New: %v", err)
	}
	if err := m.Up(t.Context()); err != nil {
		t.Fatalf("apply: %v", err)
	}
}

func TestMigrations_AnExistingSchemaUpgradesInPlace(t *testing.T) {
	db := pgtest.Create(t, dsnEnv, databasePrefix)
	const beforeGroups = 4
	before := access.Migrations()
	before.Migrations = before.Migrations[:beforeGroups]
	migrateUp(t, db, before)
	person := uuid.New()
	if _, err := db.Pool.Exec("INSERT INTO access_subject (id, kind) VALUES ($1, 'human')", person.String()); err != nil {
		t.Fatalf("add a subject before groups: %v", err)
	}

	migrateUp(t, db, access.Migrations())
	group := uuid.New()
	sess := db.Session()
	store := access.New(postgres.Dialect{}, access.Recursive)
	_, err := sess.Transact(t.Context(), func(tx *sqlate.Tx) (struct{}, error) {
		return struct{}{}, errors.Join(
			store.AddSubject(t.Context(), tx, access.Subject{ID: group, Kind: access.Group}),
			store.AddMembership(t.Context(), tx, access.Membership{GroupID: group, MemberID: person}),
		)
	}, nil)
	if err != nil {
		t.Errorf("a group for the subject from before: %v", err)
	}
}

func groupClosure(t *testing.T, db *pgtest.Database) map[[2]uuid.UUID]bool {
	t.Helper()
	rows, err := db.Pool.Query("SELECT ancestor_id, descendant_id FROM access_group_closure")
	if err != nil {
		t.Fatalf("read the group closure: %v", err)
	}
	defer func() { _ = rows.Close() }()
	pairs := map[[2]uuid.UUID]bool{}
	for rows.Next() {
		var ancestor, descendant string
		if err := rows.Scan(&ancestor, &descendant); err != nil {
			t.Fatalf("read the group closure: %v", err)
		}
		pairs[[2]uuid.UUID{uuid.MustParse(ancestor), uuid.MustParse(descendant)}] = true
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read the group closure: %v", err)
	}
	return pairs
}

func TestMigrations_TheGroupClosureStartsFromTheMembershipsThere(t *testing.T) {
	db := pgtest.Create(t, dsnEnv, databasePrefix)
	const beforeClosure = 6
	before := access.Migrations()
	before.Migrations = before.Migrations[:beforeClosure]
	migrateUp(t, db, before)
	top, left, right, bottom, alone, person := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	for _, id := range []uuid.UUID{top, left, right, bottom, alone} {
		if _, err := db.Pool.Exec("INSERT INTO access_subject (id, kind) VALUES ($1, 'group')", id.String()); err != nil {
			t.Fatalf("add a group: %v", err)
		}
	}
	if _, err := db.Pool.Exec("INSERT INTO access_subject (id, kind) VALUES ($1, 'human')", person.String()); err != nil {
		t.Fatalf("add a person: %v", err)
	}
	for _, m := range [][2]uuid.UUID{{top, left}, {top, right}, {left, bottom}, {right, bottom}, {bottom, person}} {
		if _, err := db.Pool.Exec("INSERT INTO access_membership (group_id, member_id) VALUES ($1, $2)", m[0].String(), m[1].String()); err != nil {
			t.Fatalf("add a membership: %v", err)
		}
	}

	migrateUp(t, db, access.Migrations())
	want := map[[2]uuid.UUID]bool{}
	for _, pair := range [][2]uuid.UUID{
		{top, top}, {left, left}, {right, right}, {bottom, bottom}, {alone, alone},
		{top, left}, {top, right}, {top, bottom}, {left, bottom}, {right, bottom},
	} {
		want[pair] = true
	}
	if got := groupClosure(t, db); !maps.Equal(got, want) {
		t.Errorf("group closure = %v, want %v", got, want)
	}
	store := access.New(postgres.Dialect{}, access.Closure)
	_, err := db.Session().Transact(t.Context(), func(tx *sqlate.Tx) (struct{}, error) {
		return struct{}{}, store.AddMembership(t.Context(), tx, access.Membership{GroupID: bottom, MemberID: top})
	}, nil)
	if !errors.Is(err, access.ErrCycleRefused) {
		t.Errorf("a nesting the memberships from before make a cycle = %v, want %v", err, access.ErrCycleRefused)
	}
}
