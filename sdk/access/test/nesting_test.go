//go:build integration

package access_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/standards-lab/sqlate"
	"github.com/standards-lab/sqlate/query"

	"github.com/JaimeStill/spike-access-model/sdk/access"
)

func eachForm(t *testing.T, test func(*testing.T, access.Form)) {
	for _, form := range forms {
		t.Run(string(form), func(t *testing.T) { test(t, form) })
	}
}

func (w *world) chain(t *testing.T, member uuid.UUID, groups ...uuid.UUID) {
	t.Helper()
	for _, group := range groups {
		w.join(t, group, member)
		member = group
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

func TestScope_ReachesThroughGroupsNestedAtAnyDepth(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		w := filledIn(t, form)
		all := slices.Collect(maps.Keys(w.ids))
		eastSide := []string{"east", "east shelf", "low shelf", "atlas", "bestiary", "codex"}

		for name, tc := range map[string]struct {
			outer      []held
			capability string
			want       []string
		}{
			"a unit":                               {[]held{{"reader", "east"}}, read, eastSide},
			"a document":                           {[]held{{"reader", "diary"}}, read, []string{"diary"}},
			"service-wide":                         {[]held{{"reader", everywhere}}, read, all},
			"a unit, a document, and service-wide": {[]held{{"reader", "east"}, {"curator", "diary"}, {"curator", everywhere}}, retitle, all},
			"a unit and a document":                {[]held{{"curator", "east shelf"}, {"curator", "ledger"}, {"reader", everywhere}}, retitle, []string{"east shelf", "atlas", "bestiary", "ledger"}},
			"a capability the outer group's role lacks": {[]held{{"reader", everywhere}}, retitle, nil},
		} {
			for depth := 1; depth <= 5; depth++ {
				for _, kind := range []access.Kind{access.Human, access.Machine, access.Group} {
					t.Run(fmt.Sprintf("%s, %d deep, to a %s", name, depth, kind), func(t *testing.T) {
						groups := make([]uuid.UUID, depth)
						for i := range depth - 1 {
							groups[i] = w.subject(t, access.Group)
						}
						groups[depth-1] = w.subject(t, access.Group, tc.outer...)
						member, outsider := w.subject(t, kind), w.subject(t, kind)
						w.chain(t, member, groups...)
						want := sorted(slices.Clone(tc.want)...)
						for i, holder := range append([]uuid.UUID{member}, groups...) {
							if got := w.names(t, w.sess, "in_scope", scope(holder, tc.capability)); !slices.Equal(got, want) {
								t.Errorf("in scope %d groups below the outer = %q, want %q", depth-i, got, want)
							}
						}
						if got := w.names(t, w.sess, "in_scope", scope(outsider, tc.capability)); len(got) != 0 {
							t.Errorf("in scope of one outside the groups = %q, want nothing", got)
						}
					})
				}
			}
		}

		t.Run("the grants of every level at once", func(t *testing.T) {
			inner, middle, outer := w.subject(t, access.Group, held{"reader", "ledger"}), w.subject(t, access.Group, held{"reader", "west shelf"}), w.subject(t, access.Group, held{"reader", "east shelf"})
			member := w.subject(t, access.Human, held{"reader", "loose page"})
			w.chain(t, member, inner, middle, outer)
			if got, want := w.names(t, w.sess, "in_scope", scope(member, read)), sorted("loose page", "ledger", "west shelf", "diary", "east shelf", "atlas", "bestiary"); !slices.Equal(got, want) {
				t.Errorf("in scope = %q, want %q", got, want)
			}
			if got, want := w.names(t, w.sess, "in_scope", scope(middle, read)), sorted("west shelf", "diary", "east shelf", "atlas", "bestiary"); !slices.Equal(got, want) {
				t.Errorf("in scope of the middle group = %q, want %q", got, want)
			}
		})

		t.Run("not the grants of a nested group's own members", func(t *testing.T) {
			inner, outer := w.subject(t, access.Group, held{"reader", "ledger"}), w.subject(t, access.Group)
			w.chain(t, w.subject(t, access.Human, held{"reader", everywhere}), inner, outer)
			if got := w.names(t, w.sess, "in_scope", scope(outer, read)); len(got) != 0 {
				t.Errorf("in scope of the outer group = %q, want nothing", got)
			}
		})
	})
}

func TestScope_ADiamondReachesEachResourceOnceUntilBothPathsGo(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		w := filledIn(t, form)
		w.shelve(t, "atlas", "bestiary", "codex", "diary")
		top := w.subject(t, access.Group, held{"reader", "east"}, held{"curator", "atlas"})
		left, right := w.subject(t, access.Group), w.subject(t, access.Group)
		member := w.subject(t, access.Human, held{"reader", "atlas"})
		w.join(t, top, left, right)
		w.join(t, left, member)
		w.join(t, right, member)
		version := w.stmts.Statement("version").Scan(query.Scalar[int64])
		guard := w.stmts.Statement("retitle").Guarded(w.stmts.Statement("version"), "version")

		for _, step := range []struct {
			name     string
			leave    func()
			titles   []string
			retitled error
		}{
			{"through both paths", func() {}, []string{"atlas", "bestiary", "codex"}, nil},
			{"through the right path alone", func() { w.leave(t, top, left) }, []string{"atlas", "bestiary", "codex"}, nil},
			{"through neither path", func() { w.leave(t, top, right) }, []string{"atlas"}, sql.ErrNoRows},
		} {
			step.leave()
			titles, total := w.titles(t, member)
			if !slices.Equal(titles, step.titles) || total != len(step.titles) {
				t.Errorf("%s: titles = %q with a total of %d, want %q", step.name, titles, total, step.titles)
			}
			_, err := version.One(t.Context(), w.sess, scope(member, read).With("id", w.ids["codex"].String()))
			if inScope := slices.Contains(step.titles, "codex"); (err == nil) != inScope || (!inScope && !errors.Is(err, sql.ErrNoRows)) {
				t.Errorf("%s: reading the codex = %v, want it read %t", step.name, err, inScope)
			}
			var stored int64
			if err := w.db.Pool.QueryRow("SELECT version FROM book WHERE id = $1", w.ids["atlas"].String()).Scan(&stored); err != nil {
				t.Fatalf("read the version: %v", err)
			}
			if _, err := guard.Run(t.Context(), w.sess, stored, scope(member, retitle).With("id", w.ids["atlas"].String()).With("title", "atlas")); !errors.Is(err, step.retitled) {
				t.Errorf("%s: retitling the atlas = %v, want %v", step.name, err, step.retitled)
			}
		}
	})
}

func TestAddMembership_RefusesACycleAndWritesNothing(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		w := emptyIn(t, form)
		a, b, c, d := w.subject(t, access.Group), w.subject(t, access.Group), w.subject(t, access.Group), w.subject(t, access.Group)
		person := w.subject(t, access.Human)
		w.chain(t, a, b, c, d)
		w.join(t, a, person)
		const memberships = 4

		for name, tc := range map[string]struct {
			membership access.Membership
			want       error
		}{
			"a group as its own member":              {access.Membership{GroupID: a, MemberID: a}, access.ErrCycleRefused},
			"the group that holds it":                {access.Membership{GroupID: a, MemberID: b}, access.ErrCycleRefused},
			"a group that holds it through two more": {access.Membership{GroupID: a, MemberID: d}, access.ErrCycleRefused},
			"between groups that hold it":            {access.Membership{GroupID: b, MemberID: c}, access.ErrCycleRefused},
			"a person as its own group":              {access.Membership{GroupID: person, MemberID: person}, access.ErrGroupRefused},
			"a second path to the same group":        {access.Membership{GroupID: d, MemberID: a}, nil},
			"a nesting that already exists":          {access.Membership{GroupID: b, MemberID: a}, nil},
		} {
			t.Run(name, func(t *testing.T) {
				var refused error
				err := w.run(t, func(tx *sqlate.Tx) error {
					refused = w.store.AddMembership(t.Context(), tx, tc.membership)
					if errors.Is(refused, access.ErrCycleRefused) {
						return nil
					}
					return refused
				})
				if !errors.Is(refused, tc.want) {
					t.Errorf("error = %v, want %v", refused, tc.want)
				}
				if tc.want == nil && err != nil {
					t.Errorf("commit: %v", err)
				}
			})
		}
		if n := w.count(t, "access_membership"); n != memberships+1 {
			t.Errorf("memberships = %d, want the %d there were and the second path", n, memberships)
		}
	})
}

func (w *world) awaitALockWaiter(t *testing.T) bool {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		var waiting int
		err := w.db.Pool.QueryRow(`SELECT count(*) FROM pg_locks
WHERE locktype = 'advisory' AND NOT granted
  AND database = (SELECT oid FROM pg_database WHERE datname = current_database())`).Scan(&waiting)
		if err != nil {
			t.Fatalf("read the locks: %v", err)
		}
		if waiting > 0 {
			return true
		}
	}
	return false
}

func TestAddMembership_ConcurrentNestingsTakeTurns(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		for name, tc := range map[string]func(w *world, a, b uuid.UUID) (first, second func(*sqlate.Tx) error){
			"two groups, each into the other": func(w *world, a, b uuid.UUID) (first, second func(*sqlate.Tx) error) {
				return func(tx *sqlate.Tx) error {
						return w.store.AddMembership(t.Context(), tx, access.Membership{GroupID: b, MemberID: a})
					}, func(tx *sqlate.Tx) error {
						return w.store.AddMembership(t.Context(), tx, access.Membership{GroupID: a, MemberID: b})
					}
			},
			"a group not yet committed into one it holds": func(w *world, a, b uuid.UUID) (first, second func(*sqlate.Tx) error) {
				fresh := uuid.New()
				return func(tx *sqlate.Tx) error {
						return errors.Join(
							w.store.AddSubject(t.Context(), tx, access.Subject{ID: fresh, Kind: access.Group}),
							w.store.AddMembership(t.Context(), tx, access.Membership{GroupID: fresh, MemberID: a}),
						)
					}, func(tx *sqlate.Tx) error {
						return w.store.AddMembership(t.Context(), tx, access.Membership{GroupID: a, MemberID: fresh})
					}
			},
		} {
			t.Run(name, func(t *testing.T) {
				w := emptyIn(t, form)
				a, b := w.subject(t, access.Group), w.subject(t, access.Group)
				first, second := tc(w, a, b)
				tx, err := w.sess.Begin(t.Context(), nil)
				if err != nil {
					t.Fatalf("begin: %v", err)
				}
				defer func() { _ = tx.Rollback() }()
				if err := first(tx); err != nil {
					t.Fatalf("the first change: %v", err)
				}

				done := make(chan error, 1)
				go func() { done <- w.run(t, second) }()
				if !w.awaitALockWaiter(t) {
					t.Fatal("the second change did not wait for the first")
				}
				if err := tx.Commit(); err != nil {
					t.Fatalf("commit the first change: %v", err)
				}
				if err := <-done; !errors.Is(err, access.ErrCycleRefused) {
					t.Errorf("the second change = %v, want %v", err, access.ErrCycleRefused)
				}
				if n := w.count(t, "access_membership"); n != 1 {
					t.Errorf("memberships = %d, want the first change's alone", n)
				}
			})
		}

		t.Run("a person or a machine waits for no nesting", func(t *testing.T) {
			w := emptyIn(t, form)
			a, b := w.subject(t, access.Group), w.subject(t, access.Group)
			person, machine := w.subject(t, access.Human), w.subject(t, access.Machine)
			w.join(t, a, machine)
			tx, err := w.sess.Begin(t.Context(), nil)
			if err != nil {
				t.Fatalf("begin: %v", err)
			}
			defer func() { _ = tx.Rollback() }()
			if err := w.store.AddMembership(t.Context(), tx, access.Membership{GroupID: b, MemberID: a}); err != nil {
				t.Fatalf("nest a group: %v", err)
			}

			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			_, err = w.sess.Transact(ctx, func(tx *sqlate.Tx) (struct{}, error) {
				return struct{}{}, errors.Join(
					w.store.AddMembership(ctx, tx, access.Membership{GroupID: a, MemberID: person}),
					w.store.RemoveMembership(ctx, tx, access.Membership{GroupID: a, MemberID: machine}),
				)
			}, nil)
			if err != nil {
				t.Errorf("a person's and a machine's changes while a nesting is in flight: %v", err)
			}
		})
	})
}

type model struct {
	kinds   []access.Kind
	grants  [][]held
	edges   map[[2]int]bool
	parents map[string]string
	all     []string
}

var capabilities = map[string][]string{"reader": {read}, "curator": {read, retitle}}

func (m *model) containers(subject int) map[int]bool {
	seen := map[int]bool{subject: true}
	for frontier := []int{subject}; len(frontier) > 0; {
		next := frontier[0]
		frontier = frontier[1:]
		for edge := range m.edges {
			if edge[1] == next && !seen[edge[0]] {
				seen[edge[0]] = true
				frontier = append(frontier, edge[0])
			}
		}
	}
	return seen
}

func (m *model) closure() map[[2]int]bool {
	pairs := map[[2]int]bool{}
	for descendant, kind := range m.kinds {
		if kind != access.Group {
			continue
		}
		for ancestor := range m.containers(descendant) {
			pairs[[2]int{ancestor, descendant}] = true
		}
	}
	return pairs
}

func (m *model) indexed(ids []uuid.UUID, pairs map[[2]uuid.UUID]bool) map[[2]int]bool {
	out := map[[2]int]bool{}
	for pair := range pairs {
		out[[2]int{slices.Index(ids, pair[0]), slices.Index(ids, pair[1])}] = true
	}
	return out
}

func (m *model) beneath(resource, ancestor string) bool {
	for ; resource != ""; resource = m.parents[resource] {
		if resource == ancestor {
			return true
		}
	}
	return false
}

func (m *model) reach(subject int, capability string) []string {
	reached := map[string]bool{}
	for holder := range m.containers(subject) {
		for _, g := range m.grants[holder] {
			if !slices.Contains(capabilities[g.role], capability) {
				continue
			}
			for _, resource := range m.all {
				if g.on == everywhere || m.beneath(resource, g.on) {
					reached[resource] = true
				}
			}
		}
	}
	return sorted(slices.Collect(maps.Keys(reached))...)
}

func TestScope_MatchesAModelThroughRandomMembershipChanges(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		w := filledIn(t, form)
		books := []string{"atlas", "bestiary", "codex", "diary", "ledger", "loose page"}
		w.shelve(t, books...)
		rng := rand.New(rand.NewPCG(20261209, 2))
		m := &model{edges: map[[2]int]bool{}, parents: map[string]string{}}
		for _, r := range tree {
			m.parents[r.name] = r.parent
			m.all = append(m.all, r.name)
		}
		targets := append(slices.Clone(m.all), everywhere)
		roles := []string{"reader", "curator", "cleaner"}
		var ids []uuid.UUID
		for _, kind := range []access.Kind{access.Human, access.Human, access.Human, access.Machine, access.Machine, access.Group, access.Group, access.Group, access.Group, access.Group, access.Group, access.Group} {
			var grants []held
			for range rng.IntN(3) {
				on := targets[rng.IntN(len(targets))]
				if on == everywhere && rng.IntN(3) > 0 {
					on = targets[rng.IntN(len(targets)-1)]
				}
				grants = append(grants, held{roles[rng.IntN(len(roles))], on})
			}
			ids = append(ids, w.subject(t, kind, grants...))
			m.kinds = append(m.kinds, kind)
			m.grants = append(m.grants, grants)
		}
		var groups []int
		for i, kind := range m.kinds {
			if kind == access.Group {
				groups = append(groups, i)
			}
		}
		version := w.stmts.Statement("version").Scan(query.Scalar[int64])
		guard := w.stmts.Statement("retitle").Guarded(w.stmts.Statement("version"), "version")

		refused, removedNestings, mostHolders := 0, 0, 0
		for step := range 250 {
			existing := slices.SortedFunc(maps.Keys(m.edges), func(x, y [2]int) int {
				if x[0] != y[0] {
					return x[0] - y[0]
				}
				return x[1] - y[1]
			})
			var edge [2]int
			remove := len(existing) > 0 && rng.IntN(5) < 2
			if remove {
				edge = existing[rng.IntN(len(existing))]
			} else {
				edge = [2]int{groups[rng.IntN(len(groups))], rng.IntN(len(ids))}
			}
			membership := access.Membership{GroupID: ids[edge[0]], MemberID: ids[edge[1]]}
			var err, want error
			change := "adding"
			switch {
			case remove:
				err = w.run(t, func(tx *sqlate.Tx) error { return w.store.RemoveMembership(t.Context(), tx, membership) })
				delete(m.edges, edge)
				change = "removing"
				if m.kinds[edge[1]] == access.Group {
					removedNestings++
				}
			case m.containers(edge[0])[edge[1]]:
				err = w.run(t, func(tx *sqlate.Tx) error { return w.store.AddMembership(t.Context(), tx, membership) })
				want = access.ErrCycleRefused
				refused++
			default:
				err = w.run(t, func(tx *sqlate.Tx) error { return w.store.AddMembership(t.Context(), tx, membership) })
				m.edges[edge] = true
			}
			if !errors.Is(err, want) {
				t.Fatalf("step %d, %s %d in %d: error = %v, want %v", step, change, edge[1], edge[0], err, want)
			}
			if got, want := m.indexed(ids, groupClosure(t, w.db)), m.closure(); !maps.Equal(got, want) {
				t.Fatalf("step %d, %s %d in %d: group closure = %v, want %v", step, change, edge[1], edge[0], got, want)
			}

			for subject, id := range ids {
				mostHolders = max(mostHolders, len(m.containers(subject))-1)
				for _, capability := range []string{read, retitle} {
					if got, want := w.names(t, w.sess, "in_scope", scope(id, capability)), m.reach(subject, capability); !slices.Equal(got, want) {
						t.Fatalf("step %d: %s in scope of subject %d = %q, want %q", step, capability, subject, got, want)
					}
				}
				readable := slices.DeleteFunc(m.reach(subject, read), func(name string) bool { return !slices.Contains(books, name) })
				if titles, total := w.titles(t, id); !slices.Equal(titles, readable) || total != len(readable) {
					t.Fatalf("step %d: titles of subject %d = %q with a total of %d, want %q", step, subject, titles, total, readable)
				}
			}

			subject, title := rng.IntN(len(ids)), books[rng.IntN(len(books))]
			_, err = version.One(t.Context(), w.sess, scope(ids[subject], read).With("id", w.ids[title].String()))
			if readable := slices.Contains(m.reach(subject, read), title); (err == nil) != readable || (!readable && !errors.Is(err, sql.ErrNoRows)) {
				t.Fatalf("step %d: subject %d reading %s = %v, want it read %t", step, subject, title, err, readable)
			}
			var stored int64
			if err := w.db.Pool.QueryRow("SELECT version FROM book WHERE id = $1", w.ids[title].String()).Scan(&stored); err != nil {
				t.Fatalf("read the version: %v", err)
			}
			_, err = guard.Run(t.Context(), w.sess, stored, scope(ids[subject], retitle).With("id", w.ids[title].String()).With("title", title))
			if retitled := slices.Contains(m.reach(subject, retitle), title); (err == nil) != retitled || (!retitled && !errors.Is(err, sql.ErrNoRows)) {
				t.Fatalf("step %d: subject %d retitling %s = %v, want it retitled %t", step, subject, title, err, retitled)
			}
		}
		if refused == 0 || removedNestings == 0 || mostHolders < 3 {
			t.Errorf("the sequence refused %d cycles, removed %d nestings, and put a subject in at most %d groups; want each, and 3 groups", refused, removedNestings, mostHolders)
		}
	})
}

func countWrites(t *testing.T, tx *sqlate.Tx, written map[string]int, sign int) error {
	t.Helper()
	rows, err := tx.QueryContext(t.Context(), `SELECT relname, n_tup_ins + n_tup_upd + n_tup_del
FROM pg_stat_xact_user_tables
WHERE relname IN ('access_membership', 'access_group_closure')`)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var table string
		var n int
		if err := rows.Scan(&table, &n); err != nil {
			return err
		}
		written[table] += sign * n
	}
	return rows.Err()
}

func TestMemberships_APersonOrAMachineWritesNoClosureRow(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		w := emptyIn(t, form)
		outer, inner, spare := w.subject(t, access.Group), w.subject(t, access.Group), w.subject(t, access.Group)
		person, machine := w.subject(t, access.Human), w.subject(t, access.Machine)
		w.chain(t, inner, outer)
		w.join(t, inner, machine)

		for _, step := range []struct {
			name       string
			change     func(context.Context, *sqlate.Tx, access.Membership) error
			membership access.Membership
			nesting    bool
		}{
			{"adding a person", w.store.AddMembership, access.Membership{GroupID: inner, MemberID: person}, false},
			{"removing a machine", w.store.RemoveMembership, access.Membership{GroupID: inner, MemberID: machine}, false},
			{"removing a person", w.store.RemoveMembership, access.Membership{GroupID: inner, MemberID: person}, false},
			{"adding a machine", w.store.AddMembership, access.Membership{GroupID: outer, MemberID: machine}, false},
			{"nesting a group", w.store.AddMembership, access.Membership{GroupID: inner, MemberID: spare}, true},
			{"removing a nesting", w.store.RemoveMembership, access.Membership{GroupID: outer, MemberID: inner}, true},
		} {
			before := groupClosure(t, w.db)
			written := map[string]int{}
			w.must(t, func(tx *sqlate.Tx) error {
				if err := countWrites(t, tx, written, -1); err != nil {
					return err
				}
				if err := step.change(t.Context(), tx, step.membership); err != nil {
					return err
				}
				return countWrites(t, tx, written, 1)
			})
			if written["access_membership"] != 1 {
				t.Errorf("%s: membership rows written = %d, want 1", step.name, written["access_membership"])
			}
			if closure := written["access_group_closure"]; (closure > 0) != step.nesting {
				t.Errorf("%s: closure rows written = %d, want some %t", step.name, closure, step.nesting)
			}
			if after := groupClosure(t, w.db); !step.nesting && !maps.Equal(after, before) {
				t.Errorf("%s: group closure = %v, want it as it was, %v", step.name, after, before)
			}
		}
	})
}
