package dataset_test

import (
	"slices"
	"testing"
	"uuid"

	"github.com/JaimeStill/spike-access-model/dataset"
)

func named(t *testing.T, f *facts, name string) uuid.UUID {
	t.Helper()
	id, ok := f.Reader(name)
	if !ok {
		t.Fatalf("no reader is named %q", name)
	}
	return id
}

func (f *facts) unitGrants(t *testing.T, subject uuid.UUID) []uuid.UUID {
	t.Helper()
	var units []uuid.UUID
	for _, g := range f.grants[subject] {
		if g.ResourceID != nil && f.isUnit(*g.ResourceID) {
			if g.Role != "reader" {
				t.Errorf("%s is a %s of a unit, want a reader", subject, g.Role)
			}
			units = append(units, *g.ResourceID)
		}
	}
	return units
}

func (f *facts) labelsBeneath(unit uuid.UUID) map[string]bool {
	labels := map[string]bool{}
	for _, d := range f.Documents {
		if len(f.labels[d.ID]) > 0 && slices.Contains(f.unitsAbove(d.UnitID), unit) {
			for _, l := range f.labels[d.ID] {
				labels[l] = true
			}
		}
	}
	return labels
}

func TestReader_HoldsOnlyWhatItsNameSays(t *testing.T) {
	type holding struct{ units, documents, service, groups, labels int }
	eachSize(t, func(t *testing.T, s size, f *facts) {
		largest := 1
		if s.roots == 10 {
			largest = 2
		}
		want := map[string]holding{
			dataset.NoGrants:             {},
			dataset.OneDocument:          {documents: 1},
			dataset.HeavyRecipient:       {documents: s.heavy},
			dataset.SmallUnit:            {units: 1},
			dataset.LargeUnit:            {units: 1},
			dataset.LargestOrganization:  {units: largest},
			dataset.OverlappingGrants:    {units: 2, documents: 1},
			dataset.MachineUnit:          {units: 1},
			dataset.OneGroup:             {groups: 1},
			dataset.NestedGroup:          {groups: 1},
			dataset.ManyGroups:           {groups: s.many},
			dataset.LabelsHeld:           {units: 1, labels: len(f.held[named(t, f, dataset.LabelsHeld)])},
			dataset.LabelsMissing:        {units: 1},
			dataset.ServiceReader:        {service: 1},
			dataset.ServiceOperator:      {service: 1, labels: 20},
			dataset.ServiceAdministrator: {service: 1},
		}
		equal(t, "readers", len(f.Readers), 16)
		for _, r := range f.Readers {
			expected, ok := want[r.Name]
			if !ok {
				t.Errorf("unexpected reader %q", r.Name)
			}
			var got holding
			got.groups, got.labels = len(f.containers[r.SubjectID]), len(f.held[r.SubjectID])
			got.units = len(f.unitGrants(t, r.SubjectID))
			for _, g := range f.grants[r.SubjectID] {
				if g.ResourceID == nil {
					got.service++
				}
			}
			got.documents = len(f.grants[r.SubjectID]) - got.units - got.service
			if got != expected {
				t.Errorf("%s holds %+v, want %+v", r.Name, got, expected)
			}
			kind := dataset.Human
			if r.Name == dataset.MachineUnit {
				kind = dataset.Machine
			}
			if f.kinds[r.SubjectID] != kind {
				t.Errorf("%s is a %s, want a %s", r.Name, f.kinds[r.SubjectID], kind)
			}
		}
	})
}

func TestReader_ReportsAnUnknownName(t *testing.T) {
	if id, ok := sizes[0].facts().Reader("nobody"); ok {
		t.Errorf("Reader(nobody) = %s, want none", id)
	}
}

func TestReader_UnitsHoldTheDocumentsTheirNamesSay(t *testing.T) {
	eachSize(t, func(t *testing.T, s size, f *facts) {
		unit := func(name string) uuid.UUID { return f.unitGrants(t, named(t, f, name))[0] }
		equal(t, "documents beneath the small unit", f.beneath[unit(dataset.SmallUnit)], s.smallUnit)
		equal(t, "documents beneath the large unit", f.beneath[unit(dataset.LargeUnit)], s.largeUnit)
		if f.beneath[unit(dataset.MachineUnit)] == 0 {
			t.Error("the machine's unit has no document beneath it")
		}
		organizations := f.unitGrants(t, named(t, f, dataset.LargestOrganization))
		for _, id := range organizations {
			if f.parents[id] != uuid.Nil() {
				t.Errorf("%s is not an organization", id)
			}
		}
		equal(t, "documents in the last granted organization", f.beneath[organizations[len(organizations)-1]], s.largest)
	})
}

func TestReader_SingleDocumentsAreUnlabeled(t *testing.T) {
	eachSize(t, func(t *testing.T, _ size, f *facts) {
		one := f.grants[named(t, f, dataset.OneDocument)][0]
		equal(t, "labels on the one document", len(f.labels[*one.ResourceID]), 0)

		reader := named(t, f, dataset.OverlappingGrants)
		units := f.unitGrants(t, reader)
		if f.parents[units[0]] != uuid.Nil() || f.parents[units[1]] == uuid.Nil() || !slices.Contains(f.unitsAbove(units[1]), units[0]) {
			t.Errorf("units %v are not an organization and a unit in it", units)
		}
		for _, g := range f.grants[reader] {
			if d, ok := f.documents[*g.ResourceID]; ok && (d.UnitID != units[1] || len(f.labels[d.ID]) > 0) {
				t.Errorf("document %s is labeled, or not in the granted unit", d.ID)
			}
		}
	})
}

func TestReader_GroupsMadeForReadersServeNoOneElse(t *testing.T) {
	eachSize(t, func(t *testing.T, _ size, f *facts) {
		for _, name := range []string{dataset.OneGroup, dataset.ManyGroups} {
			reader := named(t, f, name)
			units := map[uuid.UUID]bool{}
			for _, group := range f.containers[reader] {
				if !slices.Equal(f.members[group], []uuid.UUID{reader}) || len(f.containers[group]) > 0 || len(f.held[group]) > 0 {
					t.Errorf("group %s made for %s has another member, is nested, or holds a label", group, name)
				}
				granted := f.unitGrants(t, group)
				if len(granted) != 1 || len(f.grants[group]) != 1 {
					t.Fatalf("group %s made for %s holds %d grants, want one on a unit", group, name, len(f.grants[group]))
				}
				units[granted[0]] = true
			}
			equal(t, "units granted to the groups of "+name, len(units), len(f.containers[reader]))
		}

		reader := named(t, f, dataset.NestedGroup)
		last := len(f.Nesting) - 1
		for i, group := range f.Nesting {
			grants, labels := 0, 0
			if i == 0 {
				grants, labels = 1, 1
			}
			if i == last {
				grants = 1
			}
			equal(t, "unit grants in the nesting", len(f.unitGrants(t, group)), grants)
			equal(t, "grants in the nesting", len(f.grants[group]), grants)
			equal(t, "labels in the nesting", len(f.held[group]), labels)
			for _, member := range f.members[group] {
				if f.kinds[member] != dataset.Group && (i != last || member != reader) {
					t.Errorf("%s is a member of group %d of the nesting", member, i)
				}
			}
		}
		if !slices.Equal(f.members[f.Nesting[last]], []uuid.UUID{reader}) {
			t.Error("the nested reader is not the last group's only member")
		}
		equal(t, "groups containing the nested reader's", len(f.containers[f.Nesting[last]]), 2)
	})
}

func TestReader_NestingsTopLabelOpensSomeDocuments(t *testing.T) {
	eachSize(t, func(t *testing.T, _ size, f *facts) {
		top := f.Nesting[0]
		unit, label := f.unitGrants(t, top)[0], f.held[top][0]
		opened, blocked := 0, 0
		for _, d := range f.Documents {
			labels := f.labels[d.ID]
			if len(labels) == 0 || !slices.Contains(f.unitsAbove(d.UnitID), unit) {
				continue
			}
			passes := len(labels) > 1 && slices.Contains(labels, label)
			for _, l := range labels {
				passes = passes && f.sets[l] == f.sets[label] && f.sets[l].Mode == dataset.Any
			}
			if passes {
				opened++
			} else {
				blocked++
			}
		}
		if opened == 0 || blocked == 0 {
			t.Errorf("the label opens %d labeled documents and leaves %d blocked, want some of each", opened, blocked)
		}
	})
}

func TestReader_LabelsDecideBetweenThePair(t *testing.T) {
	eachSize(t, func(t *testing.T, _ size, f *facts) {
		held, missing := named(t, f, dataset.LabelsHeld), named(t, f, dataset.LabelsMissing)
		units := f.unitGrants(t, held)
		if !slices.Equal(units, f.unitGrants(t, missing)) {
			t.Error("the pair hold different grants")
		}
		needed := f.labelsBeneath(units[0])
		if len(needed) == 0 {
			t.Fatal("no document beneath the pair's unit is labeled")
		}
		for label := range needed {
			if !slices.Contains(f.held[held], label) {
				t.Errorf("the labeled reader lacks %s", label)
			}
		}
		equal(t, "labels the labeled reader holds", len(f.held[held]), len(needed))
	})
}
