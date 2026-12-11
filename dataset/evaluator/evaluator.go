package evaluator

import (
	"fmt"
	"slices"
	"uuid"

	"github.com/JaimeStill/spike-access-model/dataset"
)

const noUnit = -1

// Evaluator answers what each subject reads in one dataset. It is safe for
// concurrent use.
type Evaluator struct {
	data    *dataset.Dataset
	parents []int
	homes   []int
	groups  map[uuid.UUID][]uuid.UUID
	grants  map[uuid.UUID][]dataset.Grant
	held    map[uuid.UUID][]string
	labels  map[uuid.UUID][]labeling
}

// New returns an evaluator of d, which must not change afterward. It refuses
// a unit that doesn't come after its parent, a document in a missing unit, a
// role the service doesn't have, and a resource label that has no set or
// whose set's mode is neither [dataset.All] nor [dataset.Any].
func New(d *dataset.Dataset) (*Evaluator, error) {
	e := &Evaluator{
		data:    d,
		parents: make([]int, len(d.Units)),
		homes:   make([]int, len(d.Documents)),
		groups:  map[uuid.UUID][]uuid.UUID{},
		grants:  map[uuid.UUID][]dataset.Grant{},
		held:    map[uuid.UUID][]string{},
	}
	units := make(map[uuid.UUID]int, len(d.Units))
	for i, u := range d.Units {
		e.parents[i] = noUnit
		if u.ParentID != nil {
			parent, ok := units[*u.ParentID]
			if !ok {
				return nil, fmt.Errorf("evaluator: unit %s does not come after its parent %s", u.ID, u.ParentID)
			}
			e.parents[i] = parent
		}
		units[u.ID] = i
	}
	for i, doc := range d.Documents {
		home, ok := units[doc.UnitID]
		if !ok {
			return nil, fmt.Errorf("evaluator: document %s is in the missing unit %s", doc.ID, doc.UnitID)
		}
		e.homes[i] = home
	}
	for _, m := range d.Memberships {
		e.groups[m.MemberID] = append(e.groups[m.MemberID], m.GroupID)
	}
	for _, g := range d.Grants {
		if _, ok := roleReads[g.Role]; !ok {
			return nil, fmt.Errorf("evaluator: unknown role %q", g.Role)
		}
		e.grants[g.SubjectID] = append(e.grants[g.SubjectID], g)
	}
	for _, l := range d.SubjectLabels {
		e.held[l.SubjectID] = append(e.held[l.SubjectID], l.Label)
	}
	labels, err := labelings(d)
	if err != nil {
		return nil, err
	}
	e.labels = labels
	return e, nil
}

// UnitOptions shapes a list of units. The zero value sorts by id.
type UnitOptions struct {
	// Sort orders the units by id, parent_id, name, version, created_at, or
	// updated_at. An organization's missing parent sorts after every parent,
	// and before them when descending.
	Sort []Sort
}

// DocumentOptions shapes a list of documents. The zero value sorts by id and
// keeps every document.
type DocumentOptions struct {
	// Sort orders the documents by id, unit_id, title, version, created_at,
	// or updated_at.
	Sort []Sort
	// UnitID keeps the documents directly in one unit, or in any unit when
	// it is the nil UUID.
	UnitID uuid.UUID
	// TitleLike keeps the titles that match a whole SQL LIKE pattern: %
	// matches any text, _ any one character, and a backslash makes the
	// character after it literal. The empty string keeps every title.
	TitleLike string
}

// Units lists the units subject reads, and none for an ID that names no
// subject. It refuses a field units don't have.
func (e *Evaluator) Units(subject uuid.UUID, o UnitOptions) (List[dataset.Unit], error) {
	compare, err := ordering(unitFields, o.Sort)
	if err != nil {
		return nil, err
	}
	r := e.reachOf(subject)
	var rows List[dataset.Unit]
	for i, reached := range e.unitsReached(r) {
		if unit := &e.data.Units[i]; reached && e.passes(r, unit.ID) {
			rows = append(rows, unit)
		}
	}
	slices.SortFunc(rows, compare)
	return rows, nil
}

// Documents lists the documents subject reads, and none for an ID that names
// no subject. It refuses a field documents don't have, and a pattern that
// ends in a backslash with nothing after it.
func (e *Evaluator) Documents(subject uuid.UUID, o DocumentOptions) (List[dataset.Document], error) {
	compare, err := ordering(documentFields, o.Sort)
	if err != nil {
		return nil, err
	}
	keeps, err := o.filter()
	if err != nil {
		return nil, err
	}
	r := e.reachOf(subject)
	units := e.unitsReached(r)
	var rows List[dataset.Document]
	for i, home := range e.homes {
		doc := &e.data.Documents[i]
		if (units[home] || r.granted[doc.ID]) && e.passes(r, doc.ID) && keeps(doc) {
			rows = append(rows, doc)
		}
	}
	slices.SortFunc(rows, compare)
	return rows, nil
}
