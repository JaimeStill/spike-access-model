//go:build integration

package access_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/standards-lab/sqlate"
	"github.com/standards-lab/sqlate/query"

	"github.com/JaimeStill/spike-access-model/sdk/access"
)

func (w *world) labelManager(t *testing.T) uuid.UUID {
	t.Helper()
	managers := w.subject(t, access.Group, held{"administrator", everywhere})
	manager := w.subject(t, access.Human)
	w.join(t, managers, manager)
	return manager
}

func everyPage[T any](t *testing.T, read func(access.Read) (query.Collection[T], error), first access.Read) ([]T, int) {
	t.Helper()
	var out []T
	total := -1
	page, err := read(first)
	for err == nil {
		if total >= 0 && page.Total != total {
			t.Errorf("total = %d, want the first page's %d", page.Total, total)
		}
		total = page.Total
		out = append(out, page.Items...)
		if !page.More {
			break
		}
		if page.Next == "" {
			t.Fatalf("page = %+v, want a cursor", page)
		}
		page, err = read(access.Read{Directives: first.Directives, Page: first.Page, After: page.Next})
	}
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	return out, total
}

func labelNames(labels []access.Label) []string {
	out := make([]string, len(labels))
	for i, l := range labels {
		out[i] = l.Name + " in " + l.Set
	}
	return out
}

func TestManager_AServiceWideManagerMakesLabelsAndGivesThemOnTheNextStatement(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		w, m := managed(t, form)
		manager := w.labelManager(t)
		run := func(change func(*sqlate.Tx) error) {
			t.Helper()
			w.must(t, change)
		}
		run(func(tx *sqlate.Tx) error {
			return errors.Join(
				m.AddLabelSet(t.Context(), tx, manager, access.LabelSet{Name: "clearance", Mode: access.All}),
				m.AddLabel(t.Context(), tx, manager, access.Label{Name: "hr", Set: "clearance"}),
			)
		})
		w.tag(t, "atlas", "hr")
		reader, group := w.subject(t, access.Human, held{"reader", "east shelf"}), w.subject(t, access.Group)
		reach := func(step string, want ...string) {
			t.Helper()
			if got := w.names(t, w.sess, "in_scope", scope(reader, read)); !slices.Equal(got, sorted(want...)) {
				t.Errorf("%s: in scope = %q, want %q", step, got, sorted(want...))
			}
		}
		holding := access.SubjectLabel{SubjectID: reader, Label: "hr"}

		reach("before the label", "east shelf", "bestiary")
		run(func(tx *sqlate.Tx) error { return m.AddSubjectLabel(t.Context(), tx, manager, holding) })
		reach("holding the label", "east shelf", "atlas", "bestiary")
		run(func(tx *sqlate.Tx) error { return m.RemoveSubjectLabel(t.Context(), tx, manager, holding) })
		reach("after the label is taken", "east shelf", "bestiary")

		w.join(t, group, reader)
		run(func(tx *sqlate.Tx) error {
			return m.AddSubjectLabel(t.Context(), tx, manager, access.SubjectLabel{SubjectID: group, Label: "hr"})
		})
		reach("through a group", "east shelf", "atlas", "bestiary")
		run(func(tx *sqlate.Tx) error {
			return m.RemoveSubjectLabel(t.Context(), tx, manager, access.SubjectLabel{SubjectID: group, Label: "hr"})
		})
		reach("after the group's label is taken", "east shelf", "bestiary")
	})
}

func TestManager_RefusesLabelChangesWithoutServiceWideManagementBeforeAnythingElse(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		w, m := managed(t, form)
		manager := w.labelManager(t)
		group := w.subject(t, access.Group, held{"administrator", "library"})
		member := w.subject(t, access.Human)
		w.join(t, group, member)
		w.must(t, func(tx *sqlate.Tx) error {
			return errors.Join(
				m.AddLabelSet(t.Context(), tx, manager, access.LabelSet{Name: "clearance", Mode: access.All}),
				m.AddLabel(t.Context(), tx, manager, access.Label{Name: "hr", Set: "clearance"}),
				m.AddSubjectLabel(t.Context(), tx, manager, access.SubjectLabel{SubjectID: member, Label: "hr"}),
			)
		})
		callers := map[string]uuid.UUID{
			"an ID with no subject":                        uuid.New(),
			"a subject with no grant":                      w.subject(t, access.Human),
			"a reader of everything":                       w.subject(t, access.Human, held{"reader", everywhere}, held{"curator", everywhere}),
			"an administrator of a resource":               w.subject(t, access.Human, held{"administrator", "library"}),
			"a member of a group administering a resource": member,
		}
		changes := map[string]func(*sqlate.Tx, uuid.UUID) error{
			"a new set": func(tx *sqlate.Tx, caller uuid.UUID) error {
				return m.AddLabelSet(t.Context(), tx, caller, access.LabelSet{Name: "region", Mode: access.Any})
			},
			"a set of a name in use": func(tx *sqlate.Tx, caller uuid.UUID) error {
				return m.AddLabelSet(t.Context(), tx, caller, access.LabelSet{Name: "clearance", Mode: access.Any})
			},
			"a set of a blank name and no mode": func(tx *sqlate.Tx, caller uuid.UUID) error {
				return m.AddLabelSet(t.Context(), tx, caller, access.LabelSet{Name: " "})
			},
			"a new label": func(tx *sqlate.Tx, caller uuid.UUID) error {
				return m.AddLabel(t.Context(), tx, caller, access.Label{Name: "finance", Set: "clearance"})
			},
			"a label in a set that doesn't exist": func(tx *sqlate.Tx, caller uuid.UUID) error {
				return m.AddLabel(t.Context(), tx, caller, access.Label{Name: "emea", Set: "region"})
			},
			"a label given": func(tx *sqlate.Tx, caller uuid.UUID) error {
				return m.AddSubjectLabel(t.Context(), tx, caller, access.SubjectLabel{SubjectID: caller, Label: "hr"})
			},
			"a label given that doesn't exist": func(tx *sqlate.Tx, caller uuid.UUID) error {
				return m.AddSubjectLabel(t.Context(), tx, caller, access.SubjectLabel{SubjectID: member, Label: "emea"})
			},
			"a label taken": func(tx *sqlate.Tx, caller uuid.UUID) error {
				return m.RemoveSubjectLabel(t.Context(), tx, caller, access.SubjectLabel{SubjectID: member, Label: "hr"})
			},
			"a label taken whose name isn't UTF-8": func(tx *sqlate.Tx, caller uuid.UUID) error {
				return m.RemoveSubjectLabel(t.Context(), tx, caller, access.SubjectLabel{SubjectID: member, Label: "\xff"})
			},
		}
		page := access.Read{Page: query.Page{Number: 1, Size: 10}}
		for name, caller := range callers {
			t.Run(name, func(t *testing.T) {
				err := w.run(t, func(tx *sqlate.Tx) error {
					for change, run := range changes {
						if err := run(tx, caller); !errors.Is(err, access.ErrRefused) {
							t.Errorf("%s: error = %v, want %v", change, err, access.ErrRefused)
						}
					}
					sets, err := m.LabelSets(t.Context(), tx, caller, page)
					if err != nil || len(sets.Items) != 0 || sets.Total != 0 || sets.More {
						t.Errorf("LabelSets = %+v, %v, want an empty page with a total of 0", sets, err)
					}
					labels, err := m.Labels(t.Context(), tx, caller, page)
					if err != nil || len(labels.Items) != 0 || labels.Total != 0 || labels.More {
						t.Errorf("Labels = %+v, %v, want an empty page with a total of 0", labels, err)
					}
					own, err := m.SubjectLabels(t.Context(), tx, caller, member, page)
					if err != nil || len(own.Items) != 0 || own.Total != 0 || own.More {
						t.Errorf("SubjectLabels = %+v, %v, want an empty page with a total of 0", own, err)
					}
					return err
				})
				if err != nil {
					t.Errorf("the transaction after the refusals: %v", err)
				}
			})
		}
		for table, want := range map[string]int{"access_label_set": 1, "access_label": 1, "access_subject_label": 1} {
			if n := w.count(t, table); n != want {
				t.Errorf("%s rows = %d, want %d", table, n, want)
			}
		}
	})
}

func TestManager_RefusesEachLabelConflictForAManagerAndLeavesTheTransactionUsable(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		w, m := managed(t, form)
		manager := w.labelManager(t)
		holder, bare := w.subject(t, access.Human), w.subject(t, access.Group)
		longest := strings.Repeat("é", 200)
		w.must(t, func(tx *sqlate.Tx) error {
			return errors.Join(
				m.AddLabelSet(t.Context(), tx, manager, access.LabelSet{Name: "clearance", Mode: access.All}),
				m.AddLabelSet(t.Context(), tx, manager, access.LabelSet{Name: longest, Mode: access.Any}),
				m.AddLabel(t.Context(), tx, manager, access.Label{Name: "hr", Set: "clearance"}),
				m.AddLabel(t.Context(), tx, manager, access.Label{Name: "r&d/east %", Set: longest}),
				m.AddSubjectLabel(t.Context(), tx, manager, access.SubjectLabel{SubjectID: holder, Label: "hr"}),
			)
		})
		refusals := map[string]struct {
			change func(*sqlate.Tx) error
			want   error
		}{
			"a set of a name in use": {func(tx *sqlate.Tx) error {
				return m.AddLabelSet(t.Context(), tx, manager, access.LabelSet{Name: "clearance", Mode: access.Any})
			}, access.ErrLabelSetExists},
			"a set with a mode other than all or any": {func(tx *sqlate.Tx) error {
				return m.AddLabelSet(t.Context(), tx, manager, access.LabelSet{Name: "region", Mode: "some"})
			}, access.ErrModeRefused},
			"a set of a name over 200 characters": {func(tx *sqlate.Tx) error {
				return m.AddLabelSet(t.Context(), tx, manager, access.LabelSet{Name: longest + "e", Mode: access.Any})
			}, access.ErrNameRefused},
			"a label of a blank name": {func(tx *sqlate.Tx) error {
				return m.AddLabel(t.Context(), tx, manager, access.Label{Name: "", Set: "clearance"})
			}, access.ErrNameRefused},
			"a label in a set that doesn't exist": {func(tx *sqlate.Tx) error {
				return m.AddLabel(t.Context(), tx, manager, access.Label{Name: "emea", Set: "region"})
			}, access.ErrLabelSetMissing},
			"a label of a name in use": {func(tx *sqlate.Tx) error {
				return m.AddLabel(t.Context(), tx, manager, access.Label{Name: "hr", Set: longest})
			}, access.ErrLabelExists},
			"a label for a subject that doesn't exist": {func(tx *sqlate.Tx) error {
				return m.AddSubjectLabel(t.Context(), tx, manager, access.SubjectLabel{SubjectID: uuid.New(), Label: "hr"})
			}, access.ErrSubjectMissing},
			"a label that doesn't exist": {func(tx *sqlate.Tx) error {
				return m.AddSubjectLabel(t.Context(), tx, manager, access.SubjectLabel{SubjectID: bare, Label: "emea"})
			}, access.ErrLabelMissing},
			"a label of a name with a NUL": {func(tx *sqlate.Tx) error {
				return m.AddSubjectLabel(t.Context(), tx, manager, access.SubjectLabel{SubjectID: bare, Label: "h\x00r"})
			}, access.ErrNameRefused},
			"a label the subject holds": {func(tx *sqlate.Tx) error {
				return m.AddSubjectLabel(t.Context(), tx, manager, access.SubjectLabel{SubjectID: holder, Label: "hr"})
			}, access.ErrSubjectLabelExists},
			"the removal of a label the subject doesn't hold": {func(tx *sqlate.Tx) error {
				return m.RemoveSubjectLabel(t.Context(), tx, manager, access.SubjectLabel{SubjectID: bare, Label: "hr"})
			}, access.ErrSubjectLabelMissing},
			"the removal of a label whose name isn't UTF-8": {func(tx *sqlate.Tx) error {
				return m.RemoveSubjectLabel(t.Context(), tx, manager, access.SubjectLabel{SubjectID: holder, Label: "h\xffr"})
			}, access.ErrNameRefused},
		}
		for name, tc := range refusals {
			t.Run(name, func(t *testing.T) {
				err := w.run(t, func(tx *sqlate.Tx) error {
					if err := tc.change(tx); !errors.Is(err, tc.want) {
						t.Errorf("error = %v, want %v", err, tc.want)
					}
					return m.AddLabelSet(t.Context(), tx, manager, access.LabelSet{Name: "after " + name, Mode: access.Any})
				})
				if err != nil {
					t.Errorf("the statement after the refusal: %v", err)
				}
			})
		}
		for table, want := range map[string]int{"access_label_set": 2 + len(refusals), "access_label": 2, "access_subject_label": 1} {
			if n := w.count(t, table); n != want {
				t.Errorf("%s rows = %d, want %d", table, n, want)
			}
		}
	})
}

func TestManager_ListsLabelSetsLabelsAndASubjectsOwnLabels(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		w, m := managed(t, form)
		manager := w.labelManager(t)
		for _, s := range labelSets {
			w.must(t, func(tx *sqlate.Tx) error {
				if err := m.AddLabelSet(t.Context(), tx, manager, s.set); err != nil {
					return err
				}
				for _, label := range s.labels {
					if err := m.AddLabel(t.Context(), tx, manager, access.Label{Name: label, Set: s.set.Name}); err != nil {
						return err
					}
				}
				return nil
			})
		}
		group, member := w.subject(t, access.Group), w.subject(t, access.Human)
		w.join(t, group, member)
		w.wear(t, group, "hr")
		w.wear(t, member, "finance", "amer")
		first := func(sort string, filters ...query.Filter) access.Read {
			return access.Read{Directives: query.Directives{Sort: []query.Sort{{Field: sort}}, Filters: filters}, Page: query.Page{Number: 1, Size: 1}}
		}

		sets, total := everyPage(t, func(r access.Read) (query.Collection[access.LabelSet], error) {
			return m.LabelSets(t.Context(), w.sess, manager, r)
		}, first("name"))
		if want := []access.LabelSet{labelSets[0].set, labelSets[1].set}; !slices.Equal(sets, want) || total != 2 {
			t.Errorf("label sets = %+v of %d, want %+v", sets, total, want)
		}
		anyOf, total := everyPage(t, func(r access.Read) (query.Collection[access.LabelSet], error) {
			return m.LabelSets(t.Context(), w.sess, manager, r)
		}, first("mode", query.Filter{Field: "mode", Op: query.OpEq, Value: "any"}))
		if want := []access.LabelSet{labelSets[1].set}; !slices.Equal(anyOf, want) || total != 1 {
			t.Errorf("any sets = %+v of %d, want %+v", anyOf, total, want)
		}

		labels, total := everyPage(t, func(r access.Read) (query.Collection[access.Label], error) {
			return m.Labels(t.Context(), w.sess, manager, r)
		}, first("name"))
		if got, want := labelNames(labels), []string{"amer in region", "emea in region", "finance in clearance", "hr in clearance"}; !slices.Equal(got, want) || total != 4 {
			t.Errorf("labels = %q of %d, want %q", got, total, want)
		}
		inSet, total := everyPage(t, func(r access.Read) (query.Collection[access.Label], error) {
			return m.Labels(t.Context(), w.sess, manager, r)
		}, first("set", query.Filter{Field: "set", Op: query.OpEq, Value: "clearance"}))
		if got, want := sorted(labelNames(inSet)...), []string{"finance in clearance", "hr in clearance"}; !slices.Equal(got, want) || total != 2 {
			t.Errorf("labels in clearance = %q of %d, want %q", got, total, want)
		}

		own := func(caller, subject uuid.UUID) ([]string, int) {
			t.Helper()
			labels, total := everyPage(t, func(r access.Read) (query.Collection[access.Label], error) {
				return m.SubjectLabels(t.Context(), w.sess, caller, subject, r)
			}, first("name"))
			return labelNames(labels), total
		}
		if got, total := own(manager, member); !slices.Equal(got, []string{"amer in region", "finance in clearance"}) || total != 2 {
			t.Errorf("the member's own labels = %q of %d, want amer and finance, not the group's hr", got, total)
		}
		if got, total := own(manager, group); !slices.Equal(got, []string{"hr in clearance"}) || total != 1 {
			t.Errorf("the group's own labels = %q of %d, want hr", got, total)
		}
		if got, total := own(manager, uuid.New()); len(got) != 0 || total != 0 {
			t.Errorf("an unknown subject's labels = %q of %d, want none", got, total)
		}
		if got, total := own(member, member); len(got) != 0 || total != 0 {
			t.Errorf("the member's own labels, as the member = %q of %d, want none", got, total)
		}

		read := func(filter query.Filter) (query.Collection[access.Label], error) {
			return m.Labels(t.Context(), w.sess, manager, access.Read{Directives: query.Directives{Filters: []query.Filter{filter}}, Page: query.Page{Number: 1, Size: 10}})
		}
		if _, err := read(query.Filter{Field: "rank", Op: query.OpEq, Value: "1"}); !errors.Is(err, query.ErrDirectives) {
			t.Errorf("a filter on an unknown field: error = %v, want %v", err, query.ErrDirectives)
		}
		if page, err := read(query.Filter{Field: "set", Op: query.OpLike, Value: "clear%"}); err != nil || page.Total != 2 {
			t.Errorf("a like filter on set = %+v, %v, want the two labels in clearance", page, err)
		}
	})
}
