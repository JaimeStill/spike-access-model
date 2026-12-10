//go:build integration

package access_test

import (
	"errors"
	"maps"
	"slices"
	"testing"
	"uuid"

	"github.com/standards-lab/sqlate"
	"github.com/standards-lab/sqlate/postgres"
	"github.com/standards-lab/sqlate/query"

	"github.com/JaimeStill/spike-access-model/sdk/access"
)

var labelSets = []struct {
	set    access.LabelSet
	labels []string
}{
	{access.LabelSet{Name: "clearance", Mode: access.All}, []string{"hr", "finance"}},
	{access.LabelSet{Name: "region", Mode: access.Any}, []string{"emea", "amer"}},
}

var tags = map[string][]string{
	"atlas":    {"hr"},
	"bestiary": {"hr", "finance"},
	"codex":    {"emea", "amer"},
	"diary":    {"hr", "emea"},
}

func labeledIn(t *testing.T, form access.Form) *world {
	t.Helper()
	w := filledIn(t, form)
	w.must(t, func(tx *sqlate.Tx) error {
		for _, s := range labelSets {
			if err := w.store.AddLabelSet(t.Context(), tx, s.set); err != nil {
				return err
			}
			for _, label := range s.labels {
				if err := w.store.AddLabel(t.Context(), tx, access.Label{Name: label, Set: s.set.Name}); err != nil {
					return err
				}
			}
		}
		return nil
	})
	for name, labels := range tags {
		w.tag(t, name, labels...)
	}
	return w
}

func (w *world) tag(t *testing.T, resource string, labels ...string) {
	t.Helper()
	w.must(t, func(tx *sqlate.Tx) error {
		for _, label := range labels {
			if err := w.store.AddResourceLabel(t.Context(), tx, access.ResourceLabel{ResourceID: *w.id(t, resource), Label: label}); err != nil {
				return err
			}
		}
		return nil
	})
}

func (w *world) wear(t *testing.T, subject uuid.UUID, labels ...string) {
	t.Helper()
	w.must(t, func(tx *sqlate.Tx) error {
		for _, label := range labels {
			if err := w.store.AddSubjectLabel(t.Context(), tx, access.SubjectLabel{SubjectID: subject, Label: label}); err != nil {
				return err
			}
		}
		return nil
	})
}

func without(all []string, names ...string) []string {
	return slices.DeleteFunc(slices.Clone(all), func(name string) bool { return slices.Contains(names, name) })
}

func TestScope_PassesAResourceWhenTheCallerPassesEverySetOnIt(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		w := labeledIn(t, form)
		unlabeled := without(slices.Collect(maps.Keys(w.ids)), slices.Collect(maps.Keys(tags))...)

		for name, tc := range map[string]struct {
			labels []string
			passes []string
		}{
			"no labels":                               {nil, nil},
			"one of two from an all set":              {[]string{"hr"}, []string{"atlas"}},
			"both from an all set":                    {[]string{"hr", "finance"}, []string{"atlas", "bestiary"}},
			"the other of two from an all set":        {[]string{"finance"}, nil},
			"one of two from an any set":              {[]string{"emea"}, []string{"codex"}},
			"the other of two from an any set":        {[]string{"amer"}, []string{"codex"}},
			"both sets, not the any set's one on it":  {[]string{"hr", "amer"}, []string{"atlas", "codex"}},
			"both sets, the any set's one on it":      {[]string{"hr", "emea"}, []string{"atlas", "codex", "diary"}},
			"every label":                             {[]string{"hr", "finance", "emea", "amer"}, slices.Collect(maps.Keys(tags))},
			"every label of the any set and no other": {[]string{"emea", "amer"}, []string{"codex"}},
		} {
			for _, kind := range []access.Kind{access.Human, access.Machine, access.Group} {
				t.Run(name+" on a "+string(kind), func(t *testing.T) {
					subject := w.subject(t, kind, held{"reader", everywhere})
					w.wear(t, subject, tc.labels...)
					want := sorted(append(slices.Clone(unlabeled), tc.passes...)...)
					if got := w.names(t, w.sess, "in_scope", scope(subject, read)); !slices.Equal(got, want) {
						t.Errorf("in scope = %q, want %q", got, want)
					}
				})
			}
		}
	})
}

func TestScope_ALabelBlocksEveryBranchAndCapability(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		w := labeledIn(t, form)
		for name, on := range map[string]string{
			"a grant on the resource":  "atlas",
			"a grant on its container": "east shelf",
			"a grant on an ancestor":   "library",
			"a service-wide grant":     everywhere,
		} {
			for _, capability := range []string{read, retitle} {
				t.Run(name+" for "+capability, func(t *testing.T) {
					blocked, cleared := w.subject(t, access.Human, held{"curator", on}), w.subject(t, access.Human, held{"curator", on})
					w.wear(t, blocked, "finance", "emea")
					w.wear(t, cleared, "hr")
					if got := w.names(t, w.sess, "in_scope", scope(blocked, capability)); slices.Contains(got, "atlas") {
						t.Errorf("in scope without the label = %q, want no atlas", got)
					}
					if got := w.names(t, w.sess, "in_scope", scope(cleared, capability)); !slices.Contains(got, "atlas") {
						t.Errorf("in scope with the label = %q, want atlas", got)
					}
				})
			}
		}
	})
}

func TestScope_ALabeledContainerBlocksNothingBeneathIt(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		w := labeledIn(t, form)
		w.tag(t, "east", "finance")
		beneath := []string{"east shelf", "low shelf", "atlas"}
		library := append([]string{"library", "west", "west shelf"}, beneath...)
		for name, tc := range map[string]struct {
			on   string
			want []string
		}{
			"granted the labeled container": {"east", beneath},
			"granted its ancestor":          {"library", library},
			"service-wide":                  {everywhere, append([]string{"archive", "ledger", "loose page", service}, library...)},
		} {
			t.Run(name, func(t *testing.T) {
				subject := w.subject(t, access.Human, held{"reader", tc.on})
				w.wear(t, subject, "hr")
				if got, want := w.names(t, w.sess, "in_scope", scope(subject, read)), sorted(slices.Clone(tc.want)...); !slices.Equal(got, want) {
					t.Errorf("in scope = %q, want %q", got, want)
				}
			})
		}
	})
}

func TestScope_PoolsLabelsThroughGroupsNestedAtAnyDepth(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		w := labeledIn(t, form)
		unlabeled := without(slices.Collect(maps.Keys(w.ids)), slices.Collect(maps.Keys(tags))...)
		outer, middle, inner := w.subject(t, access.Group, held{"reader", everywhere}), w.subject(t, access.Group), w.subject(t, access.Group)
		member, outsider := w.subject(t, access.Human), w.subject(t, access.Human, held{"reader", everywhere})
		w.chain(t, member, inner, middle, outer)
		w.wear(t, outer, "hr")
		w.wear(t, middle, "finance")
		w.wear(t, member, "emea")

		for name, tc := range map[string]struct {
			caller uuid.UUID
			passes []string
		}{
			"a member, with every group's and its own":           {member, []string{"atlas", "bestiary", "codex", "diary"}},
			"a group as the caller, with its containers' labels": {inner, []string{"atlas", "bestiary"}},
			"a middle group, not its members' labels":            {middle, []string{"atlas", "bestiary"}},
			"the outer group, with its own alone":                {outer, []string{"atlas"}},
			"one outside the groups":                             {outsider, nil},
		} {
			t.Run(name, func(t *testing.T) {
				want := sorted(append(slices.Clone(unlabeled), tc.passes...)...)
				if got := w.names(t, w.sess, "in_scope", scope(tc.caller, read)); !slices.Equal(got, want) {
					t.Errorf("in scope = %q, want %q", got, want)
				}
			})
		}

		t.Run("the labels of every group a member belongs to", func(t *testing.T) {
			finance, emea := w.subject(t, access.Group), w.subject(t, access.Group)
			w.wear(t, finance, "hr", "finance")
			w.wear(t, emea, "emea")
			subject := w.subject(t, access.Machine, held{"reader", everywhere})
			w.join(t, finance, subject)
			w.join(t, emea, subject)
			want := sorted(append(slices.Clone(unlabeled), "atlas", "bestiary", "codex", "diary")...)
			if got := w.names(t, w.sess, "in_scope", scope(subject, read)); !slices.Equal(got, want) {
				t.Errorf("in scope = %q, want %q", got, want)
			}
		})
	})
}

func TestScope_BothFormsAgreeOnLabels(t *testing.T) {
	w := labeledIn(t, access.Recursive)
	w.tag(t, "east", "amer")
	w.tag(t, "ledger", "finance", "amer")
	groups := []uuid.UUID{w.subject(t, access.Group, held{"reader", "library"}), w.subject(t, access.Group, held{"curator", everywhere}), w.subject(t, access.Group, held{"reader", "archive"})}
	w.chain(t, groups[0], groups[1], groups[2])
	w.wear(t, groups[1], "amer")
	w.wear(t, groups[2], "hr")
	callers := append(slices.Clone(groups),
		w.subject(t, access.Human, held{"reader", "east"}),
		w.subject(t, access.Machine, held{"curator", "atlas"}),
		w.subject(t, access.Human),
	)
	w.join(t, groups[0], callers[3], callers[4])
	w.wear(t, callers[3], "finance", "emea")
	w.wear(t, callers[5], "hr")

	compile := func(form access.Form) *query.Statements {
		return query.MustCatalog(query.Patterns(), access.Patterns(form)).MustCompile(statements, "statements", postgres.Dialect{})
	}
	recursive, closure := compile(access.Recursive), compile(access.Closure)
	for i, caller := range callers {
		for _, capability := range []string{read, retitle} {
			w.stmts = recursive
			want := w.names(t, w.sess, "in_scope", scope(caller, capability))
			w.stmts = closure
			if got := w.names(t, w.sess, "in_scope", scope(caller, capability)); !slices.Equal(got, want) {
				t.Errorf("caller %d for %s: the closure form selects %q, the recursive %q", i, capability, got, want)
			}
		}
	}
}

func TestLabels_RefuseWhatAlreadyExists(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		w := filledIn(t, form)
		subject := w.subject(t, access.Group)
		w.must(t, func(tx *sqlate.Tx) error {
			return errors.Join(
				w.store.AddLabelSet(t.Context(), tx, access.LabelSet{Name: "clearance", Mode: access.All}),
				w.store.AddLabelSet(t.Context(), tx, access.LabelSet{Name: "region", Mode: access.Any}),
				w.store.AddLabel(t.Context(), tx, access.Label{Name: "hr", Set: "clearance"}),
				w.store.AddSubjectLabel(t.Context(), tx, access.SubjectLabel{SubjectID: subject, Label: "hr"}),
				w.store.AddResourceLabel(t.Context(), tx, access.ResourceLabel{ResourceID: *w.id(t, "atlas"), Label: "hr"}),
			)
		})
		for name, tc := range map[string]struct {
			add  func(*sqlate.Tx) error
			want error
		}{
			"a set of a name in use": {func(tx *sqlate.Tx) error {
				return w.store.AddLabelSet(t.Context(), tx, access.LabelSet{Name: "clearance", Mode: access.All})
			}, access.ErrLabelSetExists},
			"a set of a name in use, with the other mode": {func(tx *sqlate.Tx) error {
				return w.store.AddLabelSet(t.Context(), tx, access.LabelSet{Name: "clearance", Mode: access.Any})
			}, access.ErrLabelSetExists},
			"a set of a name in use, with a mode other than all or any": {func(tx *sqlate.Tx) error {
				return w.store.AddLabelSet(t.Context(), tx, access.LabelSet{Name: "clearance", Mode: "some"})
			}, access.ErrModeRefused},
			"a label of a name in use, in its set": {func(tx *sqlate.Tx) error {
				return w.store.AddLabel(t.Context(), tx, access.Label{Name: "hr", Set: "clearance"})
			}, access.ErrLabelExists},
			"a label of a name in use, in another set": {func(tx *sqlate.Tx) error {
				return w.store.AddLabel(t.Context(), tx, access.Label{Name: "hr", Set: "region"})
			}, access.ErrLabelExists},
			"a label of a name in use, in a set that doesn't exist": {func(tx *sqlate.Tx) error {
				return w.store.AddLabel(t.Context(), tx, access.Label{Name: "hr", Set: "department"})
			}, access.ErrLabelSetMissing},
			"a label the subject holds": {func(tx *sqlate.Tx) error {
				return w.store.AddSubjectLabel(t.Context(), tx, access.SubjectLabel{SubjectID: subject, Label: "hr"})
			}, access.ErrSubjectLabelExists},
			"a label the resource includes": {func(tx *sqlate.Tx) error {
				return w.store.AddResourceLabel(t.Context(), tx, access.ResourceLabel{ResourceID: *w.id(t, "atlas"), Label: "hr"})
			}, access.ErrResourceLabelExists},
		} {
			t.Run(name, func(t *testing.T) {
				if err := w.run(t, tc.add); !errors.Is(err, tc.want) {
					t.Errorf("error = %v, want %v", err, tc.want)
				}
			})
		}
		for table, want := range map[string]int{"access_label_set": 2, "access_label": 1, "access_subject_label": 1, "access_resource_label": 1} {
			if n := w.count(t, table); n != want {
				t.Errorf("%s rows = %d, want %d", table, n, want)
			}
		}
		var mode string
		if err := w.db.Pool.QueryRow("SELECT mode FROM access_label_set WHERE name = 'clearance'").Scan(&mode); err != nil {
			t.Fatalf("read the set: %v", err)
		}
		if mode != string(access.All) {
			t.Errorf("mode after a refused add as any = %q, want the first, all", mode)
		}
	})
}

func TestLabels_EveryRefusalLeavesTheTransactionUsable(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		w := filledIn(t, form)
		holder, bare, unknown := w.subject(t, access.Human), w.subject(t, access.Human), uuid.New()
		atlas := *w.id(t, "atlas")
		w.must(t, func(tx *sqlate.Tx) error {
			return errors.Join(
				w.store.AddLabelSet(t.Context(), tx, access.LabelSet{Name: "clearance", Mode: access.All}),
				w.store.AddLabel(t.Context(), tx, access.Label{Name: "hr", Set: "clearance"}),
				w.store.AddSubjectLabel(t.Context(), tx, access.SubjectLabel{SubjectID: holder, Label: "hr"}),
				w.store.AddResourceLabel(t.Context(), tx, access.ResourceLabel{ResourceID: atlas, Label: "hr"}),
			)
		})
		refusals := map[string]struct {
			add  func(*sqlate.Tx) error
			want error
		}{
			"a set of a name in use": {func(tx *sqlate.Tx) error {
				return w.store.AddLabelSet(t.Context(), tx, access.LabelSet{Name: "clearance", Mode: access.Any})
			}, access.ErrLabelSetExists},
			"a set with a mode other than all or any": {func(tx *sqlate.Tx) error {
				return w.store.AddLabelSet(t.Context(), tx, access.LabelSet{Name: "region", Mode: "some"})
			}, access.ErrModeRefused},
			"a set with no mode": {func(tx *sqlate.Tx) error {
				return w.store.AddLabelSet(t.Context(), tx, access.LabelSet{Name: "region"})
			}, access.ErrModeRefused},
			"a set of a name in use, with a mode other than all or any": {func(tx *sqlate.Tx) error {
				return w.store.AddLabelSet(t.Context(), tx, access.LabelSet{Name: "clearance", Mode: "some"})
			}, access.ErrModeRefused},
			"a label in a set that doesn't exist": {func(tx *sqlate.Tx) error {
				return w.store.AddLabel(t.Context(), tx, access.Label{Name: "emea", Set: "region"})
			}, access.ErrLabelSetMissing},
			"a label of a name in use, in a set that doesn't exist": {func(tx *sqlate.Tx) error {
				return w.store.AddLabel(t.Context(), tx, access.Label{Name: "hr", Set: "region"})
			}, access.ErrLabelSetMissing},
			"a label of a name in use": {func(tx *sqlate.Tx) error {
				return w.store.AddLabel(t.Context(), tx, access.Label{Name: "hr", Set: "clearance"})
			}, access.ErrLabelExists},
			"a label for a subject that doesn't exist": {func(tx *sqlate.Tx) error {
				return w.store.AddSubjectLabel(t.Context(), tx, access.SubjectLabel{SubjectID: unknown, Label: "hr"})
			}, access.ErrSubjectMissing},
			"a label that doesn't exist for a subject that doesn't exist": {func(tx *sqlate.Tx) error {
				return w.store.AddSubjectLabel(t.Context(), tx, access.SubjectLabel{SubjectID: unknown, Label: "emea"})
			}, access.ErrSubjectMissing},
			"a subject's label that doesn't exist": {func(tx *sqlate.Tx) error {
				return w.store.AddSubjectLabel(t.Context(), tx, access.SubjectLabel{SubjectID: holder, Label: "emea"})
			}, access.ErrLabelMissing},
			"a label the subject holds": {func(tx *sqlate.Tx) error {
				return w.store.AddSubjectLabel(t.Context(), tx, access.SubjectLabel{SubjectID: holder, Label: "hr"})
			}, access.ErrSubjectLabelExists},
			"a label on a resource that doesn't exist": {func(tx *sqlate.Tx) error {
				return w.store.AddResourceLabel(t.Context(), tx, access.ResourceLabel{ResourceID: unknown, Label: "hr"})
			}, access.ErrResourceMissing},
			"a label that doesn't exist on a resource that doesn't exist": {func(tx *sqlate.Tx) error {
				return w.store.AddResourceLabel(t.Context(), tx, access.ResourceLabel{ResourceID: unknown, Label: "emea"})
			}, access.ErrResourceMissing},
			"a resource's label that doesn't exist": {func(tx *sqlate.Tx) error {
				return w.store.AddResourceLabel(t.Context(), tx, access.ResourceLabel{ResourceID: atlas, Label: "emea"})
			}, access.ErrLabelMissing},
			"a label the resource includes": {func(tx *sqlate.Tx) error {
				return w.store.AddResourceLabel(t.Context(), tx, access.ResourceLabel{ResourceID: atlas, Label: "hr"})
			}, access.ErrResourceLabelExists},
			"the removal of a label the subject doesn't hold": {func(tx *sqlate.Tx) error {
				return w.store.RemoveSubjectLabel(t.Context(), tx, access.SubjectLabel{SubjectID: bare, Label: "hr"})
			}, access.ErrSubjectLabelMissing},
			"the removal of a label that doesn't exist": {func(tx *sqlate.Tx) error {
				return w.store.RemoveSubjectLabel(t.Context(), tx, access.SubjectLabel{SubjectID: holder, Label: "emea"})
			}, access.ErrSubjectLabelMissing},
			"the removal of a label from a subject that doesn't exist": {func(tx *sqlate.Tx) error {
				return w.store.RemoveSubjectLabel(t.Context(), tx, access.SubjectLabel{SubjectID: unknown, Label: "hr"})
			}, access.ErrSubjectLabelMissing},
		}
		for name, tc := range refusals {
			t.Run(name, func(t *testing.T) {
				err := w.run(t, func(tx *sqlate.Tx) error {
					if err := tc.add(tx); !errors.Is(err, tc.want) {
						t.Errorf("error = %v, want %v", err, tc.want)
					}
					return w.store.AddLabelSet(t.Context(), tx, access.LabelSet{Name: "after " + name, Mode: access.Any})
				})
				if err != nil {
					t.Errorf("the statement after the refusal: %v", err)
				}
			})
		}
		for table, want := range map[string]int{"access_label_set": 1 + len(refusals), "access_label": 1, "access_subject_label": 1, "access_resource_label": 1} {
			if n := w.count(t, table); n != want {
				t.Errorf("%s rows = %d, want %d", table, n, want)
			}
		}
	})
}

func TestRemoveSubjectLabel_TakesTheLabelFromItsHolderAndTheirMembers(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		w := labeledIn(t, form)
		granted, other := w.subject(t, access.Group, held{"reader", "east shelf"}), w.subject(t, access.Group)
		member := w.subject(t, access.Human)
		w.join(t, granted, member)
		w.chain(t, granted, other)
		w.wear(t, granted, "hr")
		w.wear(t, other, "hr")
		w.wear(t, member, "finance")
		take := func(subject uuid.UUID, label string) {
			t.Helper()
			w.must(t, func(tx *sqlate.Tx) error {
				return w.store.RemoveSubjectLabel(t.Context(), tx, access.SubjectLabel{SubjectID: subject, Label: label})
			})
		}
		for _, step := range []struct {
			name    string
			subject uuid.UUID
			label   string
			want    []string
		}{
			{"hr from the granted group, which another group holds for", granted, "hr", sorted("east shelf", "atlas", "bestiary")},
			{"hr from the group that holds for it", other, "hr", []string{"east shelf"}},
		} {
			take(step.subject, step.label)
			if got := w.names(t, w.sess, "in_scope", scope(member, read)); !slices.Equal(got, step.want) {
				t.Errorf("after taking %s: in scope = %q, want %q", step.name, got, step.want)
			}
		}
		w.wear(t, member, "hr")
		take(member, "finance")
		if got, want := w.names(t, w.sess, "in_scope", scope(member, read)), sorted("east shelf", "atlas"); !slices.Equal(got, want) {
			t.Errorf("after taking the member's own finance: in scope = %q, want %q", got, want)
		}
		if n := w.count(t, "access_subject_label"); n != 1 {
			t.Errorf("subject labels = %d, want the member's hr alone", n)
		}
	})
}
