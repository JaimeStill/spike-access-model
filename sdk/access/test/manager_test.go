//go:build integration

package access_test

import (
	"errors"
	"slices"
	"testing"
	"uuid"

	"github.com/standards-lab/sqlate"
	"github.com/standards-lab/sqlate/query"

	"github.com/JaimeStill/spike-access-model/sdk/access"
)

func managed(t *testing.T, form access.Form) (*world, *access.Manager) {
	t.Helper()
	w := filledIn(t, form)
	return w, access.NewManager(w.store, manage)
}

func ids(subjects []access.Subject) []uuid.UUID {
	out := make([]uuid.UUID, len(subjects))
	for i, s := range subjects {
		out[i] = s.ID
	}
	slices.SortFunc(out, uuid.UUID.Compare)
	return out
}

func everySubject(t *testing.T, w *world) []uuid.UUID {
	t.Helper()
	rows, err := w.db.Pool.Query("SELECT id FROM access_subject ORDER BY id")
	if err != nil {
		t.Fatalf("read the subjects: %v", err)
	}
	defer func() { _ = rows.Close() }()
	var out []uuid.UUID
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatalf("read the subjects: %v", err)
		}
		out = append(out, uuid.MustParse(id))
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read the subjects: %v", err)
	}
	return out
}

func TestManager_CreatesEachKindForAServiceWideManager(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		w, m := managed(t, form)
		administrator := w.subject(t, access.Human, held{"administrator", everywhere})
		group := w.subject(t, access.Group, held{"administrator", everywhere})
		member := w.subject(t, access.Machine)
		w.join(t, group, member)

		for _, caller := range []uuid.UUID{administrator, member} {
			for _, kind := range []access.Kind{access.Human, access.Machine, access.Group} {
				var created access.Subject
				w.must(t, func(tx *sqlate.Tx) (err error) {
					created, err = m.CreateSubject(t.Context(), tx, caller, kind)
					return err
				})
				if created.Kind != kind || created.ID[6]>>4 != 7 {
					t.Errorf("created = %+v, want a %s under a UUIDv7", created, kind)
				}
				if !slices.Contains(everySubject(t, w), created.ID) {
					t.Errorf("the %s %s was not stored", kind, created.ID)
				}
			}
		}
	})
}

func TestManager_RefusesACallerWithoutServiceWideManagementBeforeAnythingElse(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		w, m := managed(t, form)
		group := w.subject(t, access.Group, held{"administrator", "library"})
		member := w.subject(t, access.Human)
		w.join(t, group, member)
		callers := map[string]uuid.UUID{
			"an ID with no subject":                        uuid.New(),
			"a subject with no grant":                      w.subject(t, access.Human),
			"a reader of everything":                       w.subject(t, access.Human, held{"reader", everywhere}, held{"curator", everywhere}),
			"an administrator of a resource":               w.subject(t, access.Human, held{"administrator", "library"}),
			"a member of a group administering a resource": member,
		}
		before := everySubject(t, w)
		for name, caller := range callers {
			for _, kind := range []access.Kind{access.Human, "robot"} {
				t.Run(name+", "+string(kind), func(t *testing.T) {
					err := w.run(t, func(tx *sqlate.Tx) error {
						_, err := m.CreateSubject(t.Context(), tx, caller, kind)
						if !errors.Is(err, access.ErrRefused) {
							t.Errorf("error = %v, want %v", err, access.ErrRefused)
						}
						_, err = m.Subjects(t.Context(), tx, caller, access.Read{Page: query.Page{Number: 1, Size: 10}})
						return err
					})
					if err != nil {
						t.Errorf("the transaction after the refusal: %v", err)
					}
				})
			}
		}
		if got := everySubject(t, w); !slices.Equal(got, before) {
			t.Errorf("subjects = %v, want them unchanged from %v", got, before)
		}
	})
}

func TestManager_RefusesAnUnknownKindForAManagerAndLeavesTheTransactionUsable(t *testing.T) {
	w, m := managed(t, access.Recursive)
	administrator := w.subject(t, access.Human, held{"administrator", everywhere})
	before := everySubject(t, w)
	w.must(t, func(tx *sqlate.Tx) error {
		for _, kind := range []access.Kind{"robot", ""} {
			if _, err := m.CreateSubject(t.Context(), tx, administrator, kind); !errors.Is(err, access.ErrKindRefused) {
				t.Errorf("kind %q: error = %v, want %v", kind, err, access.ErrKindRefused)
			}
		}
		_, err := m.CreateSubject(t.Context(), tx, administrator, access.Human)
		return err
	})
	if got := everySubject(t, w); len(got) != len(before)+1 {
		t.Errorf("subjects = %d, want the %d before and the human", len(got), len(before))
	}
}

func TestManager_ListsEverySubjectToAServiceWideManagerAlone(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		w, m := managed(t, form)
		group := w.subject(t, access.Group, held{"administrator", everywhere})
		member := w.subject(t, access.Human)
		w.join(t, group, member)
		w.subject(t, access.Machine)
		w.subject(t, access.Group)
		resourceAdministrator := w.subject(t, access.Human, held{"administrator", "library"})
		all := everySubject(t, w)

		first := access.Read{Directives: query.Directives{Sort: []query.Sort{{Field: "id"}}}, Page: query.Page{Number: 1, Size: 2}}
		var listed []access.Subject
		page, err := m.Subjects(t.Context(), w.sess, member, first)
		for err == nil {
			if page.Total != len(all) {
				t.Errorf("total = %d, want %d", page.Total, len(all))
			}
			listed = append(listed, page.Items...)
			if !page.More {
				break
			}
			page, err = m.Subjects(t.Context(), w.sess, member, access.Read{Directives: first.Directives, Page: first.Page, After: page.Next})
		}
		if err != nil {
			t.Fatalf("Subjects: %v", err)
		}
		if got := ids(listed); !slices.Equal(got, all) {
			t.Errorf("listed = %v, want %v", got, all)
		}

		groups, err := m.Subjects(t.Context(), w.sess, member, access.Read{
			Directives: query.Directives{Filters: []query.Filter{{Field: "kind", Op: query.OpEq, Value: "group"}}},
			Page:       query.Page{Number: 1, Size: 10},
		})
		if err != nil {
			t.Fatalf("Subjects of a kind: %v", err)
		}
		if groups.Total != 2 || len(groups.Items) != 2 || groups.Items[0].Kind != access.Group || groups.Items[1].Kind != access.Group {
			t.Errorf("groups = %+v, want the two groups", groups)
		}

		for _, caller := range []uuid.UUID{resourceAdministrator, uuid.New()} {
			refused, err := m.Subjects(t.Context(), w.sess, caller, first)
			if err != nil || len(refused.Items) != 0 || refused.Total != 0 || refused.More {
				t.Errorf("Subjects for %s = %+v, %v, want an empty page with a total of 0", caller, refused, err)
			}
		}
	})
}

func TestManager_RefusesALikeFilterOnAFieldThatIsNotText(t *testing.T) {
	w, m := managed(t, access.Recursive)
	administrator := w.subject(t, access.Human, held{"administrator", everywhere})
	for _, filter := range []query.Filter{{Field: "id", Op: query.OpLike, Value: "%"}, {Field: "rank", Op: query.OpEq, Value: "1"}} {
		_, err := m.Subjects(t.Context(), w.sess, administrator, access.Read{
			Directives: query.Directives{Filters: []query.Filter{filter}},
			Page:       query.Page{Number: 1, Size: 10},
		})
		if !errors.Is(err, query.ErrDirectives) {
			t.Errorf("filter %+v: error = %v, want %v", filter, err, query.ErrDirectives)
		}
	}
	page, err := m.Subjects(t.Context(), w.sess, administrator, access.Read{
		Directives: query.Directives{Filters: []query.Filter{{Field: "kind", Op: query.OpLike, Value: "hu%"}}},
		Page:       query.Page{Number: 1, Size: 10},
	})
	if err != nil || page.Total != 1 || page.Items[0].ID != administrator {
		t.Errorf("a like filter on kind = %+v, %v, want the administrator", page, err)
	}
}

func TestServiceResource_TakesNoGrantOrLabel(t *testing.T) {
	w := labeledIn(t, access.Recursive)
	subject := w.subject(t, access.Human)
	target := w.id(t, service)
	labels := w.count(t, "access_resource_label")
	w.must(t, func(tx *sqlate.Tx) error {
		if err := w.store.AddGrant(t.Context(), tx, access.Grant{SubjectID: subject, Role: "administrator", ResourceID: target}); !errors.Is(err, access.ErrTargetRefused) {
			t.Errorf("a grant: error = %v, want %v", err, access.ErrTargetRefused)
		}
		if err := w.store.AddResourceLabel(t.Context(), tx, access.ResourceLabel{ResourceID: *target, Label: "hr"}); !errors.Is(err, access.ErrTargetRefused) {
			t.Errorf("a label: error = %v, want %v", err, access.ErrTargetRefused)
		}
		return w.store.AddGrant(t.Context(), tx, access.Grant{SubjectID: subject, Role: "administrator"})
	})
	if n := w.count(t, "access_resource_label"); n != labels {
		t.Errorf("resource labels = %d, want the %d before", n, labels)
	}
	if got := w.names(t, w.sess, "in_scope", scope(subject, manage)); !slices.Contains(got, service) {
		t.Errorf("in scope = %q, want the service resource under the service-wide grant", got)
	}
}
