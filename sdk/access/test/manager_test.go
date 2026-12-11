//go:build integration

package access_test

import (
	"context"
	"errors"
	"maps"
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
	return w, access.NewManager(w.store, manage, share, shareable)
}

var shareable = []string{"reader", "curator"}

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

func TestManager_AuthorizesServiceWideManagementAlone(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		w, m := managed(t, form)
		managers := w.subject(t, access.Group, held{"administrator", everywhere})
		nested := w.subject(t, access.Group)
		member := w.subject(t, access.Machine)
		w.join(t, managers, nested)
		w.join(t, nested, member)
		resourceManagers := w.subject(t, access.Group, held{"administrator", "library"})
		resourceMember := w.subject(t, access.Human)
		w.join(t, resourceManagers, resourceMember)
		for name, tc := range map[string]struct {
			caller uuid.UUID
			want   error
		}{
			"a service-wide administrator":                        {w.subject(t, access.Human, held{"administrator", everywhere}), nil},
			"a member of a service-wide administrators' subgroup": {member, nil},
			"an ID with no subject":                               {uuid.New(), access.ErrRefused},
			"a subject with no grant":                             {w.subject(t, access.Human), access.ErrRefused},
			"a reader of everything":                              {w.subject(t, access.Human, held{"reader", everywhere}), access.ErrRefused},
			"an administrator of a resource":                      {w.subject(t, access.Human, held{"administrator", "library"}), access.ErrRefused},
			"a member of a group administering a resource":        {resourceMember, access.ErrRefused},
		} {
			t.Run(name, func(t *testing.T) {
				err := w.run(t, func(tx *sqlate.Tx) error {
					if err := m.AuthorizeService(t.Context(), tx, tc.caller); !errors.Is(err, tc.want) {
						t.Errorf("AuthorizeService = %v, want %v", err, tc.want)
					}
					_, err := m.Subjects(t.Context(), tx, tc.caller, access.Read{Page: query.Page{Number: 1, Size: 10}})
					return err
				})
				if err != nil {
					t.Errorf("the transaction after the check: %v", err)
				}
			})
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

func memberships(t *testing.T, w *world) map[access.Membership]bool {
	t.Helper()
	rows, err := w.db.Pool.Query("SELECT group_id, member_id FROM access_membership")
	if err != nil {
		t.Fatalf("read the memberships: %v", err)
	}
	defer func() { _ = rows.Close() }()
	out := map[access.Membership]bool{}
	for rows.Next() {
		var group, member string
		if err := rows.Scan(&group, &member); err != nil {
			t.Fatalf("read the memberships: %v", err)
		}
		out[access.Membership{GroupID: uuid.MustParse(group), MemberID: uuid.MustParse(member)}] = true
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read the memberships: %v", err)
	}
	return out
}

func closureOf(t *testing.T, w *world) map[[2]uuid.UUID]bool {
	t.Helper()
	groups := map[uuid.UUID]bool{}
	for _, id := range everySubject(t, w) {
		var kind string
		if err := w.db.Pool.QueryRow("SELECT kind FROM access_subject WHERE id = $1", id.String()).Scan(&kind); err != nil {
			t.Fatalf("read a subject's kind: %v", err)
		}
		groups[id] = kind == string(access.Group)
	}
	pairs := map[[2]uuid.UUID]bool{}
	for id, group := range groups {
		if group {
			pairs[[2]uuid.UUID{id, id}] = true
		}
	}
	for grew := true; grew; {
		grew = false
		for m := range memberships(t, w) {
			if !groups[m.MemberID] {
				continue
			}
			for pair := range pairs {
				next := [2]uuid.UUID{pair[0], m.MemberID}
				if pair[1] == m.GroupID && !pairs[next] {
					pairs[next], grew = true, true
				}
			}
		}
	}
	return pairs
}

func (w *world) assertClosure(t *testing.T) {
	t.Helper()
	if got, want := groupClosure(t, w.db), closureOf(t, w); !maps.Equal(got, want) {
		t.Errorf("group closure = %v, want %v", got, want)
	}
}

func TestManager_AddsAndRemovesMembershipsForAServiceWideManager(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		w, m := managed(t, form)
		administrators := w.subject(t, access.Group, held{"administrator", everywhere})
		administrator := w.subject(t, access.Human)
		w.join(t, administrators, administrator)
		outer := w.subject(t, access.Group, held{"reader", "west"})
		inner := w.subject(t, access.Group, held{"reader", "east shelf"})
		person, machine := w.subject(t, access.Human), w.subject(t, access.Machine)

		change := func(run func(context.Context, *sqlate.Tx, uuid.UUID, access.Membership) error, group, member uuid.UUID) {
			t.Helper()
			w.must(t, func(tx *sqlate.Tx) error {
				return run(t.Context(), tx, administrator, access.Membership{GroupID: group, MemberID: member})
			})
			w.assertClosure(t)
		}
		reach := func(subject uuid.UUID, want ...string) {
			t.Helper()
			if got := w.names(t, w.sess, "in_scope", scope(subject, read)); !slices.Equal(got, sorted(want...)) {
				t.Errorf("in scope = %q, want %q", got, sorted(want...))
			}
		}
		eastShelf := []string{"east shelf", "atlas", "bestiary"}
		west := []string{"west", "west shelf", "diary"}

		change(m.AddMembership, inner, person)
		change(m.AddMembership, inner, machine)
		reach(person, eastShelf...)
		change(m.AddMembership, outer, inner)
		reach(person, append(slices.Clone(eastShelf), west...)...)
		reach(machine, append(slices.Clone(eastShelf), west...)...)

		change(m.RemoveMembership, outer, inner)
		reach(person, eastShelf...)
		change(m.RemoveMembership, inner, person)
		reach(person)
		reach(machine, eastShelf...)
		if got, want := memberships(t, w), map[access.Membership]bool{{GroupID: administrators, MemberID: administrator}: true, {GroupID: inner, MemberID: machine}: true}; !maps.Equal(got, want) {
			t.Errorf("memberships = %v, want %v", got, want)
		}
	})
}

func TestManager_RefusesMembershipChangesFromACallerWithoutServiceWideManagement(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		w, m := managed(t, form)
		group := w.subject(t, access.Group, held{"administrator", "library"})
		member := w.subject(t, access.Human)
		w.join(t, group, member)
		callers := map[string]uuid.UUID{
			"an ID with no subject":                        uuid.New(),
			"a reader of everything":                       w.subject(t, access.Human, held{"reader", everywhere}, held{"curator", everywhere}),
			"an administrator of a resource":               w.subject(t, access.Human, held{"administrator", "library"}),
			"a member of a group administering a resource": member,
		}
		person := w.subject(t, access.Human)
		changes := map[string]struct {
			remove     bool
			membership access.Membership
		}{
			"a valid add":            {false, access.Membership{GroupID: group, MemberID: person}},
			"a duplicate":            {false, access.Membership{GroupID: group, MemberID: member}},
			"a missing group":        {false, access.Membership{GroupID: uuid.New(), MemberID: person}},
			"a cycle":                {false, access.Membership{GroupID: group, MemberID: group}},
			"a valid removal":        {true, access.Membership{GroupID: group, MemberID: member}},
			"an absent membership":   {true, access.Membership{GroupID: group, MemberID: person}},
			"a removal from nothing": {true, access.Membership{GroupID: uuid.New(), MemberID: uuid.New()}},
		}
		before, closure := memberships(t, w), groupClosure(t, w.db)
		for name, caller := range callers {
			for change, tc := range changes {
				t.Run(name+", "+change, func(t *testing.T) {
					err := w.run(t, func(tx *sqlate.Tx) error {
						run := m.AddMembership
						if tc.remove {
							run = m.RemoveMembership
						}
						if err := run(t.Context(), tx, caller, tc.membership); !errors.Is(err, access.ErrRefused) {
							t.Errorf("error = %v, want %v", err, access.ErrRefused)
						}
						_, err := m.Members(t.Context(), tx, caller, group, access.Read{Page: query.Page{Number: 1, Size: 10}})
						return err
					})
					if err != nil {
						t.Errorf("the transaction after the refusal: %v", err)
					}
				})
			}
		}
		if got := memberships(t, w); !maps.Equal(got, before) {
			t.Errorf("memberships = %v, want them unchanged from %v", got, before)
		}
		if got := groupClosure(t, w.db); !maps.Equal(got, closure) {
			t.Errorf("group closure = %v, want it unchanged from %v", got, closure)
		}
	})
}

func TestManager_RefusesEachMembershipConflictForAManagerAndLeavesTheTransactionUsable(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		w, m := managed(t, form)
		administrator := w.subject(t, access.Human, held{"administrator", everywhere})
		outer, inner := w.subject(t, access.Group), w.subject(t, access.Group)
		person, outsider := w.subject(t, access.Human), w.subject(t, access.Machine)
		w.join(t, outer, inner)
		w.join(t, inner, person)
		before, closure := memberships(t, w), groupClosure(t, w.db)

		for name, tc := range map[string]struct {
			remove     bool
			membership access.Membership
			want       error
		}{
			"a missing group":         {false, access.Membership{GroupID: uuid.New(), MemberID: person}, access.ErrGroupRefused},
			"a group that is a human": {false, access.Membership{GroupID: person, MemberID: outsider}, access.ErrGroupRefused},
			"a missing member":        {false, access.Membership{GroupID: inner, MemberID: uuid.New()}, access.ErrSubjectMissing},
			"a duplicate":             {false, access.Membership{GroupID: inner, MemberID: person}, access.ErrMembershipExists},
			"a group in itself":       {false, access.Membership{GroupID: inner, MemberID: inner}, access.ErrCycleRefused},
			"a cycle through another": {false, access.Membership{GroupID: inner, MemberID: outer}, access.ErrCycleRefused},
			"an absent membership":    {true, access.Membership{GroupID: outer, MemberID: person}, access.ErrMembershipMissing},
			"a missing group removed": {true, access.Membership{GroupID: uuid.New(), MemberID: person}, access.ErrMembershipMissing},
		} {
			t.Run(name, func(t *testing.T) {
				w.must(t, func(tx *sqlate.Tx) error {
					run := m.AddMembership
					if tc.remove {
						run = m.RemoveMembership
					}
					if err := run(t.Context(), tx, administrator, tc.membership); !errors.Is(err, tc.want) {
						t.Errorf("error = %v, want %v", err, tc.want)
					}
					_, err := m.Members(t.Context(), tx, administrator, inner, access.Read{Page: query.Page{Number: 1, Size: 10}})
					return err
				})
			})
		}
		if got := memberships(t, w); !maps.Equal(got, before) {
			t.Errorf("memberships = %v, want them unchanged from %v", got, before)
		}
		if got := groupClosure(t, w.db); !maps.Equal(got, closure) {
			t.Errorf("group closure = %v, want it unchanged from %v", got, closure)
		}
	})
}

func TestManager_ListsAGroupsMembersToAServiceWideManagerAlone(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		w, m := managed(t, form)
		administrator := w.subject(t, access.Human, held{"administrator", everywhere})
		group, nested, person := w.subject(t, access.Group), w.subject(t, access.Group), w.subject(t, access.Human)
		direct := []uuid.UUID{nested, person, w.subject(t, access.Human), w.subject(t, access.Machine), w.subject(t, access.Human)}
		w.join(t, group, direct...)
		w.join(t, nested, w.subject(t, access.Human))
		slices.SortFunc(direct, uuid.UUID.Compare)

		first := access.Read{Directives: query.Directives{Sort: []query.Sort{{Field: "id"}}}, Page: query.Page{Number: 1, Size: 2}}
		var listed []access.Subject
		page, err := m.Members(t.Context(), w.sess, administrator, group, first)
		for err == nil {
			if page.Total != len(direct) {
				t.Errorf("total = %d, want %d", page.Total, len(direct))
			}
			listed = append(listed, page.Items...)
			if !page.More {
				break
			}
			page, err = m.Members(t.Context(), w.sess, administrator, group, access.Read{Directives: first.Directives, Page: first.Page, After: page.Next})
		}
		if err != nil {
			t.Fatalf("Members: %v", err)
		}
		if got := ids(listed); !slices.Equal(got, direct) {
			t.Errorf("listed = %v, want the direct members %v", got, direct)
		}

		humans, err := m.Members(t.Context(), w.sess, administrator, group, access.Read{
			Directives: query.Directives{Filters: []query.Filter{{Field: "kind", Op: query.OpEq, Value: "human"}}},
			Page:       query.Page{Number: 2, Size: 2},
		})
		if err != nil || humans.Total != 3 || len(humans.Items) != 1 || humans.Items[0].Kind != access.Human {
			t.Errorf("the second page of humans = %+v, %v, want the last of 3", humans, err)
		}
		if _, err := m.Members(t.Context(), w.sess, administrator, group, access.Read{
			Directives: query.Directives{Filters: []query.Filter{{Field: "id", Op: query.OpLike, Value: "%"}}},
			Page:       query.Page{Number: 1, Size: 2},
		}); !errors.Is(err, query.ErrDirectives) {
			t.Errorf("a like filter on the ID: error = %v, want %v", err, query.ErrDirectives)
		}

		for name, tc := range map[string]struct{ caller, group uuid.UUID }{
			"a group that does not exist":     {administrator, uuid.New()},
			"a subject that is not a group":   {administrator, person},
			"a caller who manages a resource": {w.subject(t, access.Human, held{"administrator", "library"}), group},
			"a reader of everything":          {w.subject(t, access.Human, held{"reader", everywhere}), group},
			"an ID with no subject":           {uuid.New(), group},
			"a member of the group":           {person, group},
		} {
			page, err := m.Members(t.Context(), w.sess, tc.caller, tc.group, first)
			if err != nil || len(page.Items) != 0 || page.Total != 0 || page.More {
				t.Errorf("%s: Members = %+v, %v, want an empty page with a total of 0", name, page, err)
			}
		}
	})
}
