package dataset_test

import (
	"fmt"
	"regexp"
	"slices"
	"testing"
	"uuid"

	"github.com/JaimeStill/spike-access-model/dataset"
)

var plain = regexp.MustCompile(`^[a-z0-9]{1,200}$`)

func TestGenerate_RowsSatisfyTheSchema(t *testing.T) {
	eachSize(t, func(t *testing.T, _ size, f *facts) {
		ids := map[uuid.UUID]bool{}
		unique := func(id uuid.UUID) {
			if ids[id] {
				t.Errorf("%s names two rows", id)
			}
			ids[id] = true
		}
		type sibling struct {
			parent uuid.UUID
			name   string
		}
		siblings := map[sibling]bool{}
		for _, u := range f.Units {
			if u.ParentID != nil && !ids[*u.ParentID] {
				t.Errorf("unit %s comes before its parent", u.ID)
			}
			unique(u.ID)
			if !plain.MatchString(u.Name) {
				t.Errorf("unit name %q", u.Name)
			}
			key := sibling{f.parents[u.ID], u.Name}
			if siblings[key] {
				t.Errorf("two units named %q under %s", u.Name, key.parent)
			}
			siblings[key] = true
		}
		for _, d := range f.Documents {
			unique(d.ID)
			if !f.isUnit(d.UnitID) {
				t.Errorf("document %s is in the missing unit %s", d.ID, d.UnitID)
			}
			if !plain.MatchString(d.Title) {
				t.Errorf("document title %q", d.Title)
			}
		}
		for _, s := range f.Subjects {
			unique(s.ID)
			if s.Kind != dataset.Human && s.Kind != dataset.Machine && s.Kind != dataset.Group {
				t.Errorf("subject %s has kind %q", s.ID, s.Kind)
			}
		}
		memberships := map[dataset.Membership]bool{}
		for _, m := range f.Memberships {
			if f.kinds[m.GroupID] != dataset.Group || f.kinds[m.MemberID] == "" || memberships[m] {
				t.Errorf("membership %+v is repeated, or names a missing subject", m)
			}
			memberships[m] = true
		}
		type grant struct {
			subject  uuid.UUID
			role     string
			resource uuid.UUID
		}
		grants := map[grant]bool{}
		for _, g := range f.Grants {
			key := grant{subject: g.SubjectID, role: g.Role}
			if g.ResourceID != nil {
				key.resource = *g.ResourceID
				if _, ok := f.documents[key.resource]; !ok && !f.isUnit(key.resource) {
					t.Errorf("grant %+v names a missing resource", key)
				}
			}
			if f.kinds[g.SubjectID] == "" || grants[key] {
				t.Errorf("grant %+v is repeated, or names a missing subject", key)
			}
			grants[key] = true
			if g.ResourceID != nil && g.Role != "reader" && g.Role != "editor" {
				t.Errorf("grant %+v has another role than reader and editor", key)
			}
		}
		held := map[dataset.SubjectLabel]bool{}
		for _, l := range f.SubjectLabels {
			if f.kinds[l.SubjectID] == "" || f.sets[l.Label].Name == "" || held[l] {
				t.Errorf("held label %+v is repeated, or names a missing row", l)
			}
			held[l] = true
		}
		on := map[dataset.ResourceLabel]bool{}
		for _, l := range f.ResourceLabels {
			if _, ok := f.documents[l.ResourceID]; !ok || f.sets[l.Label].Name == "" || on[l] {
				t.Errorf("document label %+v is repeated, or names a missing row", l)
			}
			on[l] = true
		}
	})
}

func TestGenerate_UnitsAreSixDeepAndUnevenlyFilled(t *testing.T) {
	eachSize(t, func(t *testing.T, s size, f *facts) {
		deepest := 0
		for _, u := range f.Units {
			deepest = max(deepest, len(f.unitsAbove(u.ID)))
		}
		equal(t, "depth", deepest, 6)
		direct := map[uuid.UUID]int{}
		fullest := 0
		for _, d := range f.Documents {
			direct[d.UnitID]++
			fullest = max(fullest, direct[d.UnitID])
		}
		if len(direct) == len(f.Units) {
			t.Error("no unit is empty")
		}
		if mean := s.documents / s.units; fullest < 3*mean {
			t.Errorf("the fullest unit holds %d documents, want at least three times the mean %d", fullest, mean)
		}
	})
}

func TestGenerate_SharesWithOneToFiveHoldersEqually(t *testing.T) {
	eachSize(t, func(t *testing.T, s size, f *facts) {
		holders := map[uuid.UUID]map[uuid.UUID]bool{}
		roles, kinds := map[string]int{}, map[dataset.Kind]int{}
		for _, g := range f.Grants {
			if g.ResourceID == nil || f.isUnit(*g.ResourceID) {
				continue
			}
			if holders[*g.ResourceID] == nil {
				holders[*g.ResourceID] = map[uuid.UUID]bool{}
			}
			if holders[*g.ResourceID][g.SubjectID] {
				t.Errorf("%s holds two grants on document %s", g.SubjectID, *g.ResourceID)
			}
			holders[*g.ResourceID][g.SubjectID] = true
			roles[g.Role]++
			kinds[f.kinds[g.SubjectID]]++
		}
		counts := map[int]int{}
		for _, h := range holders {
			counts[len(h)]++
		}
		for n := 1; n <= 5; n++ {
			equal(t, fmt.Sprintf("documents with %d holders", n), counts[n], s.documents/25)
		}
		if len(roles) != 2 || roles["reader"] == 0 || roles["editor"] == 0 {
			t.Errorf("roles on single documents = %v, want both reader and editor", roles)
		}
		if len(kinds) != 2 || kinds[dataset.Human] == 0 || kinds[dataset.Group] == 0 {
			t.Errorf("holders of single documents = %v, want both people and groups", kinds)
		}
	})
}

func (f *facts) levels(t *testing.T) map[uuid.UUID]int {
	t.Helper()
	level, waiting := map[uuid.UUID]int{}, map[uuid.UUID]int{}
	var ready []uuid.UUID
	groups := 0
	for id, kind := range f.kinds {
		if kind != dataset.Group {
			continue
		}
		groups++
		waiting[id] = len(f.containers[id])
		if waiting[id] == 0 {
			ready = append(ready, id)
			level[id] = 1
		}
	}
	settled := 0
	for ; len(ready) > 0; settled++ {
		group := ready[0]
		ready = ready[1:]
		for _, member := range f.members[group] {
			if f.kinds[member] != dataset.Group {
				continue
			}
			level[member] = max(level[member], level[group]+1)
			if waiting[member]--; waiting[member] == 0 {
				ready = append(ready, member)
			}
		}
	}
	if settled != groups {
		t.Errorf("%d groups contain themselves or are beneath one that does", groups-settled)
	}
	return level
}

func (f *facts) connected(group uuid.UUID) map[uuid.UUID]bool {
	seen := map[uuid.UUID]bool{group: true}
	for queue := []uuid.UUID{group}; len(queue) > 0; queue = queue[1:] {
		for _, next := range slices.Concat(f.members[queue[0]], f.containers[queue[0]]) {
			if f.kinds[next] == dataset.Group && !seen[next] {
				seen[next] = true
				queue = append(queue, next)
			}
		}
	}
	return seen
}

func TestGenerate_NestsGroupsWithoutACycle(t *testing.T) {
	eachSize(t, func(t *testing.T, s size, f *facts) {
		level := f.levels(t)
		nesting := f.connected(f.Nesting[0])
		equal(t, "groups in the largest nesting", len(nesting), s.nesting)
		equal(t, "groups named as the nesting", len(f.Nesting), s.nesting)
		deepest, twoPaths := 0, 0
		for i, group := range f.Nesting {
			if !nesting[group] {
				t.Errorf("group %s is named in the nesting and stands outside it", group)
			}
			if i > 0 && len(f.containers[group]) == 0 {
				t.Errorf("group %s is a second top group", group)
			}
			deepest = max(deepest, level[group])
			if len(f.containers[group]) > 1 {
				twoPaths++
			}
		}
		equal(t, "levels in the nesting", deepest, 5)
		equal(t, "level of the last group", level[f.Nesting[len(f.Nesting)-1]], 5)
		if twoPaths == 0 {
			t.Error("no group is reached by two paths")
		}
		seen := map[uuid.UUID]bool{}
		for id, kind := range f.kinds {
			if kind != dataset.Group || nesting[id] || seen[id] {
				continue
			}
			other := f.connected(id)
			for group := range other {
				seen[group] = true
			}
			if len(other) >= s.nesting {
				t.Errorf("another nesting has %d groups", len(other))
			}
		}
	})
}

func TestGenerate_ChainStandsApart(t *testing.T) {
	eachSize(t, func(t *testing.T, _ size, f *facts) {
		equal(t, "groups in the chain", len(f.Chain), 5)
		equal(t, "groups joined to the chain", len(f.connected(f.Chain[0])), 5)
		for i, group := range f.Chain {
			if want := f.Chain[i+1 : min(i+2, len(f.Chain))]; !slices.Equal(f.members[group], want) {
				t.Errorf("group %d of the chain has members %v, want %v", i, f.members[group], want)
			}
			equal(t, "grants and labels in the chain", len(f.grants[group])+len(f.held[group]), 0)
		}
	})
}

func TestGenerate_LabelsAreSplitByMode(t *testing.T) {
	eachSize(t, func(t *testing.T, s size, f *facts) {
		modes, perSet := map[dataset.Mode]int{}, map[string]int{}
		for _, set := range f.LabelSets {
			modes[set.Mode]++
		}
		equal(t, "all sets", modes[dataset.All], 2)
		equal(t, "any sets", modes[dataset.Any], 2)
		names := map[string]bool{}
		for _, l := range f.Labels {
			perSet[l.Set]++
			names[l.Name] = true
		}
		equal(t, "label names", len(names), 20)
		for _, set := range f.LabelSets {
			equal(t, "labels in "+set.Name, perSet[set.Name], 5)
		}
		allOnly, anyOnly, both := 0, 0, 0
		for _, labels := range f.labels {
			all, anyOf := false, false
			for _, l := range labels {
				all = all || f.sets[l].Mode == dataset.All
				anyOf = anyOf || f.sets[l].Mode == dataset.Any
			}
			switch {
			case all && anyOf:
				both++
			case all:
				allOnly++
			case anyOf:
				anyOnly++
			}
		}
		equal(t, "documents with all labels only", allOnly, s.documents/25)
		equal(t, "documents with any labels only", anyOnly, s.documents/25)
		equal(t, "documents with both", both, s.documents/50)
	})
}

func TestGenerate_RepeatsSomeTitles(t *testing.T) {
	eachSize(t, func(t *testing.T, _ size, f *facts) {
		titles := map[string]int{}
		for _, d := range f.Documents {
			titles[d.Title]++
		}
		if len(titles) == len(f.Documents) || len(titles) < 500 {
			t.Errorf("%d documents have %d titles, want some repeated and many different", len(f.Documents), len(titles))
		}
	})
}
