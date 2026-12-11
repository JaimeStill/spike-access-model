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

type granted struct {
	subject uuid.UUID
	role    string
	on      string
}

func (w *world) nameOf(id *uuid.UUID) string {
	if id == nil {
		return everywhere
	}
	for name, known := range w.ids {
		if known == *id {
			return name
		}
	}
	return id.String()
}

func (w *world) grantOf(g granted) access.Grant {
	grant := access.Grant{SubjectID: g.subject, Role: g.role}
	if g.on != everywhere {
		id := w.ids[g.on]
		grant.ResourceID = &id
	}
	return grant
}

func (w *world) everyGrant(t *testing.T) map[granted]bool {
	t.Helper()
	rows, err := w.db.Pool.Query("SELECT subject_id, role, resource_id FROM access_grant")
	if err != nil {
		t.Fatalf("read the grants: %v", err)
	}
	defer func() { _ = rows.Close() }()
	out := map[granted]bool{}
	for rows.Next() {
		var subject, role string
		var resource *string
		if err := rows.Scan(&subject, &role, &resource); err != nil {
			t.Fatalf("read the grants: %v", err)
		}
		g := granted{subject: uuid.MustParse(subject), role: role}
		if resource != nil {
			g.on = w.nameOf(new(uuid.MustParse(*resource)))
		}
		out[g] = true
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read the grants: %v", err)
	}
	return out
}

func (w *world) listed(t *testing.T, m *access.Manager, caller uuid.UUID, filters ...query.Filter) map[granted]bool {
	t.Helper()
	first := access.Read{Directives: query.Directives{Filters: filters}, Page: query.Page{Number: 1, Size: 2}}
	out := map[granted]bool{}
	total := -1
	page, err := m.Grants(t.Context(), w.sess, caller, first)
	for err == nil {
		if total >= 0 && page.Total != total {
			t.Errorf("total = %d, want the first page's %d", page.Total, total)
		}
		total = page.Total
		for _, g := range page.Items {
			out[granted{subject: g.SubjectID, role: g.Role, on: w.nameOf(g.ResourceID)}] = true
		}
		if !page.More {
			break
		}
		if page.Next == "" {
			t.Fatalf("page = %+v, want a cursor", page)
		}
		page, err = m.Grants(t.Context(), w.sess, caller, access.Read{Directives: first.Directives, Page: first.Page, After: page.Next})
	}
	if err != nil {
		t.Fatalf("Grants: %v", err)
	}
	if total != len(out) {
		t.Errorf("total = %d, want the %d listed", total, len(out))
	}
	return out
}

func TestManager_AResourcesManagerGrantsBeneathIt(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		w, m := managed(t, form)
		managers := w.subject(t, access.Group, held{"administrator", "east"})
		manager := w.subject(t, access.Human)
		w.join(t, managers, manager)
		person, deputy := w.subject(t, access.Human), w.subject(t, access.Machine)
		change := func(run func(context.Context, *sqlate.Tx, uuid.UUID, access.Grant) error, g granted) {
			t.Helper()
			w.must(t, func(tx *sqlate.Tx) error { return run(t.Context(), tx, manager, w.grantOf(g)) })
		}
		reach := func(subject uuid.UUID, capability string, want ...string) {
			t.Helper()
			if got := w.names(t, w.sess, "in_scope", scope(subject, capability)); !slices.Equal(got, sorted(want...)) {
				t.Errorf("in scope = %q, want %q", got, sorted(want...))
			}
		}

		change(m.AddGrant, granted{person, "reader", "east shelf"})
		change(m.AddGrant, granted{person, "curator", "codex"})
		change(m.AddGrant, granted{person, "reader", "east"})
		reach(person, read, "east", "east shelf", "low shelf", "atlas", "bestiary", "codex")
		reach(person, retitle, "codex")

		change(m.AddGrant, granted{deputy, "administrator", "low shelf"})
		reach(deputy, manage, "low shelf", "codex")
		w.must(t, func(tx *sqlate.Tx) error {
			return m.AddGrant(t.Context(), tx, deputy, w.grantOf(granted{person, "reader", "low shelf"}))
		})

		change(m.RemoveGrant, granted{person, "reader", "east"})
		reach(person, read, "east shelf", "low shelf", "atlas", "bestiary", "codex")
		change(m.RemoveGrant, granted{person, "reader", "east shelf"})
		change(m.RemoveGrant, granted{person, "curator", "codex"})
		reach(person, read, "low shelf", "codex")
		reach(person, retitle)

		want := map[granted]bool{
			{managers, "administrator", "east"}:    true,
			{deputy, "administrator", "low shelf"}: true,
			{person, "reader", "low shelf"}:        true,
		}
		if got := w.everyGrant(t); !maps.Equal(got, want) {
			t.Errorf("grants = %v, want %v", got, want)
		}
	})
}

func TestManager_ServiceWideManagementGrantsServiceWide(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		w, m := managed(t, form)
		administrator := w.subject(t, access.Human, held{"administrator", everywhere})
		person := w.subject(t, access.Human)
		for _, g := range []granted{{person, "reader", everywhere}, {person, "administrator", everywhere}, {person, "curator", "loose page"}} {
			w.must(t, func(tx *sqlate.Tx) error { return m.AddGrant(t.Context(), tx, administrator, w.grantOf(g)) })
		}
		if got := w.names(t, w.sess, "in_scope", scope(person, read)); len(got) != len(tree)+1 {
			t.Errorf("in scope = %q, want every resource and the service resource", got)
		}
		w.must(t, func(tx *sqlate.Tx) error {
			return m.RemoveGrant(t.Context(), tx, administrator, w.grantOf(granted{person, "reader", everywhere}))
		})
		if got := w.names(t, w.sess, "in_scope", scope(person, read)); !slices.Equal(got, []string{"loose page"}) {
			t.Errorf("in scope after the removal = %q, want the loose page alone", got)
		}
	})
}

func TestManager_RefusesAGrantOutsideWhatTheCallerManagesBeforeAnythingElse(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		w, m := managed(t, form)
		eastManager := w.subject(t, access.Human, held{"administrator", "east"})
		group := w.subject(t, access.Group, held{"administrator", "east"})
		member := w.subject(t, access.Human)
		w.join(t, group, member)
		person := w.subject(t, access.Human, held{"reader", "west"}, held{"reader", everywhere})
		unknown := uuid.New()
		w.ids["unknown"] = unknown

		outside := map[string]granted{
			"a sibling":                     {person, "reader", "west"},
			"an ancestor":                   {person, "reader", "library"},
			"another root":                  {person, "reader", "archive"},
			"a resource that doesn't exist": {person, "reader", "unknown"},
			"the service resource":          {person, "reader", service},
			"the service":                   {person, "reader", everywhere},
			"a missing subject outside":     {uuid.New(), "reader", "west"},
			"a missing role outside":        {person, "owner", "west"},
		}
		callers := map[string]uuid.UUID{
			"the manager of east":             eastManager,
			"a member of a group managing it": member,
		}
		others := map[string]uuid.UUID{
			"an ID with no subject":  uuid.New(),
			"a reader of everything": w.subject(t, access.Human, held{"reader", everywhere}, held{"curator", everywhere}),
			"the manager of west":    w.subject(t, access.Human, held{"administrator", "west"}),
			"the manager of a shelf": w.subject(t, access.Human, held{"administrator", "east shelf"}),
		}
		before := w.everyGrant(t)
		for name, caller := range callers {
			for what, g := range outside {
				for verb, run := range map[string]func(context.Context, *sqlate.Tx, uuid.UUID, access.Grant) error{"add": m.AddGrant, "remove": m.RemoveGrant} {
					t.Run(verb+" as "+name+", "+what, func(t *testing.T) {
						err := w.run(t, func(tx *sqlate.Tx) error {
							if err := run(t.Context(), tx, caller, w.grantOf(g)); !errors.Is(err, access.ErrRefused) {
								t.Errorf("error = %v, want %v", err, access.ErrRefused)
							}
							_, err := m.Grants(t.Context(), tx, caller, access.Read{Page: query.Page{Number: 1, Size: 10}})
							return err
						})
						if err != nil {
							t.Errorf("the transaction after the refusal: %v", err)
						}
					})
				}
			}
		}

		for name, caller := range others {
			t.Run(name, func(t *testing.T) {
				w.must(t, func(tx *sqlate.Tx) error {
					if err := m.AddGrant(t.Context(), tx, caller, w.grantOf(granted{person, "reader", "east"})); !errors.Is(err, access.ErrRefused) {
						t.Errorf("error = %v, want %v", err, access.ErrRefused)
					}
					return nil
				})
			})
		}
		if got := w.everyGrant(t); !maps.Equal(got, before) {
			t.Errorf("grants = %v, want them unchanged from %v", got, before)
		}
	})
}

func TestManager_RefusesEachGrantConflictForAManagerAndLeavesTheTransactionUsable(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		w, m := managed(t, form)
		eastManager := w.subject(t, access.Human, held{"administrator", "east"})
		administrator := w.subject(t, access.Human, held{"administrator", everywhere})
		person := w.subject(t, access.Human, held{"reader", "east shelf"}, held{"reader", everywhere})
		before := w.everyGrant(t)

		for name, tc := range map[string]struct {
			caller uuid.UUID
			remove bool
			grant  granted
			want   error
		}{
			"a missing subject":               {eastManager, false, granted{uuid.New(), "reader", "east shelf"}, access.ErrSubjectMissing},
			"a missing role":                  {eastManager, false, granted{person, "owner", "east shelf"}, access.ErrRoleMissing},
			"a duplicate":                     {eastManager, false, granted{person, "reader", "east shelf"}, access.ErrGrantExists},
			"an absent grant":                 {eastManager, true, granted{person, "curator", "east shelf"}, access.ErrGrantMissing},
			"a duplicate service-wide":        {administrator, false, granted{person, "reader", everywhere}, access.ErrGrantExists},
			"an absent grant service-wide":    {administrator, true, granted{person, "curator", everywhere}, access.ErrGrantMissing},
			"the service resource":            {administrator, false, granted{person, "reader", service}, access.ErrTargetRefused},
			"a missing role on a resource":    {administrator, false, granted{person, "owner", "archive"}, access.ErrRoleMissing},
			"the absent grant on the service": {administrator, true, granted{person, "reader", service}, access.ErrGrantMissing},
		} {
			t.Run(name, func(t *testing.T) {
				w.must(t, func(tx *sqlate.Tx) error {
					run := m.AddGrant
					if tc.remove {
						run = m.RemoveGrant
					}
					if err := run(t.Context(), tx, tc.caller, w.grantOf(tc.grant)); !errors.Is(err, tc.want) {
						t.Errorf("error = %v, want %v", err, tc.want)
					}
					_, err := m.Grants(t.Context(), tx, tc.caller, access.Read{Page: query.Page{Number: 1, Size: 10}})
					return err
				})
			})
		}
		if got := w.everyGrant(t); !maps.Equal(got, before) {
			t.Errorf("grants = %v, want them unchanged from %v", got, before)
		}
	})
}

func TestManager_ListsTheGrantsOnWhatTheCallerManages(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		w, m := managed(t, form)
		eastManager := w.subject(t, access.Human, held{"administrator", "east"})
		administrator := w.subject(t, access.Human, held{"administrator", everywhere})
		person := w.subject(t, access.Human, held{"reader", "east"}, held{"curator", "atlas"}, held{"reader", "west"}, held{"reader", everywhere})
		group := w.subject(t, access.Group, held{"reader", "east shelf"}, held{"reader", "library"}, held{"curator", "codex"})
		reader := w.subject(t, access.Human, held{"reader", everywhere}, held{"curator", "east"})

		all := w.everyGrant(t)
		beneathEast := map[granted]bool{}
		for g := range all {
			if slices.Contains([]string{"east", "east shelf", "low shelf", "atlas", "bestiary", "codex"}, g.on) {
				beneathEast[g] = true
			}
		}
		if len(beneathEast) != 6 {
			t.Fatalf("grants beneath east = %v, want six", beneathEast)
		}

		if got := w.listed(t, m, administrator); !maps.Equal(got, all) {
			t.Errorf("the administrator's list = %v, want every grant %v", got, all)
		}
		if got := w.listed(t, m, eastManager); !maps.Equal(got, beneathEast) {
			t.Errorf("the east manager's list = %v, want the grants on east and beneath it %v", got, beneathEast)
		}
		serviceWide := map[granted]bool{
			{administrator, "administrator", everywhere}: true,
			{person, "reader", everywhere}:               true,
			{reader, "reader", everywhere}:               true,
		}
		if got := w.listed(t, m, administrator, query.Filter{Field: "resource_id", Op: query.OpIsNull}); !maps.Equal(got, serviceWide) {
			t.Errorf("the service-wide grants = %v, want %v", got, serviceWide)
		}
		if got := w.listed(t, m, eastManager, query.Filter{Field: "resource_id", Op: query.OpIsNull}); len(got) != 0 {
			t.Errorf("the service-wide grants the east manager lists = %v, want none", got)
		}
		if got, want := w.listed(t, m, eastManager, query.Filter{Field: "subject_id", Op: query.OpEq, Value: group.String()}), map[granted]bool{
			{group, "reader", "east shelf"}: true,
			{group, "curator", "codex"}:     true,
		}; !maps.Equal(got, want) {
			t.Errorf("the group's grants the east manager lists = %v, want %v", got, want)
		}
		if got, want := w.listed(t, m, eastManager, query.Filter{Field: "role", Op: query.OpEq, Value: "curator"}, query.Filter{Field: "resource_id", Op: query.OpEq, Value: w.ids["east"].String()}), map[granted]bool{
			{reader, "curator", "east"}: true,
		}; !maps.Equal(got, want) {
			t.Errorf("the curators of east = %v, want %v", got, want)
		}
		if got := w.listed(t, m, eastManager, query.Filter{Field: "resource_id", Op: query.OpEq, Value: w.ids["west"].String()}); len(got) != 0 {
			t.Errorf("the grants on west the east manager lists = %v, want none", got)
		}
		if got := w.listed(t, m, administrator, query.Filter{Field: "role", Op: query.OpLike, Value: "cur%"}); len(got) != 3 {
			t.Errorf("the curators = %v, want three", got)
		}
		if _, err := m.Grants(t.Context(), w.sess, administrator, access.Read{
			Directives: query.Directives{Filters: []query.Filter{{Field: "subject_id", Op: query.OpLike, Value: "%"}}},
			Page:       query.Page{Number: 1, Size: 2},
		}); !errors.Is(err, query.ErrDirectives) {
			t.Errorf("a like filter on the subject: error = %v, want %v", err, query.ErrDirectives)
		}

		for name, caller := range map[string]uuid.UUID{
			"a reader of everything": reader,
			"a person with grants":   person,
			"an ID with no subject":  uuid.New(),
		} {
			page, err := m.Grants(t.Context(), w.sess, caller, access.Read{Page: query.Page{Number: 1, Size: 10}})
			if err != nil || len(page.Items) != 0 || page.Total != 0 || page.More {
				t.Errorf("%s: Grants = %+v, %v, want an empty page with a total of 0", name, page, err)
			}
		}
	})
}
