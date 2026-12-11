package evaluator

import (
	"fmt"
	"slices"
	"uuid"

	"github.com/JaimeStill/spike-access-model/dataset"
)

// See README.md, docs/one-predicate.md, docs/nested-groups.md, docs/label-sets.md, and docs/access-management.md

var roleReads = map[string]bool{
	"reader":        true,
	"editor":        true,
	"operator":      true,
	"labeler":       true,
	"administrator": false,
}

type reach struct {
	everywhere bool
	granted    map[uuid.UUID]bool
	held       map[string]bool
}

func (e *Evaluator) reachOf(subject uuid.UUID) reach {
	r := reach{granted: map[uuid.UUID]bool{}, held: map[string]bool{}}
	holders := []uuid.UUID{subject}
	seen := map[uuid.UUID]bool{subject: true}
	for len(holders) > 0 {
		holder := holders[0]
		holders = holders[1:]
		for _, g := range e.grants[holder] {
			switch {
			case !roleReads[g.Role]:
			case g.ResourceID == nil:
				r.everywhere = true
			default:
				r.granted[*g.ResourceID] = true
			}
		}
		for _, label := range e.held[holder] {
			r.held[label] = true
		}
		for _, group := range e.groups[holder] {
			if !seen[group] {
				seen[group] = true
				holders = append(holders, group)
			}
		}
	}
	return r
}

func (e *Evaluator) unitsReached(r reach) []bool {
	reached := make([]bool, len(e.parents))
	for i, parent := range e.parents {
		reached[i] = r.everywhere || r.granted[e.data.Units[i].ID] || parent != noUnit && reached[parent]
	}
	return reached
}

type labeling struct {
	set    dataset.LabelSet
	labels []string
}

func labelings(d *dataset.Dataset) (map[uuid.UUID][]labeling, error) {
	sets := map[string]dataset.LabelSet{}
	for _, s := range d.LabelSets {
		sets[s.Name] = s
	}
	setOf := map[string]dataset.LabelSet{}
	for _, l := range d.Labels {
		setOf[l.Name] = sets[l.Set]
	}
	all := map[uuid.UUID][]labeling{}
	for _, l := range d.ResourceLabels {
		set := setOf[l.Label]
		if set.Mode != dataset.All && set.Mode != dataset.Any {
			return nil, fmt.Errorf("evaluator: label %q on %s is in no set marked all or any", l.Label, l.ResourceID)
		}
		present := all[l.ResourceID]
		i := slices.IndexFunc(present, func(p labeling) bool { return p.set == set })
		if i < 0 {
			i = len(present)
			present = append(present, labeling{set: set})
		}
		present[i].labels = append(present[i].labels, l.Label)
		all[l.ResourceID] = present
	}
	return all, nil
}

func (e *Evaluator) passes(r reach, resource uuid.UUID) bool {
	for _, present := range e.labels[resource] {
		held := 0
		for _, label := range present.labels {
			if r.held[label] {
				held++
			}
		}
		needed := 1
		if present.set.Mode == dataset.All {
			needed = len(present.labels)
		}
		if held < needed {
			return false
		}
	}
	return true
}
