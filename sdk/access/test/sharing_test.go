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

type shareCommand func(ctx context.Context, tx *sqlate.Tx, caller, subject uuid.UUID, role string, resource uuid.UUID) error

func shareCommands(m *access.Manager) map[string]shareCommand {
	return map[string]shareCommand{"share": m.Share, "revoke": m.Revoke}
}

func (w *world) usableAfter(t *testing.T, m *access.Manager, caller uuid.UUID, run shareCommand, g granted, want error) {
	t.Helper()
	err := w.run(t, func(tx *sqlate.Tx) error {
		if err := run(t.Context(), tx, caller, g.subject, g.role, w.ids[g.on]); !errors.Is(err, want) {
			t.Errorf("error = %v, want %v", err, want)
		}
		_, err := m.Grants(t.Context(), tx, caller, access.Read{Page: query.Page{Number: 1, Size: 10}})
		return err
	})
	if err != nil {
		t.Errorf("the transaction after the refusal: %v", err)
	}
}

func TestManager_ASharerGivesAndTakesAShareableRoleOnAnyResource(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		w, m := managed(t, form)
		curators := w.subject(t, access.Group, held{"curator", "east"}, held{"curator", "archive"}, held{"curator", "loose page"})
		sharer := w.subject(t, access.Human)
		w.join(t, curators, sharer)
		person, machine, group := w.subject(t, access.Human), w.subject(t, access.Machine), w.subject(t, access.Group)
		before := w.everyGrant(t)

		for _, g := range []granted{
			{person, "reader", "east"},
			{machine, "curator", "east shelf"},
			{group, "reader", "atlas"},
			{person, "curator", "codex"},
			{machine, "reader", "archive"},
			{group, "curator", "ledger"},
			{person, "reader", "loose page"},
		} {
			t.Run(g.role+" on "+g.on, func(t *testing.T) {
				w.must(t, func(tx *sqlate.Tx) error {
					return m.Share(t.Context(), tx, sharer, g.subject, g.role, w.ids[g.on])
				})
				if !w.everyGrant(t)[g] {
					t.Fatalf("grants = %v, want %v among them", w.everyGrant(t), g)
				}
				if got := w.names(t, w.sess, "in_scope", scope(g.subject, read)); !slices.Contains(got, g.on) {
					t.Errorf("in scope after the share = %q, want %q among them", got, g.on)
				}
				w.must(t, func(tx *sqlate.Tx) error {
					return m.Revoke(t.Context(), tx, sharer, g.subject, g.role, w.ids[g.on])
				})
				if got := w.names(t, w.sess, "in_scope", scope(g.subject, read)); len(got) != 0 {
					t.Errorf("in scope after the revoke = %q, want nothing", got)
				}
			})
		}
		if got := w.everyGrant(t); !maps.Equal(got, before) {
			t.Errorf("grants = %v, want them back to %v", got, before)
		}
	})
}

func TestManager_RevokesAShareableGrantWhoeverGaveIt(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		w, m := managed(t, form)
		sharer := w.subject(t, access.Human, held{"curator", "east shelf"})
		person := w.subject(t, access.Human, held{"reader", "atlas"}, held{"curator", "east shelf"})
		administrator := w.subject(t, access.Human, held{"administrator", everywhere})
		w.must(t, func(tx *sqlate.Tx) error {
			return m.AddGrant(t.Context(), tx, administrator, w.grantOf(granted{person, "reader", "bestiary"}))
		})

		for _, g := range []granted{{person, "reader", "atlas"}, {person, "reader", "bestiary"}, {person, "curator", "east shelf"}} {
			w.must(t, func(tx *sqlate.Tx) error {
				return m.Revoke(t.Context(), tx, sharer, g.subject, g.role, w.ids[g.on])
			})
		}
		if got := w.names(t, w.sess, "in_scope", scope(person, read)); len(got) != 0 {
			t.Errorf("in scope after the revokes = %q, want nothing", got)
		}
	})
}

func TestManager_RefusesAShareOutsideWhatTheCallerMayShareBeforeAnythingElse(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		w, m := managed(t, form)
		curators := w.subject(t, access.Group, held{"curator", "east"})
		member := w.subject(t, access.Human)
		w.join(t, curators, member)
		eastCurator := w.subject(t, access.Human, held{"curator", "east"})
		person := w.subject(t, access.Human, held{"reader", "west"}, held{"reader", "atlas"})
		w.ids["unknown"] = uuid.New()

		outside := map[string]granted{
			"an ancestor":                            {person, "reader", "library"},
			"another root":                           {person, "reader", "archive"},
			"a resource that doesn't exist":          {person, "reader", "unknown"},
			"the service resource":                   {person, "reader", service},
			"a missing subject outside":              {uuid.New(), "reader", "west"},
			"a role outside the set, outside":        {person, "cleaner", "west"},
			"a role that doesn't exist, outside":     {person, "owner", "west"},
			"a grant the subject holds, outside":     {person, "reader", "west"},
			"a grant the subject lacks, outside":     {person, "curator", "west"},
			"a role outside the set, on a resource":  {person, "administrator", "west shelf"},
			"a missing subject on the service":       {uuid.New(), "owner", service},
			"a role outside the set, on the service": {person, "administrator", service},
		}
		sharers := map[string]uuid.UUID{
			"the curator of east":             eastCurator,
			"a member of a group curating it": member,
		}
		others := map[string]uuid.UUID{
			"an ID with no subject":                uuid.New(),
			"a subject with no grant":              w.subject(t, access.Human),
			"a reader of everything":               w.subject(t, access.Human, held{"reader", everywhere}),
			"a service-wide manager":               w.subject(t, access.Human, held{"administrator", everywhere}),
			"the curator of a shelf beneath it":    w.subject(t, access.Human, held{"curator", "east shelf"}),
			"a curator of the sibling":             w.subject(t, access.Human, held{"curator", "west"}),
			"the curator of a document beneath it": w.subject(t, access.Human, held{"curator", "atlas"}),
		}
		before := w.everyGrant(t)
		for name, caller := range sharers {
			for what, g := range outside {
				for verb, run := range shareCommands(m) {
					t.Run(verb+" as "+name+", "+what, func(t *testing.T) {
						w.usableAfter(t, m, caller, run, g, access.ErrRefused)
					})
				}
			}
		}

		for name, caller := range others {
			for what, g := range map[string]granted{
				"a shareable role":          {person, "reader", "east"},
				"a role outside the set":    {person, "administrator", "east"},
				"a role that doesn't exist": {person, "owner", "east"},
				"a missing subject":         {uuid.New(), "reader", "east"},
			} {
				for verb, run := range shareCommands(m) {
					t.Run(verb+" as "+name+", "+what, func(t *testing.T) {
						w.usableAfter(t, m, caller, run, g, access.ErrRefused)
					})
				}
			}
		}
		if got := w.everyGrant(t); !maps.Equal(got, before) {
			t.Errorf("grants = %v, want them unchanged from %v", got, before)
		}
	})
}

func TestManager_RefusesARoleOutsideTheShareableSetBeforeAnyConflict(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		w, m := managed(t, form)
		sharer := w.subject(t, access.Human, held{"curator", "east"})
		person := w.subject(t, access.Human, held{"cleaner", "atlas"}, held{"administrator", "codex"})
		before := w.everyGrant(t)

		for what, g := range map[string]granted{
			"a role outside the set":                        {person, "cleaner", "east shelf"},
			"the management role":                           {person, "administrator", "east"},
			"a role that doesn't exist":                     {person, "owner", "atlas"},
			"no role":                                       {person, "", "atlas"},
			"a role outside the set the subject holds":      {person, "cleaner", "atlas"},
			"the management role the subject holds":         {person, "administrator", "codex"},
			"a role outside the set, for a missing subject": {uuid.New(), "cleaner", "atlas"},
		} {
			for verb, run := range shareCommands(m) {
				t.Run(verb+", "+what, func(t *testing.T) {
					w.usableAfter(t, m, sharer, run, g, access.ErrRoleRefused)
				})
			}
		}
		if got := w.everyGrant(t); !maps.Equal(got, before) {
			t.Errorf("grants = %v, want them unchanged from %v", got, before)
		}
	})
}

func TestManager_ReportsEachShareConflictAndLeavesTheTransactionUsable(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		w, m := managed(t, form)
		sharer := w.subject(t, access.Human, held{"curator", "east"})
		person := w.subject(t, access.Human, held{"reader", "atlas"})
		before := w.everyGrant(t)

		for what, tc := range map[string]struct {
			verb  string
			grant granted
			want  error
		}{
			"a missing subject":             {"share", granted{uuid.New(), "reader", "atlas"}, access.ErrSubjectMissing},
			"a grant the subject holds":     {"share", granted{person, "reader", "atlas"}, access.ErrGrantExists},
			"a grant the subject lacks":     {"revoke", granted{person, "curator", "atlas"}, access.ErrGrantMissing},
			"a grant on another resource":   {"revoke", granted{person, "reader", "bestiary"}, access.ErrGrantMissing},
			"a grant of a missing subject":  {"revoke", granted{uuid.New(), "reader", "atlas"}, access.ErrGrantMissing},
			"a grant on the east container": {"revoke", granted{person, "reader", "east"}, access.ErrGrantMissing},
		} {
			t.Run(tc.verb+", "+what, func(t *testing.T) {
				w.usableAfter(t, m, sharer, shareCommands(m)[tc.verb], tc.grant, tc.want)
			})
		}
		if got := w.everyGrant(t); !maps.Equal(got, before) {
			t.Errorf("grants = %v, want them unchanged from %v", got, before)
		}

		w.must(t, func(tx *sqlate.Tx) error {
			for _, refused := range []struct {
				run   shareCommand
				grant granted
			}{
				{m.Share, granted{person, "reader", "west"}},
				{m.Share, granted{person, "cleaner", "atlas"}},
				{m.Share, granted{person, "reader", "atlas"}},
				{m.Revoke, granted{person, "curator", "atlas"}},
			} {
				if err := refused.run(t.Context(), tx, sharer, refused.grant.subject, refused.grant.role, w.ids[refused.grant.on]); err == nil {
					t.Errorf("%+v: error = nil, want a refusal", refused.grant)
				}
			}
			return m.Share(t.Context(), tx, sharer, person, "curator", w.ids["bestiary"])
		})
		if !w.everyGrant(t)[granted{person, "curator", "bestiary"}] {
			t.Errorf("grants = %v, want the share after the refusals committed", w.everyGrant(t))
		}
	})
}
