package evaluator_test

import (
	"maps"
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/JaimeStill/spike-access-model/dataset"
	"github.com/JaimeStill/spike-access-model/dataset/evaluator"
)

func generated(t *testing.T, size dataset.Size) (*dataset.Dataset, *evaluator.Evaluator) {
	t.Helper()
	d := dataset.Generate(dataset.Seed, size)
	return d, evaluate(t, d)
}

func reader(t *testing.T, d *dataset.Dataset, name string) uuid.UUID {
	t.Helper()
	subject, ok := d.Reader(name)
	if !ok {
		t.Fatalf("no reader is named %q", name)
	}
	return subject
}

func TestGenerated_TotalsFollowFromTheShape(t *testing.T) {
	t.Parallel()
	type totals struct{ units, documents int }
	for name, tc := range map[string]struct {
		size dataset.Size
		want map[string]totals
	}{
		"2k": {dataset.Docs2K, map[string]totals{
			dataset.NoGrants:             {0, 0},
			dataset.OneDocument:          {0, 1},
			dataset.SmallUnit:            {2, 20 - 2},
			dataset.LargeUnit:            {16, 200 - 20},
			dataset.LargestOrganization:  {80, 1_000 - 100},
			dataset.OverlappingGrants:    {16, 200 - 20},
			dataset.MachineUnit:          {3, 50 - 5},
			dataset.OneGroup:             {3, 50 - 5},
			dataset.LabelsHeld:           {4, 100},
			dataset.LabelsMissing:        {4, 100 - 10},
			dataset.ServiceReader:        {160, 2_000 - 200},
			dataset.ServiceOperator:      {160, 2_000},
			dataset.ServiceAdministrator: {0, 0},
		}},
		"100k": {dataset.Docs100K, map[string]totals{
			dataset.NoGrants:             {0, 0},
			dataset.OneDocument:          {0, 1},
			dataset.SmallUnit:            {3, 150 - 15},
			dataset.LargeUnit:            {100, 10_000 - 1_000},
			dataset.LargestOrganization:  {500, 50_000 - 5_000},
			dataset.OverlappingGrants:    {100, 10_000 - 1_000},
			dataset.MachineUnit:          {5, 500 - 50},
			dataset.OneGroup:             {5, 500 - 50},
			dataset.LabelsHeld:           {10, 1_000},
			dataset.LabelsMissing:        {10, 1_000 - 100},
			dataset.ServiceReader:        {1_000, 90_000},
			dataset.ServiceOperator:      {1_000, 100_000},
			dataset.ServiceAdministrator: {0, 0},
		}},
		"1m": {dataset.Docs1M, map[string]totals{
			dataset.NoGrants:             {0, 0},
			dataset.OneDocument:          {0, 1},
			dataset.SmallUnit:            {3, 150 - 15},
			dataset.LargeUnit:            {100, 10_000 - 1_000},
			dataset.LargestOrganization:  {500 + 5_000, 45_000 + 450_000},
			dataset.OverlappingGrants:    {100, 10_000 - 1_000},
			dataset.MachineUnit:          {5, 500 - 50},
			dataset.OneGroup:             {5, 500 - 50},
			dataset.LabelsHeld:           {10, 1_000},
			dataset.LabelsMissing:        {10, 1_000 - 100},
			dataset.ServiceReader:        {10_000, 900_000},
			dataset.ServiceOperator:      {10_000, 1_000_000},
			dataset.ServiceAdministrator: {0, 0},
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d, e := generated(t, tc.size)
			for name, want := range tc.want {
				subject := reader(t, d, name)
				got := totals{len(units(t, e, subject)), len(documents(t, e, subject, evaluator.DocumentOptions{}))}
				if got != want {
					t.Errorf("%s reads %+v, want %+v", name, got, want)
				}
			}
		})
	}
}

func grantedTo(d *dataset.Dataset, holders ...uuid.UUID) map[uuid.UUID]bool {
	granted := map[uuid.UUID]bool{}
	for _, g := range d.Grants {
		if g.ResourceID != nil && slices.Contains(holders, g.SubjectID) {
			granted[*g.ResourceID] = true
		}
	}
	return granted
}

func beneath(d *dataset.Dataset, tops map[uuid.UUID]bool) map[uuid.UUID]bool {
	children := map[uuid.UUID][]uuid.UUID{}
	for _, u := range d.Units {
		if u.ParentID != nil {
			children[*u.ParentID] = append(children[*u.ParentID], u.ID)
		}
	}
	found := map[uuid.UUID]bool{}
	var descend func(uuid.UUID)
	descend = func(unit uuid.UUID) {
		found[unit] = true
		for _, child := range children[unit] {
			descend(child)
		}
	}
	for _, u := range d.Units {
		if tops[u.ID] {
			descend(u.ID)
		}
	}
	return found
}

func labelsOn(d *dataset.Dataset) map[uuid.UUID][]string {
	labels := map[uuid.UUID][]string{}
	for _, l := range d.ResourceLabels {
		labels[l.ResourceID] = append(labels[l.ResourceID], l.Label)
	}
	return labels
}

func unique(t *testing.T, list evaluator.List[dataset.Document]) map[uuid.UUID]bool {
	t.Helper()
	ids := map[uuid.UUID]bool{}
	for _, d := range list {
		if ids[d.ID] {
			t.Errorf("document %s appears twice", d.ID)
		}
		ids[d.ID] = true
	}
	return ids
}

func TestGenerated_AReaderWithoutLabelsReadsTheUnlabeledDocumentsItsGrantsCover(t *testing.T) {
	d, e := generated(t, dataset.Docs2K)
	labels := labelsOn(d)
	for _, name := range []string{
		dataset.OneDocument, dataset.HeavyRecipient, dataset.SmallUnit, dataset.LargeUnit, dataset.LargestOrganization,
		dataset.OverlappingGrants, dataset.MachineUnit, dataset.OneGroup, dataset.ManyGroups, dataset.LabelsMissing,
	} {
		subject := reader(t, d, name)
		holders := []uuid.UUID{subject}
		for _, m := range d.Memberships {
			if m.MemberID == subject {
				holders = append(holders, m.GroupID)
			}
		}
		granted := grantedTo(d, holders...)
		within := beneath(d, granted)
		want := map[uuid.UUID]bool{}
		for _, doc := range d.Documents {
			if (within[doc.UnitID] || granted[doc.ID]) && len(labels[doc.ID]) == 0 {
				want[doc.ID] = true
			}
		}
		got := unique(t, documents(t, e, subject, evaluator.DocumentOptions{}))
		if len(want) == 0 || !maps.Equal(got, want) {
			t.Errorf("%s reads %d documents, want the %d its grants cover", name, len(got), len(want))
		}
		if got := len(units(t, e, subject)); got != len(within) {
			t.Errorf("%s reads %d units, want %d", name, got, len(within))
		}
	}
}

func TestGenerated_TheNestedReaderReachesBothEndsOfTheNestingWithTheTopsLabel(t *testing.T) {
	d, e := generated(t, dataset.Docs2K)
	labels := labelsOn(d)
	top := beneath(d, grantedTo(d, d.Nesting[0]))
	deepest := beneath(d, grantedTo(d, d.Nesting[len(d.Nesting)-1]))
	subject := reader(t, d, dataset.NestedGroup)
	unlabeled, opened := map[bool]int{}, map[bool]int{}
	list := documents(t, e, subject, evaluator.DocumentOptions{})
	unique(t, list)
	for _, doc := range list {
		inTop := top[doc.UnitID]
		if !inTop && !deepest[doc.UnitID] {
			t.Errorf("document %s is beneath neither granted unit", doc.ID)
		}
		if len(labels[doc.ID]) == 0 {
			unlabeled[inTop]++
			continue
		}
		opened[inTop]++
		if !slices.Contains(labels[doc.ID], "project1") {
			t.Errorf("document %s opened to project1 with labels %v", doc.ID, labels[doc.ID])
		}
	}
	if unlabeled[true] != 90 || unlabeled[false] != 45 {
		t.Errorf("unlabeled documents = %d beneath the top's unit and %d beneath the last's, want 90 and 45", unlabeled[true], unlabeled[false])
	}
	if opened[true] != 4 || opened[false] > 2 {
		t.Errorf("labeled documents = %d beneath the top's unit and %d beneath the last's, want 4 and at most 2", opened[true], opened[false])
	}
	if got := len(units(t, e, subject)); got != 4+2 {
		t.Errorf("units = %d, want 6", got)
	}
}

func TestGenerated_TheOperatorsPagesFollowTheOrderOfCreation(t *testing.T) {
	d, e := generated(t, dataset.Docs2K)
	operator := reader(t, d, dataset.ServiceOperator)
	list := documents(t, e, operator, evaluator.DocumentOptions{})
	newest := documents(t, e, operator, evaluator.DocumentOptions{Sort: []evaluator.Sort{desc("created_at")}})
	for number := range 20 {
		page, reversed := list.Page(number+1, 100), newest.Page(number+1, 100)
		if len(page) != 100 || len(reversed) != 100 {
			t.Fatalf("page %d holds %d and %d documents, want 100", number+1, len(page), len(reversed))
		}
		for i := range 100 {
			position := number*100 + i
			if *page[i] != d.Documents[position] {
				t.Errorf("row %d of page %d is %s, want %s", i, number+1, page[i].ID, d.Documents[position].ID)
			}
			if last := d.Documents[1_999-position]; *reversed[i] != last {
				t.Errorf("row %d of page %d, newest first, is %s, want %s", i, number+1, reversed[i].ID, last.ID)
			}
		}
	}
	if past := list.Page(21, 100); len(past) != 0 {
		t.Errorf("the page past the last holds %d documents", len(past))
	}
}

func TestGenerated_RepeatedTitlesFallBackToTheID(t *testing.T) {
	d, e := generated(t, dataset.Docs2K)
	list := documents(t, e, reader(t, d, dataset.ServiceReader), evaluator.DocumentOptions{Sort: []evaluator.Sort{desc("title")}})
	repeated := 0
	for i := 1; i < len(list); i++ {
		before, after := list[i-1], list[i]
		byTitle := strings.Compare(before.Title, after.Title)
		if byTitle == 0 {
			repeated++
		}
		if byTitle < 0 || byTitle == 0 && before.ID.String() <= after.ID.String() {
			t.Errorf("%s %s comes before %s %s", before.Title, before.ID, after.Title, after.ID)
		}
	}
	if repeated == 0 {
		t.Error("no title repeats")
	}
}

func TestGenerated_OrganizationsSortAfterEveryParent(t *testing.T) {
	d, e := generated(t, dataset.Docs2K)
	list := units(t, e, reader(t, d, dataset.ServiceReader), asc("parent_id"))
	for i, u := range list {
		if (u.ParentID == nil) != (i >= 156) {
			t.Errorf("unit %d of 160 has parent %v, want the 4 organizations last", i, u.ParentID)
		}
	}
}
